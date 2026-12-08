package database

import (
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/stretchr/testify/require"
)

func TestQuiescenceClaimWhoseLeaseRanOutIsTakenOver(t *testing.T) {
	client, session, task, version := deletionTaskFixture(t, a2a.TaskStateCompleted)
	require.NoError(t, client.SettleSessionTask(t.Context(), session.Id, string(task.ID), version))
	stopped, err := client.ClaimSessionQuiescence(t.Context())
	require.NoError(t, err)
	require.False(t, stopped.TakenOver)

	_, err = client.ClaimSessionQuiescence(t.Context())
	require.ErrorIs(t, err, ErrNotFound, "a claim under a live lease is not claimed again")
	pending, err := client.HasPendingSessionQuiescence(t.Context())
	require.NoError(t, err)
	require.False(t, pending)

	_, err = client.db.Exec(t.Context(), `UPDATE session_task_event SET quiescence_expires_at = clock_timestamp() - interval '1 second' WHERE sequence = $1`, stopped.Version)
	require.NoError(t, err)
	pending, err = client.HasPendingSessionQuiescence(t.Context())
	require.NoError(t, err)
	require.True(t, pending, "a claim whose lease ran out is pending again")

	successor, err := client.ClaimSessionQuiescence(t.Context())
	require.NoError(t, err)
	require.True(t, successor.TakenOver)
	require.Equal(t, stopped.Version, successor.Version)
	require.NotEqual(t, stopped.ExecutorID, successor.ExecutorID)

	snapshot := &SessionTaskSnapshot{Atespace: "team-a", URI: "s3://snapshots/" + successor.TaskID, Fidelity: "SNAPSHOT_FIDELITY_VOLUMES"}
	require.ErrorIs(t, client.FinishSessionQuiescence(t.Context(), stopped, snapshot), ErrNotFound, "the stopped holder no longer owns the claim")
	require.NoError(t, client.FinishSessionQuiescence(t.Context(), successor, snapshot))

	var expires *string
	require.NoError(t, client.db.QueryRow(t.Context(), `SELECT quiescence_expires_at::text FROM session_task_event WHERE sequence = $1`, successor.Version).Scan(&expires))
	require.Nil(t, expires, "a finished claim holds no lease")
}

func TestQuiescenceClaimWithoutALeaseIsTakenOver(t *testing.T) {
	client, session, task, version := deletionTaskFixture(t, a2a.TaskStateCompleted)
	require.NoError(t, client.SettleSessionTask(t.Context(), session.Id, string(task.ID), version))
	held, err := client.ClaimSessionQuiescence(t.Context())
	require.NoError(t, err)
	// A claim converted from a 1.x database carries no lease.
	_, err = client.db.Exec(t.Context(), `UPDATE session_task_event SET quiescence_expires_at = NULL WHERE sequence = $1`, held.Version)
	require.NoError(t, err)

	successor, err := client.ClaimSessionQuiescence(t.Context())
	require.NoError(t, err)
	require.True(t, successor.TakenOver)
}
