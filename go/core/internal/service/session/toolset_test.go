package session

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	a2apb "github.com/a2aproject/a2a-go/v2/a2apb/v1"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/kagent-dev/kagent/go/api/bootstrap"
	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	"github.com/kagent-dev/kagent/go/core/internal/database"
	"github.com/kagent-dev/kagent/go/core/internal/dbtest"
	"github.com/kagent-dev/kagent/go/core/internal/service/serviceerrors"
	"github.com/kagent-dev/kagent/go/core/internal/substrate"
	"github.com/kagent-dev/kagent/go/core/internal/translator"
	"github.com/kagent-dev/kagent/go/pkg/toolpath"
)

const toolsetRepository = "registry.example.com/tools"

// toolsetTestTemplates is Substrate's ActorTemplate store: created templates
// get a UID and boot their golden snapshot when ready says so.
type toolsetTestTemplates struct {
	mu        sync.Mutex
	templates map[string]*ateapipb.ActorTemplate
	created   []string
	// ready completes every golden boot on the next read; failure fails it.
	ready   bool
	failure string
}

func (s *toolsetTestTemplates) GetActorTemplate(_ context.Context, atespace, name string) (*ateapipb.ActorTemplate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	template := s.templates[atespace+"/"+name]
	if template == nil {
		return nil, status.Error(codes.NotFound, "missing")
	}
	if template.GetStatus().GetGoldenSnapshotStatus().GetGoldenTag() == nil {
		switch {
		case s.failure != "":
			template.Status = &ateapipb.ActorTemplateStatus{GoldenSnapshotStatus: &ateapipb.GoldenSnapshotStatus{ErrorMessage: s.failure}}
		case s.ready:
			template.Status = &ateapipb.ActorTemplateStatus{GoldenSnapshotStatus: &ateapipb.GoldenSnapshotStatus{GoldenTag: &ateapipb.ObjectRef{Atespace: atespace, Name: name + "-golden"}}}
		}
	}
	return proto.CloneOf(template), nil
}

func (s *toolsetTestTemplates) CreateActorTemplate(_ context.Context, template *ateapipb.ActorTemplate) (*ateapipb.ActorTemplate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := template.GetMetadata().GetAtespace() + "/" + template.GetMetadata().GetName()
	if s.templates[key] != nil {
		return nil, status.Error(codes.AlreadyExists, "exists")
	}
	created := proto.CloneOf(template)
	created.Metadata.Uid = "uid-" + template.GetMetadata().GetName()
	s.templates[key] = created
	s.created = append(s.created, key)
	return proto.CloneOf(created), nil
}

// toolsetBaseRevision compiles and records a ready revision of the
// fixture's agent with its bootstrap bundle, its template live in templates.
func toolsetBaseRevision(t *testing.T, client *database.Client, templates *toolsetTestTemplates, instruction string) *database.RuntimeRevision {
	t.Helper()
	spec := &translator.Revision{ControlPlaneURL: "http://kagent-controller.kagent.svc:8083", CPU: "1", Memory: "1Gi",
		Namespace: "team-a", AgentName: "assistant",
		Image:          "agent.example/image@sha256:" + strings.Repeat("a", 64),
		WorkerPoolName: "default", SnapshotLocation: "snapshots",
		ConfigJSON: []byte(`{"instruction":"` + instruction + `"}`),
		AgentCard: &a2apb.AgentCard{Name: "assistant", Version: "v1", Capabilities: &a2apb.AgentCapabilities{},
			SupportedInterfaces: []*a2apb.AgentInterface{{Url: "http://127.0.0.1:80", ProtocolBinding: "GRPC", ProtocolVersion: "1.0"}}, DefaultInputModes: []string{"text"}, DefaultOutputModes: []string{"text"}},
		ToolImages: []translator.ToolImage{{Name: "git", Reference: toolsetRepository + "/git@sha256:" + strings.Repeat("e", 64)}},
	}
	id, err := spec.Digest()
	require.NoError(t, err)
	bundle, err := spec.BootstrapBundle(id)
	require.NoError(t, err)
	template, err := substrate.ActorTemplateForRevision(spec, id, bundle)
	require.NoError(t, err)
	template.Metadata.Uid = "uid-" + template.GetMetadata().GetName()
	template.Status = &ateapipb.ActorTemplateStatus{GoldenSnapshotStatus: &ateapipb.GoldenSnapshotStatus{GoldenTag: &ateapipb.ObjectRef{Atespace: "team-a", Name: "golden"}}}
	templates.mu.Lock()
	templates.templates["team-a/"+template.GetMetadata().GetName()] = template
	templates.mu.Unlock()
	digest, err := substrate.ActorTemplateSpecDigest(template)
	require.NoError(t, err)
	revision := database.RuntimeRevision{
		Revision: id.String(), Namespace: "team-a", AgentName: "assistant", AgentUID: "template-uid",
		SourceSnapshot: []byte(`{"name":"assistant"}`), AgentCard: spec.AgentCard, EgressDestinations: []string{"https://api.example:443"},
		ActorTemplateAtespace: "team-a", ActorTemplateName: template.GetMetadata().GetName(),
		ActorTemplateUID: template.GetMetadata().GetUid(), ActorTemplateSpecDigest: digest,
	}
	require.NoError(t, client.UpsertAgentDefinition(t.Context(), database.AgentDefinition{Namespace: "team-a", AgentName: "assistant", AgentUID: "template-uid", DesiredRevision: revision.Revision}))
	_, err = client.RecordRuntimeRevision(t.Context(), revision, database.RecordRevisionOptions{Ready: true, Bootstrap: bundle})
	require.NoError(t, err)
	return &revision
}

func toolsetFixture(t *testing.T) (*lifecycleTestStore, *toolsetTestTemplates, *database.RuntimeRevision) {
	t.Helper()
	template, err := lifecycleDatabase()
	require.NoError(t, err)
	pool, err := pgxpool.New(t.Context(), dbtest.CloneT(t, template))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	client := database.NewClient(pool, "public")
	templates := &toolsetTestTemplates{templates: map[string]*ateapipb.ActorTemplate{}, ready: true}
	base := toolsetBaseRevision(t, client, templates, "help")
	return &lifecycleTestStore{Client: client, revision: base}, templates, base
}

func toolsetPolicy(t *testing.T, store toolsetStore, templates toolsetTemplates) *ToolImages {
	t.Helper()
	policy, err := NewToolImages([]string{toolsetRepository}, []string{"https://proxy.golang.org"}, store, templates)
	require.NoError(t, err)
	policy.pollInterval = time.Millisecond
	return policy
}

func goToolImage() *apiv1.SessionToolImage {
	return &apiv1.SessionToolImage{Name: "go", Oci: toolsetRepository + "/go@sha256:" + strings.Repeat("b", 64), EgressDestinations: []string{"https://proxy.golang.org"}}
}

func createToolsetSession(t *testing.T, service *Service, images ...*apiv1.SessionToolImage) (*apiv1.Session, error) {
	t.Helper()
	return service.CreateSession(serviceTestContext("alice"), CreateRequest{
		Agent: &apiv1.ResourceReference{Namespace: "team-a", Name: "assistant"}, RequestID: uuid.NewString(), ToolImages: images,
	})
}

func TestNewToolImagesRefusesAnEntryThatIsNotAnOrigin(t *testing.T) {
	_, err := NewToolImages(nil, []string{"https://proxy.golang.org/path"}, nil, nil)
	require.ErrorContains(t, err, "https://proxy.golang.org/path")
}

func TestSessionToolImagesAreAdmittedByRepositoryAndOrigin(t *testing.T) {
	policy, err := NewToolImages([]string{toolsetRepository}, []string{"https://proxy.golang.org:443"}, nil, nil)
	require.NoError(t, err)

	toolset, err := policy.sessionToolset([]*apiv1.SessionToolImage{goToolImage()})
	require.NoError(t, err)
	require.Equal(t, []string{"https://proxy.golang.org:443"}, toolset.EgressDestinations)
	require.Equal(t, []translator.ToolImage{{Name: "go", Reference: goToolImage().GetOci()}}, toolset.Images)

	foreign := goToolImage()
	foreign.Oci = "registry.example.com/tools-extra/go@sha256:" + strings.Repeat("b", 64)
	_, err = policy.sessionToolset([]*apiv1.SessionToolImage{foreign})
	requireServiceCode(t, err, serviceerrors.CodeInvalidArgument)
	require.ErrorContains(t, err, "registry.example.com/tools-extra/go")

	widening := goToolImage()
	widening.EgressDestinations = []string{"https://evil.example"}
	_, err = policy.sessionToolset([]*apiv1.SessionToolImage{widening})
	requireServiceCode(t, err, serviceerrors.CodeInvalidArgument)
	require.ErrorContains(t, err, "https://evil.example:443")

	var none *ToolImages
	_, err = none.sessionToolset([]*apiv1.SessionToolImage{goToolImage()})
	requireServiceCode(t, err, serviceerrors.CodeInvalidArgument)
}

func requireServiceCode(t *testing.T, err error, code serviceerrors.Code) {
	t.Helper()
	var serviceErr *serviceerrors.Error
	require.ErrorAs(t, err, &serviceErr)
	require.Equal(t, code, serviceErr.Code())
}

func TestServiceCreatesASessionOnItsToolsetRevision(t *testing.T) {
	store, templates, base := toolsetFixture(t)
	service := NewService(store, serviceTestAuthorizer{}, serviceTestWorkflow{}, WithToolImages(toolsetPolicy(t, store, templates)))

	session, err := createToolsetSession(t, service, goToolImage())
	require.NoError(t, err)
	require.NotEqual(t, base.Revision, session.GetPreparedRevision())
	require.Len(t, session.GetToolImages(), 1)
	require.True(t, proto.Equal(goToolImage(), session.GetToolImages()[0]))

	toolset, err := store.Client.GetRuntimeRevision(t.Context(), session.GetPreparedRevision())
	require.NoError(t, err)
	require.Equal(t, []string{"https://api.example:443", "https://proxy.golang.org:443"}, toolset.EgressDestinations)
	require.Equal(t, base.AgentUID, toolset.AgentUID)
	require.Contains(t, string(toolset.SourceSnapshot), `"base": "`+base.Revision+`"`)
	require.Len(t, templates.created, 1)
	created, err := templates.GetActorTemplate(t.Context(), "team-a", toolset.ActorTemplateName)
	require.NoError(t, err)
	require.Equal(t, created.GetMetadata().GetUid(), toolset.ActorTemplateUID)

	// The golden boot of the toolset template reads its own bundle: the base
	// revision's configuration under the toolset revision's identity.
	binding, err := store.GetBootstrapBinding(t.Context(), "team-a", toolset.ActorTemplateName)
	require.NoError(t, err)
	baseBinding, err := store.GetBootstrapBinding(t.Context(), "team-a", base.ActorTemplateName)
	require.NoError(t, err)
	require.Equal(t, toolset.Revision, binding.Bundle.GetRevision())
	require.Equal(t, baseBinding.Bundle.GetConfigJson(), binding.Bundle.GetConfigJson())
	environment := map[string]string{}
	for _, variable := range created.GetContainers()[0].GetEnv() {
		environment[variable.GetName()] = variable.GetValue()
	}
	var descriptor bootstrap.Descriptor
	require.NoError(t, json.Unmarshal([]byte(environment[bootstrap.Environment]), &descriptor))
	require.NoError(t, descriptor.Verify(binding.Bundle))
	require.Equal(t, toolpath.BinDir("git")+":"+toolpath.BinDir("go"), environment[toolpath.EnvName])

	// Another session naming the same tool images shares the revision.
	again, err := createToolsetSession(t, service, goToolImage())
	require.NoError(t, err)
	require.Equal(t, session.GetPreparedRevision(), again.GetPreparedRevision())
	require.Len(t, templates.created, 1)

	plain, err := createToolsetSession(t, service)
	require.NoError(t, err)
	require.Equal(t, base.Revision, plain.GetPreparedRevision())
}

func TestServiceCreateReportsAToolsetThatCannotStart(t *testing.T) {
	store, templates, _ := toolsetFixture(t)
	templates.ready, templates.failure = false, "GoldenActorNotReady: image pull failed for registry.internal"
	service := NewService(store, serviceTestAuthorizer{}, serviceTestWorkflow{}, WithToolImages(toolsetPolicy(t, store, templates)))

	_, err := createToolsetSession(t, service, goToolImage())
	requireServiceCode(t, err, serviceerrors.CodeFailedPrecondition)
	var serviceErr *serviceerrors.Error
	require.ErrorAs(t, err, &serviceErr)
	require.NotContains(t, serviceErr.Message(), "registry.internal", "Substrate's message stays the cause")
	sessions, err := store.ListSessions(t.Context(), database.SessionQuery{UserID: "alice", Limit: 10})
	require.NoError(t, err)
	require.Empty(t, sessions, "no session is reserved for a toolset that cannot start")
}

func TestServiceCreateRefusesToolImagesWithoutAPolicy(t *testing.T) {
	store, templates, _ := toolsetFixture(t)
	service := NewService(store, serviceTestAuthorizer{}, serviceTestWorkflow{})
	_, err := createToolsetSession(t, service, goToolImage())
	requireServiceCode(t, err, serviceerrors.CodeInvalidArgument)
	require.Empty(t, templates.created)
}

func TestServiceCreateWaitsForTheToolsetWithinTheCallersDeadline(t *testing.T) {
	store, templates, _ := toolsetFixture(t)
	templates.ready = false
	service := NewService(store, serviceTestAuthorizer{}, serviceTestWorkflow{}, WithToolImages(toolsetPolicy(t, store, templates)))
	ctx, cancel := context.WithTimeout(serviceTestContext("alice"), 50*time.Millisecond)
	defer cancel()
	_, err := service.CreateSession(ctx, CreateRequest{Agent: &apiv1.ResourceReference{Namespace: "team-a", Name: "assistant"}, RequestID: "request-1", ToolImages: []*apiv1.SessionToolImage{goToolImage()}})
	requireServiceCode(t, err, serviceerrors.CodeUnavailable)
	require.Len(t, templates.created, 1)

	templates.ready = true
	session, err := service.CreateSession(serviceTestContext("alice"), CreateRequest{Agent: &apiv1.ResourceReference{Namespace: "team-a", Name: "assistant"}, RequestID: "request-1", ToolImages: []*apiv1.SessionToolImage{goToolImage()}})
	require.NoError(t, err, "a retry continues the wait")
	require.Len(t, templates.created, 1)
	require.NotEmpty(t, session.GetPreparedRevision())
}

func TestRepointQuiescedLeavesAToolsetSessionOfThisRelease(t *testing.T) {
	store, templates, _ := toolsetFixture(t)
	policy := toolsetPolicy(t, store, templates)
	service := NewService(store, serviceTestAuthorizer{}, serviceTestWorkflow{}, WithToolImages(policy))
	reserved, err := createToolsetSession(t, service, goToolImage())
	require.NoError(t, err)
	actors := &lifecycleTestActors{actors: map[string]*ateapipb.Actor{}}
	workflow := NewActorWorkflow(store, actors, make(chan struct{}, 1), time.Second, WithSessionToolImages(policy))
	session, err := workflow.Create(t.Context(), reserved)
	require.NoError(t, err)

	toolsetBaseRevision(t, store.Client, templates, "help more")
	stays, err := workflow.RepointQuiesced(t.Context(), session)
	require.NoError(t, err)
	require.Equal(t, session.GetPreparedRevision(), stays.GetPreparedRevision(), "a session this release prepared keeps its revision")
	require.Len(t, templates.created, 1, "no toolset is prepared for it")
	require.Equal(t, 0, actors.repointCalls)
}

func TestRepointQuiescedMovesAConvertedToolsetSessionOntoTheToolsetOfTheCurrentRevision(t *testing.T) {
	store, templates, current := toolsetFixture(t)
	policy := toolsetPolicy(t, store, templates)
	// A toolset revision converted from the line's 1.x schema carries no
	// bootstrap bundle.
	converted := *current
	converted.Revision, converted.ActorTemplateName, converted.ActorTemplateUID = strings.Repeat("c", 64), "assistant-converted-toolset", "uid-converted"
	converted.SourceSnapshot = []byte(`{"name":"assistant"}`)
	require.NoError(t, store.ReserveToolsetRevision(t.Context(), converted))
	request := &apiv1.Session{Id: uuid.NewString(), Creator: "alice", Agent: &apiv1.AgentProvenance{Ref: &apiv1.ResourceReference{Namespace: "team-a", Name: "assistant"}},
		ToolImages: []*apiv1.SessionToolImage{goToolImage()}}
	reserved, _, err := store.CreateToolsetSession(t.Context(), request, uuid.NewString(), converted.Revision)
	require.NoError(t, err)
	actors := &lifecycleTestActors{actors: map[string]*ateapipb.Actor{}}
	workflow := NewActorWorkflow(store, actors, make(chan struct{}, 1), time.Second, WithSessionToolImages(policy))
	session, err := workflow.Create(t.Context(), reserved)
	require.NoError(t, err)
	name := substrate.ActorName(session.GetId())

	templates.ready = false
	pending, err := workflow.RepointQuiesced(t.Context(), session)
	require.NoError(t, err)
	require.Equal(t, converted.Revision, pending.GetPreparedRevision(), "the session stays until its toolset's golden snapshot is ready")
	require.Len(t, templates.created, 1)
	require.Equal(t, 0, actors.repointCalls)

	templates.ready = true
	moved, err := workflow.RepointQuiesced(t.Context(), session)
	require.NoError(t, err)
	require.NotEqual(t, converted.Revision, moved.GetPreparedRevision())
	require.Len(t, templates.created, 1)
	target, err := store.Client.GetRuntimeRevision(t.Context(), moved.GetPreparedRevision())
	require.NoError(t, err)
	require.Contains(t, string(target.SourceSnapshot), `"base": "`+current.Revision+`"`)
	actor, err := actors.GetActor(t.Context(), "team-a", name)
	require.NoError(t, err)
	require.Equal(t, target.ActorTemplateName, actor.GetActorTemplate().GetName())
	require.Equal(t, target.Revision, actors.policyRevision, "the Actor takes the toolset revision's egress policy")
	require.True(t, proto.Equal(goToolImage(), moved.GetToolImages()[0]))

	// Once moved, the session is one of this release and stays.
	toolsetBaseRevision(t, store.Client, templates, "help even more")
	stays, err := workflow.RepointQuiesced(t.Context(), moved)
	require.NoError(t, err)
	require.Equal(t, moved.GetPreparedRevision(), stays.GetPreparedRevision())
	require.Equal(t, 1, actors.repointCalls)
}

func TestRepointQuiescedLeavesAConvertedToolsetSessionWhoseToolImagesAreNoLongerAdmitted(t *testing.T) {
	store, templates, current := toolsetFixture(t)
	converted := *current
	converted.Revision, converted.ActorTemplateName, converted.ActorTemplateUID = strings.Repeat("c", 64), "assistant-converted-toolset", "uid-converted"
	converted.SourceSnapshot = []byte(`{"name":"assistant"}`)
	require.NoError(t, store.ReserveToolsetRevision(t.Context(), converted))
	request := &apiv1.Session{Id: uuid.NewString(), Creator: "alice", Agent: &apiv1.AgentProvenance{Ref: &apiv1.ResourceReference{Namespace: "team-a", Name: "assistant"}},
		ToolImages: []*apiv1.SessionToolImage{goToolImage()}}
	reserved, _, err := store.CreateToolsetSession(t.Context(), request, uuid.NewString(), converted.Revision)
	require.NoError(t, err)
	narrowed, err := NewToolImages([]string{"registry.example.com/other"}, nil, store, templates)
	require.NoError(t, err)
	actors := &lifecycleTestActors{actors: map[string]*ateapipb.Actor{}}
	workflow := NewActorWorkflow(store, actors, make(chan struct{}, 1), time.Second, WithSessionToolImages(narrowed))
	session, err := workflow.Create(t.Context(), reserved)
	require.NoError(t, err)

	stays, err := workflow.RepointQuiesced(t.Context(), session)
	require.NoError(t, err)
	require.Equal(t, converted.Revision, stays.GetPreparedRevision())
	require.Empty(t, templates.created)
	require.Equal(t, 0, actors.repointCalls)
}
