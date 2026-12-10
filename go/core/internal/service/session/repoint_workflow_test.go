package session

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	a2apb "github.com/a2aproject/a2a-go/v2/a2apb/v1"
	"github.com/stretchr/testify/require"
	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/kagent-dev/kagent/go/api/bootstrap"
	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	"github.com/kagent-dev/kagent/go/core/internal/database"
	"github.com/kagent-dev/kagent/go/core/internal/substrate"
)

// RepointActor moves a suspended Actor onto another template as Substrate
// does: an Actor already there is returned as it is, a live one is refused.
func (a *lifecycleTestActors) RepointActor(_ context.Context, atespace, name, templateAtespace, templateName string) (*ateapipb.Actor, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.repointErr != nil {
		return nil, a.repointErr
	}
	actor := a.actors[actorKey(atespace, name)]
	if actor == nil {
		return nil, status.Error(codes.NotFound, "missing")
	}
	if template := actor.GetActorTemplate(); template.GetAtespace() == templateAtespace && template.GetName() == templateName {
		return proto.CloneOf(actor), nil
	}
	if actor.GetStatus().GetState() != ateapipb.ActorState_ACTOR_STATE_SUSPENDED {
		return nil, status.Error(codes.FailedPrecondition, "actor is not suspended")
	}
	actor.ActorTemplate = &ateapipb.ObjectRef{Atespace: templateAtespace, Name: templateName}
	a.repointCalls++
	return proto.CloneOf(actor), nil
}

// supersedingRevision re-renders the fixture's agent with this release: a
// revision on another ActorTemplate, with its bootstrap bundle, becomes its
// current revision. The fixture's revision-1 carries none, like a revision
// converted from the line's 1.x schema.
func supersedingRevision(t *testing.T, store *lifecycleTestStore) *database.RuntimeRevision {
	t.Helper()
	current := database.RuntimeRevision{
		Revision: strings.Repeat("2", 64), Namespace: "team-a", AgentName: "assistant", AgentUID: "template-uid",
		SourceSnapshot: []byte("{}"), AgentCard: &a2apb.AgentCard{Name: "assistant"}, EgressDestinations: []string{"https://api.example"},
		ActorTemplateAtespace: "team-a", ActorTemplateName: "assistant-kagent-revision-2", ActorTemplateUID: "actor-template-uid-2",
	}
	require.NoError(t, store.UpsertAgentDefinition(t.Context(), database.AgentDefinition{Namespace: "team-a", AgentName: "assistant", AgentUID: "template-uid", DesiredRevision: current.Revision}))
	bundle, err := bootstrap.NewBundle(current.Revision, []byte(`{}`), []byte(`{}`))
	require.NoError(t, err)
	_, err = store.RecordRuntimeRevision(t.Context(), current, database.RecordRevisionOptions{Ready: true, Bootstrap: bundle})
	require.NoError(t, err)
	return &current
}

func TestRepointQuiescedMovesASuspendedActorOntoTheCurrentRevision(t *testing.T) {
	store, session := lifecycleFixture(t)
	actors := &lifecycleTestActors{actors: map[string]*ateapipb.Actor{}}
	workflow := NewActorWorkflow(store, actors, make(chan struct{}, 1), time.Second)
	session, err := workflow.Create(t.Context(), session)
	require.NoError(t, err)
	name := substrate.ActorName(session.Id)

	unchanged, err := workflow.RepointQuiesced(t.Context(), session)
	require.NoError(t, err)
	require.Equal(t, "revision-1", unchanged.GetPreparedRevision(), "a session on its agent's current revision stays")
	require.Equal(t, 0, actors.repointCalls)

	current := supersedingRevision(t, store)
	policyCalls := actors.policyCalls
	moved, err := workflow.RepointQuiesced(t.Context(), session)
	require.NoError(t, err)
	require.Equal(t, current.Revision, moved.GetPreparedRevision())
	actor, err := actors.GetActor(t.Context(), "team-a", name)
	require.NoError(t, err)
	require.Equal(t, current.ActorTemplateName, actor.GetActorTemplate().GetName(), "the Actor runs on the current revision's template")
	require.Equal(t, ateapipb.ActorState_ACTOR_STATE_SUSPENDED, actor.GetStatus().GetState(), "and stays suspended until a turn wakes it")
	require.Equal(t, actorKey("team-a", name), actors.policyActor)
	require.Equal(t, current.Revision, actors.policyRevision, "the Actor takes the current revision's egress policy")
	require.Equal(t, policyCalls+1, actors.policyCalls)
	stored, err := store.GetSessionByID(t.Context(), session.Id)
	require.NoError(t, err)
	require.Equal(t, current.Revision, stored.GetPreparedRevision(), "the session is recorded on the current revision")

	again, err := workflow.RepointQuiesced(t.Context(), moved)
	require.NoError(t, err)
	require.Equal(t, current.Revision, again.GetPreparedRevision())
	require.Equal(t, 1, actors.repointCalls, "a moved Actor is left as it is")

	// The gateway, holding a session read before the sweep moved it, finds the
	// Actor moved and records nothing new.
	stale, err := workflow.RepointQuiesced(t.Context(), session)
	require.NoError(t, err)
	require.Equal(t, current.Revision, stale.GetPreparedRevision())
	require.Equal(t, 1, actors.repointCalls)

	// Moved, the session is one of this release: a later re-render leaves it
	// on its revision, as upstream pins every session.
	newer := database.RuntimeRevision{
		Revision: strings.Repeat("3", 64), Namespace: "team-a", AgentName: "assistant", AgentUID: "template-uid",
		SourceSnapshot: []byte("{}"), AgentCard: &a2apb.AgentCard{Name: "assistant"}, EgressDestinations: []string{},
		ActorTemplateAtespace: "team-a", ActorTemplateName: "assistant-kagent-revision-3", ActorTemplateUID: "actor-template-uid-3",
	}
	require.NoError(t, store.UpsertAgentDefinition(t.Context(), database.AgentDefinition{Namespace: "team-a", AgentName: "assistant", AgentUID: "template-uid", DesiredRevision: newer.Revision}))
	bundle, err := bootstrap.NewBundle(newer.Revision, []byte(`{}`), []byte(`{}`))
	require.NoError(t, err)
	_, err = store.RecordRuntimeRevision(t.Context(), newer, database.RecordRevisionOptions{Ready: true, Bootstrap: bundle})
	require.NoError(t, err)
	pinned, err := workflow.RepointQuiesced(t.Context(), again)
	require.NoError(t, err)
	require.Equal(t, current.Revision, pinned.GetPreparedRevision())
	require.Equal(t, 1, actors.repointCalls)
}

func TestRepointQuiescedLeavesARefusedOrLiveActor(t *testing.T) {
	store, session := lifecycleFixture(t)
	actors := &lifecycleTestActors{actors: map[string]*ateapipb.Actor{}}
	workflow := NewActorWorkflow(store, actors, make(chan struct{}, 1), time.Second)
	session, err := workflow.Create(t.Context(), session)
	require.NoError(t, err)
	supersedingRevision(t, store)
	policyCalls := actors.policyCalls

	actors.repointErr = status.Error(codes.FailedPrecondition, "volume layout differs")
	refused, err := workflow.RepointQuiesced(t.Context(), session)
	require.NoError(t, err, "a template Substrate refuses is not an error")
	require.Equal(t, "revision-1", refused.GetPreparedRevision(), "the session stays on its prepared revision")
	require.Equal(t, policyCalls, actors.policyCalls)

	actors.repointErr = nil
	running, err := actors.ResumeActor(t.Context(), "team-a", substrate.ActorName(session.Id))
	require.NoError(t, err)
	require.Equal(t, ateapipb.ActorState_ACTOR_STATE_RUNNING, running.GetStatus().GetState())
	live, err := workflow.RepointQuiesced(t.Context(), session)
	require.NoError(t, err)
	require.Equal(t, "revision-1", live.GetPreparedRevision(), "a live Actor is never moved")
	require.Equal(t, 0, actors.repointCalls)
	stored, err := store.GetSessionByID(t.Context(), session.Id)
	require.NoError(t, err)
	require.Equal(t, "revision-1", stored.GetPreparedRevision())
}

// claimedStore answers every repoint record as a lifecycle operation that
// claimed the session first, with the session still on its revision.
type claimedStore struct {
	*lifecycleTestStore
}

func (s *claimedStore) RepointSession(ctx context.Context, sessionID, _, _ string) (*apiv1.Session, error) {
	session, err := s.GetSessionByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	return session, fmt.Errorf("claimed: %w", database.ErrConflict)
}

func TestRepointQuiescedGoesBackWhenALifecycleOperationClaimedTheSession(t *testing.T) {
	store, session := lifecycleFixture(t)
	actors := &lifecycleTestActors{actors: map[string]*ateapipb.Actor{}}
	session, err := NewActorWorkflow(store, actors, make(chan struct{}, 1), time.Second).Create(t.Context(), session)
	require.NoError(t, err)
	supersedingRevision(t, store)

	_, err = NewActorWorkflow(&claimedStore{store}, actors, make(chan struct{}, 1), time.Second).RepointQuiesced(t.Context(), session)
	require.ErrorIs(t, err, database.ErrConflict)
	actor, err := actors.GetActor(t.Context(), "team-a", substrate.ActorName(session.Id))
	require.NoError(t, err)
	require.Equal(t, store.revision.ActorTemplateName, actor.GetActorTemplate().GetName(), "the Actor goes back to the template of the revision the session records")
	require.Equal(t, 2, actors.repointCalls)
	require.Equal(t, store.revision.Revision, actors.policyRevision, "with that revision's egress policy")
}
