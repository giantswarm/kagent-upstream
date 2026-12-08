package database

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
)

func TestSessionRecordIncludesADeletedSessionsTombstone(t *testing.T) {
	client := NewClient(setupTestDB(t), "public")
	ctx := t.Context()
	sessionFixture(t, client, ctx, "team-a", "revision-1", "assistant", "kagent")
	created, _, err := client.CreateSession(ctx, newSessionRequest(uuid.NewString(), "assistant", "kagent", ""), "tombstone")
	require.NoError(t, err)
	_, err = finishSessionOperation(ctx, client, created.Id, apiv1.RuntimeOperation_RUNTIME_OPERATION_CREATE, "actor.example.com")
	require.NoError(t, err)
	_, err = finishSessionOperation(ctx, client, created.Id, apiv1.RuntimeOperation_RUNTIME_OPERATION_DELETE, "")
	require.NoError(t, err)

	_, err = client.GetSessionByID(ctx, created.Id)
	require.ErrorIs(t, err, ErrNotFound)
	tombstone, err := client.GetSessionRecord(ctx, created.Id)
	require.NoError(t, err)
	require.Equal(t, created.Id, tombstone.Id)
	require.Equal(t, apiv1.RuntimeState_RUNTIME_STATE_DELETED, tombstone.State)
}
