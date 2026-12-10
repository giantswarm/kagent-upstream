package database

import (
	"strings"
	"testing"

	a2apb "github.com/a2aproject/a2a-go/v2/a2apb/v1"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kagent-dev/kagent/go/api/bootstrap"
	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
)

func TestConvertedSessionsAreListedByID(t *testing.T) {
	client, ctx := NewClient(setupTestDB(t), "public"), t.Context()
	sessionFixture(t, client, ctx, "team-a", "revision-1", "assistant", "kagent")
	readySession := func() *apiv1.Session {
		t.Helper()
		session, _, err := client.CreateSession(ctx, newSessionRequest(uuid.NewString(), "assistant", "kagent", ""), uuid.NewString())
		require.NoError(t, err)
		session, err = markSessionReady(ctx, client, session.Id, "agent.example")
		require.NoError(t, err)
		return session
	}
	ids := func(sessions []*apiv1.Session) []string {
		result := make([]string, 0, len(sessions))
		for _, session := range sessions {
			result = append(result, session.GetId())
		}
		return result
	}
	first, second := readySession(), readySession()
	if first.Id > second.Id {
		first, second = second, first
	}
	suspending := readySession()
	_, err := client.BeginSessionOperation(ctx, suspending.Id, apiv1.RuntimeOperation_RUNTIME_OPERATION_SUSPEND, false)
	require.NoError(t, err)

	listed, err := client.ListConvertedSessions(ctx, "", 10)
	require.NoError(t, err)
	require.Empty(t, listed, "the agent has no revision of this release to move to yet")
	_, err = client.GetConversionTarget(ctx, "revision-1")
	require.ErrorIs(t, err, ErrNotFound)

	// The agent is re-rendered by this release: its revision publishes a
	// bootstrap bundle, which the converted revision-1 has none of.
	current := recordCurrentRevision(t, client, strings.Repeat("2", 64))
	moved := readySession()
	require.Equal(t, current.Revision, moved.GetPreparedRevision(), "a new session takes the current revision")

	resolved, err := client.GetConversionTarget(ctx, "revision-1")
	require.NoError(t, err)
	require.Equal(t, current.Revision, resolved.Revision, "the current revision of the agent revision-1 was rendered for")
	require.Equal(t, current.ActorTemplateName, resolved.ActorTemplateName)

	listed, err = client.ListConvertedSessions(ctx, "", 10)
	require.NoError(t, err)
	require.Equal(t, []string{first.Id, second.Id}, ids(listed), "READY sessions without an operation on the converted revision, by id; the new session is on the current one")
	require.Equal(t, "revision-1", listed[0].GetPreparedRevision())

	listed, err = client.ListConvertedSessions(ctx, "", 1)
	require.NoError(t, err)
	require.Equal(t, []string{first.Id}, ids(listed))
	listed, err = client.ListConvertedSessions(ctx, first.Id, 1)
	require.NoError(t, err)
	require.Equal(t, []string{second.Id}, ids(listed), "the page after an id")

	dispatch := uuid.New()
	require.NoError(t, client.ReserveSessionDispatch(ctx, second.Id, dispatch, "next"))
	listed, err = client.ListConvertedSessions(ctx, "", 10)
	require.NoError(t, err)
	require.Equal(t, []string{first.Id}, ids(listed), "a session with a turn reserved is left to the turn")
	_, err = client.RevokeSessionDispatch(ctx, second.Id, dispatch, "next")
	require.NoError(t, err)

	_, err = client.RepointSession(ctx, first.Id, "revision-1", current.Revision)
	require.NoError(t, err)
	listed, err = client.ListConvertedSessions(ctx, "", 10)
	require.NoError(t, err)
	require.Equal(t, []string{second.Id}, ids(listed), "a moved session leaves the listing")

	// A session this release prepared keeps its revision when the agent is
	// re-rendered again.
	newer := recordCurrentRevision(t, client, strings.Repeat("3", 64))
	_, err = client.GetConversionTarget(ctx, current.Revision)
	require.ErrorIs(t, err, ErrNotFound, "a revision of this release is pinned")
	listed, err = client.ListConvertedSessions(ctx, "", 10)
	require.NoError(t, err)
	require.Equal(t, []string{second.Id}, ids(listed), "sessions on a superseded revision of this release are not listed")
	resolved, err = client.GetConversionTarget(ctx, "revision-1")
	require.NoError(t, err)
	require.Equal(t, newer.Revision, resolved.Revision)

	// The agent retired: its sessions have no current revision to move to.
	require.NoError(t, client.RetireAgentIdentities(ctx, "team-a", "assistant"))
	listed, err = client.ListConvertedSessions(ctx, "", 10)
	require.NoError(t, err)
	require.Empty(t, listed)
	_, err = client.GetConversionTarget(ctx, "revision-1")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestRepointSessionIsIdempotentAndYieldsToAnOperation(t *testing.T) {
	client, ctx := NewClient(setupTestDB(t), "public"), t.Context()
	sessionFixture(t, client, ctx, "team-a", "revision-1", "assistant", "kagent")
	sessionFixture(t, client, ctx, "team-a", "revision-2", "assistant", "kagent")
	session, _, err := client.CreateSession(ctx, newSessionRequest(uuid.NewString(), "assistant", "kagent", ""), uuid.NewString())
	require.NoError(t, err)
	_, err = markSessionReady(ctx, client, session.Id, "agent.example")
	require.NoError(t, err)
	require.Equal(t, "revision-2", session.GetPreparedRevision(), "a new session takes the current revision")

	moved, err := client.RepointSession(ctx, session.Id, "revision-2", "revision-1")
	require.NoError(t, err)
	require.Equal(t, "revision-1", moved.GetPreparedRevision())
	stored, err := client.GetSessionByID(ctx, session.Id)
	require.NoError(t, err)
	require.Equal(t, "revision-1", stored.GetPreparedRevision(), "the column records the move")
	again, err := client.RepointSession(ctx, session.Id, "revision-2", "revision-1")
	require.NoError(t, err, "a repoint another caller recorded is accepted")
	require.Equal(t, "revision-1", again.GetPreparedRevision())
	require.Equal(t, moved.GetUpdatedAt().AsTime(), again.GetUpdatedAt().AsTime(), "and changes nothing")

	_, err = client.BeginSessionOperation(ctx, session.Id, apiv1.RuntimeOperation_RUNTIME_OPERATION_SUSPEND, false)
	require.NoError(t, err)
	refused, err := client.RepointSession(ctx, session.Id, "revision-1", "revision-2")
	require.ErrorIs(t, err, ErrConflict, "a lifecycle operation that claimed the session wins")
	require.Equal(t, "revision-1", refused.GetPreparedRevision(), "the refusal reports the session as it is")
	require.Equal(t, apiv1.RuntimeOperation_RUNTIME_OPERATION_SUSPEND, refused.GetOperation())
}

// recordCurrentRevision records a revision of this release, with its bootstrap
// bundle, as the current revision of the fixture's agent.
func recordCurrentRevision(t *testing.T, client *Client, id string) RuntimeRevision {
	t.Helper()
	revision := RuntimeRevision{
		Revision: id, Namespace: "team-a", AgentName: "assistant", AgentUID: "assistant-uid",
		SourceSnapshot: []byte("{}"), AgentCard: &a2apb.AgentCard{}, EgressDestinations: []string{},
		ActorTemplateAtespace: "team-a", ActorTemplateName: "assistant-" + id[:12], ActorTemplateUID: "uid-" + id[:12],
	}
	bundle, err := bootstrap.NewBundle(id, []byte(`{}`), []byte(`{}`))
	require.NoError(t, err)
	require.NoError(t, client.UpsertAgentDefinition(t.Context(), AgentDefinition{
		Namespace: "team-a", AgentName: "assistant", AgentUID: "assistant-uid", DesiredRevision: revision.Revision,
	}))
	_, err = client.RecordRuntimeRevision(t.Context(), revision, RecordRevisionOptions{Ready: true, Bootstrap: bundle})
	require.NoError(t, err)
	return revision
}
