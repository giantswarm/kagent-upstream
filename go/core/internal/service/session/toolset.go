package session

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kagent-dev/kagent/go/api/bootstrap"
	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	runtimev1 "github.com/kagent-dev/kagent/go/api/gen/kagent/runtime/v1"
	"github.com/kagent-dev/kagent/go/core/internal/database"
	"github.com/kagent-dev/kagent/go/core/internal/egress"
	"github.com/kagent-dev/kagent/go/core/internal/image"
	"github.com/kagent-dev/kagent/go/core/internal/service/serviceerrors"
	"github.com/kagent-dev/kagent/go/core/internal/substrate"
	"github.com/kagent-dev/kagent/go/core/internal/translator"
)

const (
	// toolsetPreparationTimeout bounds one create's wait for a new toolset's
	// golden snapshot. A retry with the same request_id continues the wait.
	toolsetPreparationTimeout = 5 * time.Minute
	toolsetPollInterval       = time.Second
)

// toolsetStore records toolset revisions and reads what they derive from.
type toolsetStore interface {
	GetLatestAgentRevision(context.Context, string, string) (*database.RuntimeRevision, error)
	GetBootstrapBinding(context.Context, string, string) (*database.BootstrapBinding, error)
	ReserveToolsetRevision(context.Context, database.RuntimeRevision) error
	RecordRuntimeRevision(context.Context, database.RuntimeRevision, database.RecordRevisionOptions) (database.GoldenRetry, error)
}

// toolsetTemplates prepares the ActorTemplate of a toolset revision.
type toolsetTemplates interface {
	GetActorTemplate(context.Context, string, string) (*ateapipb.ActorTemplate, error)
	CreateActorTemplate(context.Context, *ateapipb.ActorTemplate) (*ateapipb.ActorTemplate, error)
}

// ToolImages is the controller's policy for session tool images and the
// preparation of the toolset revisions they run on.
type ToolImages struct {
	repositories []string
	// origins holds the canonical egress origins a tool image may name.
	origins      map[string]bool
	store        toolsetStore
	templates    toolsetTemplates
	pollInterval time.Duration
}

// NewToolImages admits session tool images from repositories, naming only
// egress origins among origins, and prepares their revisions through store
// and templates. An origin entry that is not an origin is an error.
func NewToolImages(repositories, origins []string, store toolsetStore, templates toolsetTemplates) (*ToolImages, error) {
	allowed := make(map[string]bool, len(origins))
	for _, entry := range origins {
		origin, err := egress.ParseOrigin(entry)
		if err != nil {
			return nil, fmt.Errorf("session tool image egress origin %q: %w", entry, err)
		}
		allowed[origin.String()] = true
	}
	return &ToolImages{repositories: slices.Clone(repositories), origins: allowed, store: store, templates: templates, pollInterval: toolsetPollInterval}, nil
}

// WithToolImages lets sessions be created with tool images under policy.
// Without it every session tool image is refused.
func WithToolImages(policy *ToolImages) Option {
	return func(service *Service) { service.toolImages = policy }
}

// WithSessionToolImages lets a session with tool images move onto its agent's
// current revision: the toolset revision prepared from it for the session's
// tool images, while policy still admits them. Without it such a session
// stays on its prepared revision.
func WithSessionToolImages(policy *ToolImages) WorkflowOption {
	return func(w *ActorWorkflow) { w.toolImages = policy }
}

// sessionToolset validates a session's tool images against the policy and
// returns them with their canonical origins.
func (t *ToolImages) sessionToolset(images []*apiv1.SessionToolImage) (substrate.SessionToolset, error) {
	var toolset substrate.SessionToolset
	for _, tool := range images {
		if t == nil || !image.InRepositories(tool.GetOci(), t.repositories) {
			return substrate.SessionToolset{}, serviceerrors.NewInvalidArgument(fmt.Sprintf(
				"tool image %q comes from repository %q, which this controller does not allow for session tool images", tool.GetName(), image.Repository(tool.GetOci())), nil)
		}
		toolset.Images = append(toolset.Images, translator.ToolImage{Name: tool.GetName(), Reference: tool.GetOci()})
		for _, destination := range tool.GetEgressDestinations() {
			origin, err := egress.ParseOrigin(destination)
			if err != nil {
				return substrate.SessionToolset{}, serviceerrors.NewInvalidArgument(fmt.Sprintf("tool image %q: %v", tool.GetName(), err), nil)
			}
			if !t.origins[origin.String()] {
				return substrate.SessionToolset{}, serviceerrors.NewInvalidArgument(fmt.Sprintf(
					"tool image %q names egress origin %q, which this controller does not allow for session tool images", tool.GetName(), origin.String()), nil)
			}
			toolset.EgressDestinations = append(toolset.EgressDestinations, origin.String())
		}
	}
	return toolset, nil
}

// prepare returns the toolset revision of base for toolset, its ActorTemplate
// created and its bootstrap bundle published, and whether its golden snapshot
// is ready. The revision is reserved before its template is created, so
// cleanup removes the template if no session ever takes the revision. With
// wait, prepare reads the template every pollInterval until the golden
// snapshot is ready or ctx ends; without, it reports the template as it is.
func (t *ToolImages) prepare(ctx context.Context, base *database.RuntimeRevision, toolset substrate.SessionToolset, wait bool) (*database.RuntimeRevision, bool, error) {
	revision, desired, bundle, err := t.toolsetRevision(ctx, base, toolset)
	if err != nil {
		return nil, false, err
	}
	if err := t.store.ReserveToolsetRevision(ctx, *revision); err != nil {
		return nil, false, toolsetRecordError(err)
	}
	atespace, name := desired.GetMetadata().GetAtespace(), desired.GetMetadata().GetName()
	observed, err := t.templates.GetActorTemplate(ctx, atespace, name)
	if status.Code(err) == codes.NotFound {
		observed, err = t.templates.CreateActorTemplate(ctx, desired)
		if status.Code(err) == codes.AlreadyExists {
			observed, err = t.templates.GetActorTemplate(ctx, atespace, name)
		}
	}
	if status.Code(err) == codes.InvalidArgument {
		// Backend messages may quote configuration; keep the response safe.
		return nil, false, serviceerrors.NewInvalidArgument("Substrate rejected the session's tool images (InvalidArgument)", err)
	}
	if err != nil {
		return nil, false, serviceerrors.NewUnavailable("Failed to prepare the session's tool images", err)
	}
	if !substrate.ActorTemplateSpecEqual(observed, desired) {
		return nil, false, serviceerrors.NewInternal("An existing runtime template differs from the session's toolset", nil)
	}
	revision.ActorTemplateUID = observed.GetMetadata().GetUid()
	// The golden boot reads the bundle through this binding.
	if _, err := t.store.RecordRuntimeRevision(ctx, *revision, database.RecordRevisionOptions{Bootstrap: bundle}); err != nil {
		return nil, false, toolsetRecordError(err)
	}
	for {
		golden := observed.GetStatus().GetGoldenSnapshotStatus()
		if golden.GetGoldenTag() != nil {
			return revision, true, nil
		}
		if message := golden.GetErrorMessage(); message != "" {
			// The boot's message may quote configuration; it stays the cause.
			return nil, false, serviceerrors.NewFailedPrecondition("The session's tool images failed to start", errors.New(message))
		}
		if !wait {
			return revision, false, nil
		}
		select {
		case <-ctx.Done():
			return nil, false, serviceerrors.NewUnavailable("The session's tool images are still being prepared; retry with the same request_id", ctx.Err())
		case <-time.After(t.pollInterval):
		}
		observed, err = t.templates.GetActorTemplate(ctx, atespace, name)
		if err != nil {
			return nil, false, serviceerrors.NewUnavailable("Failed to prepare the session's tool images", err)
		}
		if observed.GetMetadata().GetUid() != revision.ActorTemplateUID {
			return nil, false, serviceerrors.NewUnavailable("The session's toolset template was replaced; retry", nil)
		}
	}
}

// toolsetRevision derives the revision of base prepared with toolset, the
// ActorTemplate it runs on and its bootstrap bundle. The revision's template
// UID is the created template's, unknown here.
func (t *ToolImages) toolsetRevision(ctx context.Context, base *database.RuntimeRevision, toolset substrate.SessionToolset) (*database.RuntimeRevision, *ateapipb.ActorTemplate, *runtimev1.BootstrapBundle, error) {
	revisionID, err := substrate.ToolsetRevisionID(base.Revision, toolset)
	if err != nil {
		return nil, nil, nil, serviceerrors.NewInternal("Failed to identify the toolset revision", err)
	}
	// The toolset adds origins only; the revision's credentials were admitted
	// when it was compiled and still bind origins of the union.
	access, err := egress.CanonicalAccess(append(slices.Clone(base.EgressDestinations), toolset.EgressDestinations...), base.Credentials, base.TokenPassthroughTargets)
	if err != nil {
		return nil, nil, nil, serviceerrors.NewInvalidArgument("tool image egress destinations conflict with the Agent's: "+err.Error(), nil)
	}
	baseTemplate, err := t.templates.GetActorTemplate(ctx, base.ActorTemplateAtespace, base.ActorTemplateName)
	if err != nil {
		return nil, nil, nil, serviceerrors.NewUnavailable("Failed to read the Agent's runtime template", err)
	}
	if baseTemplate.GetMetadata().GetUid() != base.ActorTemplateUID {
		return nil, nil, nil, serviceerrors.NewUnavailable("The Agent's runtime template changed; retry", nil)
	}
	binding, err := t.store.GetBootstrapBinding(ctx, base.ActorTemplateAtespace, base.ActorTemplateName)
	if err != nil {
		return nil, nil, nil, serviceerrors.NewUnavailable("Failed to read the Agent's runtime bootstrap", err)
	}
	if binding.ActorTemplateUID != base.ActorTemplateUID {
		return nil, nil, nil, serviceerrors.NewUnavailable("The Agent's runtime template changed; retry", nil)
	}
	// The same configuration and Agent Card as the base revision, under the
	// toolset revision's identity.
	bundle, err := bootstrap.NewBundle(revisionID.String(), binding.Bundle.GetConfigJson(), binding.Bundle.GetAgentCardJson())
	if err != nil {
		return nil, nil, nil, serviceerrors.NewInternal("Failed to build the toolset's bootstrap bundle", err)
	}
	desired, err := substrate.ActorTemplateWithTools(baseTemplate, base.AgentName, revisionID, bundle, toolset.Images)
	if err != nil {
		return nil, nil, nil, serviceerrors.NewInvalidArgument(err.Error(), nil)
	}
	digest, err := substrate.ActorTemplateSpecDigest(desired)
	if err != nil {
		return nil, nil, nil, serviceerrors.NewInternal("Failed to digest the toolset's runtime template", err)
	}
	provenance, err := substrate.ToolsetProvenance(base.SourceSnapshot, base.Revision, toolset)
	if err != nil {
		return nil, nil, nil, serviceerrors.NewInternal("Failed to record the toolset's provenance", err)
	}
	revision := *base
	revision.Revision = revisionID.String()
	revision.SourceSnapshot = provenance
	revision.EgressDestinations = access.Destinations
	revision.ActorTemplateName = desired.GetMetadata().GetName()
	revision.ActorTemplateUID = ""
	revision.ActorTemplateSpecDigest = digest
	return &revision, desired, bundle, nil
}

func toolsetRecordError(err error) error {
	switch {
	case errors.Is(err, database.ErrObjectDeleting):
		return serviceerrors.NewUnavailable("The session's toolset is being cleaned up; retry", err)
	case errors.Is(err, database.ErrNotFound):
		return serviceerrors.NewFailedPrecondition("Agent does not have a ready prepared revision", err)
	default:
		return serviceerrors.NewInternal("Failed to record the session's toolset", err)
	}
}

// prepareSessionToolset returns the toolset revision a new session of agent
// with images runs on, once its golden snapshot is ready.
func (s *Service) prepareSessionToolset(ctx context.Context, agent *apiv1.ResourceReference, images []*apiv1.SessionToolImage) (string, error) {
	toolset, err := s.toolImages.sessionToolset(images)
	if err != nil {
		return "", err
	}
	base, err := s.toolImages.store.GetLatestAgentRevision(ctx, agent.GetNamespace(), agent.GetName())
	if errors.Is(err, database.ErrNotFound) {
		return "", s.noReadyRevisionError(ctx, agent, err)
	}
	if err != nil {
		return "", serviceerrors.NewInternal("Failed to read the Agent's prepared revision", err)
	}
	ctx, cancel := context.WithTimeout(ctx, toolsetPreparationTimeout)
	defer cancel()
	revision, _, err := s.toolImages.prepare(ctx, base, toolset, true)
	if errors.Is(err, database.ErrNotFound) && serviceerrors.CodeOf(err) == serviceerrors.CodeFailedPrecondition {
		return "", s.noReadyRevisionError(ctx, agent, err)
	}
	if err != nil {
		return "", err
	}
	return revision.Revision, nil
}
