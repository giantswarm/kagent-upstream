package database

import (
	"slices"
	"strings"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
	a2apb "github.com/a2aproject/a2a-go/v2/a2apb/v1"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/kagent-dev/kagent/go/api/bootstrap"
	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
)

const toolsetRevisionID = "toolset-revision-1"

func toolsetRevisionOf(base string) RuntimeRevision {
	return RuntimeRevision{
		Revision: toolsetRevisionID, Namespace: "team-a",
		AgentName: "assistant", AgentUID: "assistant-uid",
		SourceSnapshot: []byte(`{"name":"assistant","toolset":{"base":"` + base + `"}}`), AgentCard: &a2apb.AgentCard{},
		EgressDestinations:    []string{"https://proxy.golang.org:443"},
		ActorTemplateAtespace: "team-a", ActorTemplateName: "assistant-toolset",
		ActorTemplateSpecDigest: "toolset-digest",
	}
}

func sessionToolImages() []*apiv1.SessionToolImage {
	return []*apiv1.SessionToolImage{{Name: "go", Oci: "registry.example.com/tools/go@sha256:" + strings.Repeat("a", 64), EgressDestinations: []string{"https://proxy.golang.org"}}}
}

func listedUnreferenced(t *testing.T, client *Client, revision string) bool {
	t.Helper()
	artifacts, err := client.ListUnreferencedRuntimeRevisions(t.Context())
	require.NoError(t, err)
	return slices.ContainsFunc(artifacts, func(artifact RuntimeArtifact) bool { return artifact.Revision == revision })
}

func TestToolsetRevisionIsHeldBackFromCleanupWithinItsGrace(t *testing.T) {
	client, ctx := NewClient(setupTestDB(t), "public"), t.Context()
	sessionFixture(t, client, ctx, "team-a", "revision-1", "assistant", "kagent")

	latest, err := client.GetLatestAgentRevision(ctx, "team-a", "assistant")
	require.NoError(t, err)
	require.Equal(t, "revision-1", latest.Revision)
	_, err = client.GetLatestAgentRevision(ctx, "team-a", "missing")
	require.ErrorIs(t, err, ErrNotFound)

	toolset := toolsetRevisionOf("revision-1")
	require.NoError(t, client.ReserveToolsetRevision(ctx, toolset))
	reserved, err := client.GetRuntimeRevision(ctx, toolset.Revision)
	require.NoError(t, err)
	require.Empty(t, reserved.ActorTemplateUID)
	require.Equal(t, toolset.EgressDestinations, reserved.EgressDestinations)
	require.False(t, listedUnreferenced(t, client, toolset.Revision))
	artifact, err := client.BeginRuntimeRevisionDeletion(ctx, toolset.Revision)
	require.NoError(t, err)
	require.Nil(t, artifact)

	// Binding the template publishes the bundle the golden boot reads.
	bundle, err := bootstrap.NewBundle(strings.Repeat("b", 64), []byte(`{}`), []byte(`{}`))
	require.NoError(t, err)
	toolset.Revision, toolset.ActorTemplateName = bundle.GetRevision(), "assistant-toolset-bound"
	require.NoError(t, client.ReserveToolsetRevision(ctx, toolset))
	toolset.ActorTemplateUID = "toolset-template-uid"
	_, err = client.RecordRuntimeRevision(ctx, toolset, RecordRevisionOptions{Bootstrap: bundle})
	require.NoError(t, err)
	binding, err := client.GetBootstrapBinding(ctx, "team-a", "assistant-toolset-bound")
	require.NoError(t, err)
	require.Equal(t, "toolset-template-uid", binding.ActorTemplateUID)
	require.Equal(t, "toolset-digest", binding.ActorTemplateSpecDigest)
	require.True(t, proto.Equal(bundle, binding.Bundle))
	// A later reservation keeps the binding.
	unbound := toolset
	unbound.ActorTemplateUID = ""
	require.NoError(t, client.ReserveToolsetRevision(ctx, unbound))
	bound, err := client.GetRuntimeRevision(ctx, toolset.Revision)
	require.NoError(t, err)
	require.Equal(t, "toolset-template-uid", bound.ActorTemplateUID)
	require.False(t, listedUnreferenced(t, client, toolset.Revision))

	_, err = client.db.Exec(ctx, `UPDATE runtime_revision SET updated_at = NOW() - interval '31 minutes' WHERE revision = ANY($1)`,
		[]string{toolsetRevisionID, toolset.Revision})
	require.NoError(t, err)
	require.True(t, listedUnreferenced(t, client, toolsetRevisionID))
	require.True(t, listedUnreferenced(t, client, toolset.Revision))
	artifact, err = client.BeginRuntimeRevisionDeletion(ctx, toolset.Revision)
	require.NoError(t, err)
	require.NotNil(t, artifact)
	require.ErrorIs(t, client.ReserveToolsetRevision(ctx, toolset), ErrObjectDeleting)
}

func TestReserveToolsetRevisionRefusesAnAgentNoLongerActive(t *testing.T) {
	client, ctx := NewClient(setupTestDB(t), "public"), t.Context()
	sessionFixture(t, client, ctx, "team-a", "revision-1", "assistant", "kagent")
	toolset := toolsetRevisionOf("revision-1")
	toolset.AgentUID = "another-uid"
	require.ErrorIs(t, client.ReserveToolsetRevision(ctx, toolset), ErrNotFound)
	require.NoError(t, client.RetireAgentIdentities(ctx, "team-a", "assistant"))
	require.ErrorIs(t, client.ReserveToolsetRevision(ctx, toolsetRevisionOf("revision-1")), ErrNotFound)
}

func TestToolsetSessionIsPinnedToItsToolsetRevision(t *testing.T) {
	client, ctx := NewClient(setupTestDB(t), "public"), t.Context()
	sessionFixture(t, client, ctx, "team-a", "revision-1", "assistant", "kagent")
	toolset := toolsetRevisionOf("revision-1")
	require.NoError(t, client.ReserveToolsetRevision(ctx, toolset))

	request := newSessionRequest(uuid.NewString(), "assistant", "kagent", "")
	request.ToolImages = sessionToolImages()
	session, created, err := client.CreateToolsetSession(ctx, request, "request-1", toolset.Revision)
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, toolset.Revision, session.GetPreparedRevision())
	require.Equal(t, "assistant-uid", session.GetAgent().GetUid())
	require.True(t, proto.Equal(request.GetToolImages()[0], session.GetToolImages()[0]))

	_, err = client.db.Exec(ctx, `UPDATE runtime_revision SET updated_at = NOW() - interval '1 hour' WHERE revision = $1`, toolset.Revision)
	require.NoError(t, err)
	require.False(t, listedUnreferenced(t, client, toolset.Revision), "a session references its toolset revision")

	retried, created, err := client.CreateToolsetSession(ctx, proto.CloneOf(request), "request-1", toolset.Revision)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, session.GetId(), retried.GetId())
	other := proto.CloneOf(request)
	other.ToolImages[0].Name = "node"
	_, _, err = client.CreateToolsetSession(ctx, other, "request-1", toolset.Revision)
	require.ErrorIs(t, err, ErrIdempotencyConflict)
	plain := proto.CloneOf(request)
	plain.ToolImages = nil
	_, _, err = client.CreateSession(ctx, plain, "request-1")
	require.ErrorIs(t, err, ErrIdempotencyConflict)

	require.NoError(t, client.RetireAgentIdentities(ctx, "team-a", "assistant"))
	_, _, err = client.CreateToolsetSession(ctx, newSessionRequest(uuid.NewString(), "assistant", "kagent", ""), "request-2", toolset.Revision)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestToolsetSessionCheckpointAndForkKeepItsToolImages(t *testing.T) {
	client, ctx := NewClient(setupTestDB(t), "public"), t.Context()
	sessionFixture(t, client, ctx, "team-a", "revision-1", "assistant", "kagent")
	toolset := toolsetRevisionOf("revision-1")
	require.NoError(t, client.ReserveToolsetRevision(ctx, toolset))
	request := newSessionRequest(uuid.NewString(), "assistant", "kagent", "")
	request.ToolImages = sessionToolImages()
	source, _, err := client.CreateToolsetSession(ctx, request, "source-request", toolset.Revision)
	require.NoError(t, err)
	_, err = markSessionReady(ctx, client, source.GetId(), "source.example")
	require.NoError(t, err)

	task := newSessionTask("task-1", "message-1")
	task.ContextID = source.GetContextId()
	task.History[0].ContextID = source.GetContextId()
	task.History[0].TaskID = task.ID
	task.Status.Message = &a2a.Message{ID: "message-1", Role: a2a.MessageRoleAgent, TaskID: task.ID, ContextID: source.GetContextId()}
	_, err = client.CreateRuntimeTask(ctx, source.GetId(), taskMutationHash("message-request-1"), task, "")
	require.NoError(t, err)
	task.Status.State = a2a.TaskStateCompleted
	require.NoError(t, saveRuntimeTask(t, client, source.GetId(), task, task,
		&SessionTaskSnapshot{Atespace: "team-a", URI: "s3://snapshots/snapshot-1", Fidelity: "SNAPSHOT_FIDELITY_VOLUMES"}))

	checkpoint, _, err := client.ReserveSessionCheckpoint(ctx, &apiv1.Checkpoint{Id: uuid.NewString(), SessionId: source.GetId(), HeadTaskId: "task-1"}, "alice", "checkpoint-request")
	require.NoError(t, err)
	require.True(t, proto.Equal(request.GetToolImages()[0], checkpoint.GetToolImages()[0]))
	_, err = client.FinalizeSessionCheckpoint(ctx, checkpoint.GetId(), "tag-uid", "s3://tags/checkpoint", "")
	require.NoError(t, err)

	fork, _, err := client.ForkSession(ctx, checkpoint.GetId(), "alice", "fork-request", uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, toolset.Revision, fork.GetPreparedRevision())
	require.Len(t, fork.GetToolImages(), 1)
	require.True(t, proto.Equal(request.GetToolImages()[0], fork.GetToolImages()[0]))
}
