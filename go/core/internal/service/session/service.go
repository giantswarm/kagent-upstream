package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	utilvalidation "k8s.io/apimachinery/pkg/util/validation"
	ctrlclient "sigs.k8s.io/controller-runtime/pkg/client"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	kagentv1alpha3 "github.com/kagent-dev/kagent/go/api/v1alpha3"
	"github.com/kagent-dev/kagent/go/core/internal/database"
	"github.com/kagent-dev/kagent/go/core/internal/service/serviceerrors"
	"github.com/kagent-dev/kagent/go/core/pkg/auth"
	"github.com/kagent-dev/kagent/go/pkg/logging"
)

const (
	defaultPageSize = 50
	maxPageSize     = 100
)

type store interface {
	CreateSession(context.Context, *apiv1.Session, string) (*apiv1.Session, bool, error)
	CreateToolsetSession(context.Context, *apiv1.Session, string, string) (*apiv1.Session, bool, error)
	GetSession(context.Context, string, string) (*apiv1.Session, error)
	GetSessionByID(context.Context, string) (*apiv1.Session, error)
	GetSessionRecord(context.Context, string) (*apiv1.Session, error)
	ListSessions(context.Context, database.SessionQuery) ([]*apiv1.Session, error)
	UpdateSessionName(context.Context, string, string, string) (*apiv1.Session, error)
	CreateSessionShare(context.Context, *apiv1.SessionShare, []byte, string) (*apiv1.SessionShare, error)
	ListSessionShares(context.Context, string, string, string, int) ([]*apiv1.SessionShare, error)
	DeleteSessionShare(context.Context, string, string) error
}

type sessionWorkflow interface {
	Create(context.Context, *apiv1.Session) (*apiv1.Session, error)
	Revert(context.Context, *apiv1.Session) (*apiv1.Session, error)
	Delete(context.Context, *apiv1.Session, bool) (*apiv1.Session, error)
	RepointQuiesced(context.Context, *apiv1.Session) (*apiv1.Session, error)
}

type ListRequest struct {
	AllCreators bool
	// Agent narrows the page to one Agent's conversations.
	Agent     *apiv1.ResourceReference
	PageSize  int
	PageToken string
}

type ListResult struct {
	Sessions      []*apiv1.Session
	NextPageToken string
}

type ShareListResult struct {
	Shares        []*apiv1.SessionShare
	NextPageToken string
}

type Service struct {
	store       store
	authorizer  auth.Authorizer
	workflow    sessionWorkflow
	shareMaxTTL time.Duration
	// volumeAdmission admits a session's workspace volume (WithVolumeAdmission).
	volumeAdmission VolumeAdmission
	// agents reads a Session's Agent and Harness (WithAgentReader).
	agents ctrlclient.Reader
	// toolImages admits session tool images and prepares their revisions
	// (WithToolImages).
	toolImages *ToolImages
}

// WithAgentReader lets the service read a Session's Agent and its Harness, so a
// share of a Session whose Harness runs code of the sender's turn is refused.
// Without one, shares are not checked against the Harness.
func WithAgentReader(agents ctrlclient.Reader) Option {
	return func(service *Service) {
		service.agents = agents
	}
}

type Option func(*Service)

// WithShareMaxTTL caps how long a share's token grants access. A share created
// without a ttl receives the cap; zero leaves shares unbounded.
func WithShareMaxTTL(maxTTL time.Duration) Option {
	return func(service *Service) {
		service.shareMaxTTL = maxTTL
	}
}

func NewService(store store, authorizer auth.Authorizer, workflow sessionWorkflow, options ...Option) *Service {
	service := &Service{store: store, authorizer: authorizer, workflow: workflow}
	for _, option := range options {
		option(service)
	}
	return service
}

// Create reserves and converges a new conversation. name is optional; an empty
// name leaves the conversation identified by its id, which is how every session
// created before names existed behaves.
func (s *Service) Create(ctx context.Context, agent *apiv1.ResourceReference, requestID, name string) (*apiv1.Session, error) {
	return s.CreateSession(ctx, CreateRequest{Agent: agent, RequestID: requestID, Name: name})
}

// CreateSession is Create with the optional workspace volume: a request
// without a volume source and admission token is handled as Create.
func (s *Service) CreateSession(ctx context.Context, request CreateRequest) (*apiv1.Session, error) {
	agent, requestID, name := request.Agent, request.RequestID, request.Name
	if err := validateCreate(agent, requestID); err != nil {
		return nil, err
	}
	if request.VolumeSource != nil {
		if err := validateVolumeSource(request.VolumeSource); err != nil {
			return nil, err
		}
	}
	creator, err := s.authorizeResource(ctx, auth.VerbCreate, auth.Resource{Type: "Session", Namespace: agent.Namespace})
	if err != nil {
		return nil, err
	}
	// A share grants access to an existing conversation, never creation.
	if _, shared := auth.ShareContextFrom(ctx); shared {
		return nil, serviceerrors.NewPermissionDenied("A Session share cannot create conversations", nil)
	}
	authSession, _ := auth.AuthSessionFrom(ctx)
	if err := s.authorizer.Check(ctx, authSession.Principal(), auth.VerbGet, auth.Resource{
		Type: "Agent", Namespace: agent.Namespace, Name: agent.Name,
	}); err != nil {
		return nil, serviceerrors.NewNotAuthorized("Not authorized to access target Agent", err)
	}
	admitted, err := s.admitVolume(ctx, creator, request)
	if err != nil {
		return nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, serviceerrors.NewInternal("Failed to generate Session identifier", err)
	}
	reservation := &apiv1.Session{
		Id: id.String(), Creator: creator, Name: name, Agent: &apiv1.AgentProvenance{Ref: agent},
		VolumeSource: request.VolumeSource, Changed: admitted.Changed, ToolImages: request.ToolImages,
	}
	var session *apiv1.Session
	if len(request.ToolImages) > 0 {
		var toolset string
		if toolset, err = s.prepareSessionToolset(ctx, agent, request.ToolImages); err != nil {
			return nil, err
		}
		session, _, err = s.store.CreateToolsetSession(ctx, reservation, requestID, toolset)
	} else {
		session, _, err = s.store.CreateSession(ctx, reservation, requestID)
	}
	if errors.Is(err, database.ErrIdempotencyConflict) {
		return nil, serviceerrors.NewAlreadyExists("request_id was already used for a different Session", err)
	}
	if errors.Is(err, database.ErrFailedPrecondition) {
		return nil, serviceerrors.NewFailedPrecondition("request_id belongs to a deleted Session", err)
	}
	if errors.Is(err, database.ErrNotFound) {
		return nil, s.noReadyRevisionError(ctx, agent, err)
	}
	if err != nil {
		return nil, serviceerrors.NewInternal("Failed to reserve Session", err)
	}
	session, err = s.workflow.Create(ctx, session)
	if errors.Is(err, database.ErrConflict) {
		return nil, serviceerrors.NewAborted(err.Error(), err)
	}
	if errors.Is(err, database.ErrNotFound) {
		return nil, serviceerrors.NewNotFound("Session was deleted", err)
	}
	if err != nil {
		return nil, serviceerrors.NewUnavailable("Failed to create Session", err)
	}
	return session, nil
}

func (s *Service) Get(ctx context.Context, id string) (*apiv1.Session, error) {
	return s.getAuthorized(ctx, id, auth.VerbGet)
}

// getAuthorized loads a Session authorized for the requested operation. Reads are
// independent of runtime readiness: viewing a suspended conversation must not
// provision a worker. Lifecycle and A2A operations use this same access policy.
func (s *Service) getAuthorized(ctx context.Context, id string, verb auth.Verb) (*apiv1.Session, error) {
	return s.getAuthorizedAs(ctx, id, verb, false)
}

// getAuthorizedTurn loads a Session for an A2A operation on its turns, where a
// writable share also grants a send and a continue or cancel.
func (s *Service) getAuthorizedTurn(ctx context.Context, id string, verb auth.Verb) (*apiv1.Session, error) {
	return s.getAuthorizedAs(ctx, id, verb, true)
}

// getAnotherCreatorsForDelete loads, for a delete, a Session the caller did
// not create: the caller's own Sessions are found by getAuthorized, with no
// further check. The caller must be admitted to delete the resource type that
// lists every creator's Sessions before any Session is read; a caller who is
// not, or a missing authorizer (ErrNoAuthorizer), gets getAuthorized's
// NotFound, so a refusal never tells whether another creator's Session exists.
// A Session that does not exist stays NotFound for every caller, so a repeated
// delete still reads as done. A share and the control plane keep
// getAuthorized's answer: a share never grants that broader authority, and the
// control plane already reads by ID.
func (s *Service) getAnotherCreatorsForDelete(ctx context.Context, id string, notFound error) (*apiv1.Session, error) {
	caller, _ := auth.AuthSessionFrom(ctx)
	_, shared := auth.ShareContextFrom(ctx)
	if _, controlPlane := caller.(auth.ControlPlaneSession); controlPlane || shared {
		return nil, notFound
	}
	id, err := validateIdentity(id)
	if err != nil {
		return nil, err
	}
	if err := s.authorizer.Check(ctx, caller.Principal(), auth.VerbDelete, auth.Resource{Type: auth.SessionAllCreators, Name: id}); err != nil {
		return nil, notFound
	}
	session, err := s.store.GetSessionByID(ctx, id)
	if errors.Is(err, database.ErrNotFound) {
		return nil, notFound
	}
	if err != nil {
		return nil, serviceerrors.NewInternal("Failed to get Session", err)
	}
	return session, nil
}

func (s *Service) getAuthorizedAs(ctx context.Context, id string, verb auth.Verb, turn bool) (*apiv1.Session, error) {
	id, err := validateIdentity(id)
	if err != nil {
		return nil, err
	}
	creator, err := s.authorizeAs(ctx, verb, id, turn)
	if err != nil {
		return nil, err
	}
	var session *apiv1.Session
	authSession, _ := auth.AuthSessionFrom(ctx)
	_, shared := auth.ShareContextFrom(ctx)
	// Internal controllers may access Sessions independently of ownership,
	// after authorization. A share never grants that broader authority.
	_, reader := authSession.(auth.SessionReaderSession)
	switch _, controlPlane := authSession.(auth.ControlPlaneSession); {
	case controlPlane && !shared:
		session, err = s.store.GetSessionByID(ctx, id)
	case reader && verb == auth.VerbGet && !shared:
		// The session reader maps a Session ID to its Agent, also after the
		// Session was deleted: it reads the tombstone.
		session, err = s.store.GetSessionRecord(ctx, id)
	default:
		session, err = s.store.GetSession(ctx, id, creator)
	}
	if errors.Is(err, database.ErrNotFound) {
		return nil, serviceerrors.NewNotFound("Session not found", err)
	}
	if err != nil {
		return nil, serviceerrors.NewInternal("Failed to get Session", err)
	}
	return session, nil
}

// Rename sets the conversation's display name. Unlike every other read on this
// service this is a write, and it authorizes as one: a reader who may list and
// open a conversation must not be able to retitle it.
func (s *Service) Rename(ctx context.Context, id, name string) (*apiv1.Session, error) {
	id, err := validateIdentity(id)
	if err != nil {
		return nil, err
	}
	creator, err := s.authorize(ctx, auth.VerbUpdate, id)
	if err != nil {
		return nil, err
	}
	session, err := s.store.UpdateSessionName(ctx, id, creator, name)
	if errors.Is(err, database.ErrNotFound) {
		return nil, serviceerrors.NewNotFound("Session not found", err)
	}
	if err != nil {
		return nil, serviceerrors.NewInternal("Failed to rename Session", err)
	}
	return session, nil
}

func (s *Service) List(ctx context.Context, request ListRequest) (ListResult, error) {
	pageSize := request.PageSize
	if pageSize == 0 {
		pageSize = defaultPageSize
	}
	if pageSize < 0 || pageSize > maxPageSize {
		return ListResult{}, serviceerrors.NewInvalidArgument(fmt.Sprintf("page limit must be between 1 and %d", maxPageSize), nil)
	}
	afterID, err := decodePageToken(request.PageToken)
	if err != nil {
		return ListResult{}, serviceerrors.NewInvalidArgument("page token is invalid", err)
	}
	if share, shared := auth.ShareContextFrom(ctx); shared {
		// Even an all-creators request is limited to the shared conversation.
		session, err := s.getAuthorized(ctx, share.SessionID, auth.VerbGet)
		if err != nil {
			return ListResult{}, err
		}
		result := ListResult{Sessions: []*apiv1.Session{}}
		if session.Id > afterID && (request.Agent == nil ||
			proto.Equal(session.GetAgent().GetRef(), request.Agent)) {
			result.Sessions = append(result.Sessions, session)
		}
		return result, nil
	}
	userID, err := s.authorize(ctx, auth.VerbList, "")
	if err != nil {
		return ListResult{}, err
	}
	if request.AllCreators {
		if _, err := s.authorizeResource(ctx, auth.VerbList, auth.Resource{Type: auth.SessionAllCreators}); err != nil {
			return ListResult{}, err
		}
	}
	query := database.SessionQuery{
		UserID: userID, AllUsers: request.AllCreators, Agent: request.Agent,
		AfterID: afterID, Limit: pageSize + 1,
	}
	result := ListResult{Sessions: []*apiv1.Session{}}
	for {
		sessions, err := s.store.ListSessions(ctx, query)
		if err != nil {
			return ListResult{}, serviceerrors.NewInternal("Failed to list Sessions", err)
		}
		for _, session := range sessions {
			query.AfterID = session.Id
			// Authorize before pagination. A denied Session must not consume a
			// result slot or become the cursor exposed to the caller.
			if _, err := s.authorize(ctx, auth.VerbGet, session.Id); err != nil {
				if serviceerrors.IsCode(err, serviceerrors.CodePermissionDenied) {
					continue
				}
				return ListResult{}, err
			}
			result.Sessions = append(result.Sessions, session)
			if len(result.Sessions) > pageSize {
				result.Sessions = result.Sessions[:pageSize]
				result.NextPageToken = encodePageToken(result.Sessions[pageSize-1].Id)
				return result, nil
			}
		}
		if len(sessions) < query.Limit {
			return result, nil
		}
	}
}

func (s *Service) Delete(ctx context.Context, id string, force bool) (*apiv1.Session, error) {
	session, err := s.getAuthorized(ctx, id, auth.VerbDelete)
	if serviceerrors.IsCode(err, serviceerrors.CodeNotFound) {
		session, err = s.getAnotherCreatorsForDelete(ctx, id, err)
	}
	if err != nil {
		return nil, err
	}
	session, err = s.workflow.Delete(ctx, session, force)
	if errors.Is(err, database.ErrFailedPrecondition) {
		return nil, serviceerrors.NewFailedPrecondition(err.Error(), err)
	}
	if errors.Is(err, database.ErrConflict) {
		return nil, serviceerrors.NewAborted(err.Error(), err)
	}
	if err != nil {
		return nil, serviceerrors.NewUnavailable("Failed to delete Session", err)
	}
	return session, nil
}

func (s *Service) Revert(ctx context.Context, id string) (*apiv1.Session, error) {
	session, err := s.getAuthorized(ctx, id, auth.VerbUpdate)
	if err != nil {
		return nil, err
	}
	session, err = s.workflow.Revert(ctx, session)
	if errors.Is(err, database.ErrFailedPrecondition) {
		return nil, serviceerrors.NewFailedPrecondition(err.Error(), err)
	}
	if errors.Is(err, database.ErrConflict) {
		return nil, serviceerrors.NewAborted(err.Error(), err)
	}
	if err != nil {
		return nil, serviceerrors.NewUnavailable("Failed to revert Session", err)
	}
	return session, nil
}

// CreateShare mints a share of the caller's session, read-only unless permission
// is READ_WRITE. A positive ttl bounds how long its token grants access and must
// not exceed the configured maximum; zero takes the maximum, or leaves the share
// valid until it is revoked or the session deleted when none is set.
func (s *Service) CreateShare(ctx context.Context, sessionID string, permission apiv1.SessionSharePermission, ttl time.Duration) (*apiv1.SessionShare, string, error) {
	sessionID, err := validateIdentity(sessionID)
	if err != nil {
		return nil, "", err
	}
	switch permission {
	case apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_UNSPECIFIED:
		permission = apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_READ_ONLY
	case apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_READ_ONLY, apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_READ_WRITE:
	default:
		return nil, "", serviceerrors.NewInvalidArgument("share permission must be READ_ONLY or READ_WRITE", nil)
	}
	if ttl < 0 {
		return nil, "", serviceerrors.NewInvalidArgument("share ttl must not be negative", nil)
	}
	if s.shareMaxTTL > 0 {
		if ttl > s.shareMaxTTL {
			return nil, "", serviceerrors.NewInvalidArgument(fmt.Sprintf("share ttl must not exceed %s", s.shareMaxTTL), nil)
		}
		if ttl == 0 {
			ttl = s.shareMaxTTL
		}
	}
	userID, err := s.authorize(ctx, auth.VerbCreate, sessionID+"/shares")
	if err != nil {
		return nil, "", err
	}
	if permission == apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_READ_WRITE {
		if err := s.refuseShareOfSenderCode(ctx, sessionID, userID); err != nil {
			return nil, "", err
		}
	}
	token, tokenHash, err := generateShareToken()
	if err != nil {
		return nil, "", serviceerrors.NewInternal("Failed to create share token", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, "", serviceerrors.NewInternal("Failed to generate share identifier", err)
	}
	value := &apiv1.SessionShare{Id: id.String(), SessionId: sessionID, Permission: permission}
	if ttl > 0 {
		value.ExpiresAt = timestamppb.New(time.Now().Add(ttl))
	}
	share, err := s.store.CreateSessionShare(ctx, value, tokenHash, userID)
	if errors.Is(err, database.ErrNotFound) {
		return nil, "", serviceerrors.NewNotFound("Session not found", err)
	}
	if err != nil {
		return nil, "", serviceerrors.NewInternal("Failed to create Session share", err)
	}
	return share, token, nil
}

func (s *Service) ListShares(ctx context.Context, sessionID string, pageSize int, pageToken string) (ShareListResult, error) {
	sessionID, err := validateIdentity(sessionID)
	if err != nil {
		return ShareListResult{}, err
	}
	userID, err := s.authorize(ctx, auth.VerbList, sessionID+"/shares")
	if err != nil {
		return ShareListResult{}, err
	}
	if pageSize == 0 {
		pageSize = defaultPageSize
	}
	if pageSize < 0 || pageSize > maxPageSize {
		return ShareListResult{}, serviceerrors.NewInvalidArgument(fmt.Sprintf("page limit must be between 1 and %d", maxPageSize), nil)
	}
	afterID, err := decodePageToken(pageToken)
	if err != nil {
		return ShareListResult{}, serviceerrors.NewInvalidArgument("page token is invalid", err)
	}
	shares, err := s.store.ListSessionShares(ctx, sessionID, userID, afterID, pageSize+1)
	if err != nil {
		return ShareListResult{}, serviceerrors.NewInternal("Failed to list Session shares", err)
	}
	result := ShareListResult{Shares: shares}
	if len(result.Shares) > pageSize {
		result.NextPageToken = encodePageToken(result.Shares[pageSize-1].GetId())
		result.Shares = result.Shares[:pageSize]
	}
	return result, nil
}

func (s *Service) RevokeShare(ctx context.Context, shareID string) error {
	shareID, err := validateIdentity(shareID)
	if err != nil {
		return err
	}
	userID, err := s.authorize(ctx, auth.VerbDelete, "shares/"+shareID)
	if err != nil {
		return err
	}
	if err := s.store.DeleteSessionShare(ctx, shareID, userID); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return serviceerrors.NewNotFound("Session share not found", err)
		}
		return serviceerrors.NewInternal("Failed to revoke Session share", err)
	}
	return nil
}

// authorize preserves the authenticated caller while allowing a matching share
// to select the record's owner. Read-only restrictions live here so they apply
// equally to transport calls and direct service callers.
func (s *Service) authorize(ctx context.Context, verb auth.Verb, name string) (string, error) {
	return s.authorizeAs(ctx, verb, name, false)
}

func (s *Service) authorizeAs(ctx context.Context, verb auth.Verb, name string, turn bool) (string, error) {
	if _, ok := auth.AuthSessionFrom(ctx); !ok {
		return "", serviceerrors.NewUnauthenticated("Failed to get authenticated principal", nil)
	}
	if share, ok := auth.ShareContextFrom(ctx); ok {
		session, _ := auth.AuthSessionFrom(ctx)
		if session.Principal().RuntimeBinding != nil {
			return "", serviceerrors.NewPermissionDenied("Actors cannot use share credentials", nil)
		}
		if !share.IsForSession(name) || !shareAllows(share, verb, turn) {
			if share.Writable && turn {
				return "", serviceerrors.NewPermissionDenied("This share link only permits reading its Session and running turns in it", nil)
			}
			return "", serviceerrors.NewPermissionDenied("This share link only permits reading its Session", nil)
		}
		// The recipient supplies policy identity; the share supplies only the
		// storage owner. Checking the owner would lend their grants to visitors.
		if _, err := s.authorizeResource(ctx, verb, auth.Resource{Type: "Session", Name: name}); err != nil {
			return "", err
		}
		return share.UserID, nil
	}
	return s.authorizeResource(ctx, verb, auth.Resource{Type: "Session", Name: name})
}

// shareAllows reports whether a share grants verb on its Session: a read, and
// for a writable share on a turn a send (create) and a continue or cancel
// (update) too. No share renames, reverts or deletes its Session.
func shareAllows(share *auth.ShareContext, verb auth.Verb, turn bool) bool {
	switch verb {
	case auth.VerbGet:
		return true
	case auth.VerbCreate, auth.VerbUpdate:
		return share.Writable && turn
	default:
		return false
	}
}

func (s *Service) authorizeResource(ctx context.Context, verb auth.Verb, resource auth.Resource) (string, error) {
	session, ok := auth.AuthSessionFrom(ctx)
	if !ok {
		return "", serviceerrors.NewUnauthenticated("Failed to get authenticated principal", nil)
	}
	principal := session.Principal()
	if err := s.authorizer.Check(ctx, principal, verb, resource); err != nil {
		return "", serviceerrors.NewNotAuthorized("Not authorized", err)
	}
	if principal.RuntimeBinding != nil {
		return principal.RuntimeBinding.CreatorID, nil
	}
	return principal.ID, nil
}

func validateCreate(agent *apiv1.ResourceReference, requestID string) error {
	for _, ref := range []*apiv1.ResourceReference{agent} {
		if problems := utilvalidation.IsDNS1123Label(ref.GetNamespace()); len(problems) > 0 {
			return serviceerrors.NewInvalidArgument("target namespace is invalid: "+strings.Join(problems, "; "), nil)
		}
		if problems := utilvalidation.IsDNS1123Subdomain(ref.GetName()); len(problems) > 0 {
			return serviceerrors.NewInvalidArgument("target name is invalid: "+strings.Join(problems, "; "), nil)
		}
	}
	if requestID == "" || strings.TrimSpace(requestID) != requestID || len(requestID) > 128 {
		return serviceerrors.NewInvalidArgument("request_id must be 1-128 characters without surrounding whitespace", nil)
	}
	return nil
}

func validateIdentity(id string) (string, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return "", serviceerrors.NewInvalidArgument("Session identifier is invalid", err)
	}
	return parsed.String(), nil
}

func encodePageToken(id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(id))
}

func decodePageToken(token string) (string, error) {
	if token == "" {
		return "", nil
	}
	value, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", err
	}
	return validateIdentity(string(value))
}

func generateShareToken() (string, []byte, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256([]byte(token))
	return token, digest[:], nil
}

// RepointQuiesced moves the quiesced runtime of a session converted from the
// line's 1.x schema onto its agent's current revision, and returns the session
// as it then is. The caller holds the session's dispatch, so no turn wakes the
// runtime meanwhile.
func (s *Service) RepointQuiesced(ctx context.Context, session *apiv1.Session) (*apiv1.Session, error) {
	return s.workflow.RepointQuiesced(ctx, session)
}

// The revision store has no ready entry for both a missing Agent and one still preparing.
func (s *Service) noReadyRevisionError(ctx context.Context, agent *apiv1.ResourceReference, cause error) error {
	if s.agents != nil {
		current := &kagentv1alpha3.Agent{}
		key := ctrlclient.ObjectKey{Namespace: agent.GetNamespace(), Name: agent.GetName()}
		err := s.agents.Get(ctx, key, current)
		switch {
		case apierrors.IsNotFound(err), err == nil && !current.DeletionTimestamp.IsZero():
			return serviceerrors.NewNotFound(fmt.Sprintf("Agent %s not found", key), cause)
		case err != nil:
			logging.FromContext(ctx).WarnContext(ctx, "read Agent after missing ready revision", "agent", key.String(), "error", err)
		}
	}
	return serviceerrors.NewFailedPrecondition("Agent does not have a ready prepared revision", cause)
}
