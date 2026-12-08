package database

import (
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/stretchr/testify/require"
)

func TestQuiescenceFailureStaysUntilABoundaryRecordsItsSnapshot(t *testing.T) {
	client, session, task, version := deletionTaskFixture(t, a2a.TaskStateCompleted)
	require.NoError(t, client.SettleSessionTask(t.Context(), session.Id, string(task.ID), version))
	held, err := client.ClaimSessionQuiescence(t.Context())
	require.NoError(t, err)

	require.ErrorIs(t, client.RecordSessionQuiescenceFailure(t.Context(), held, "SuspendFailed", ""), ErrFailedPrecondition)
	require.NoError(t, client.RecordSessionQuiescenceFailure(t.Context(), held, "SuspendFailed", "deadline exceeded"))
	got, err := client.GetSessionByID(t.Context(), session.Id)
	require.NoError(t, err)
	failure := got.GetLastQuiescenceFailure()
	require.Equal(t, string(task.ID), failure.GetTaskId())
	require.Equal(t, "SuspendFailed", failure.GetReason())
	require.Equal(t, "deadline exceeded", failure.GetMessage())
	require.NotNil(t, failure.GetFailedAt())

	_, err = client.db.Exec(t.Context(), `UPDATE session_task_event SET quiescence_expires_at = clock_timestamp() - interval '1 second' WHERE sequence = $1`, held.Version)
	require.NoError(t, err)
	successor, err := client.ClaimSessionQuiescence(t.Context())
	require.NoError(t, err)
	require.ErrorIs(t, client.RecordSessionQuiescenceFailure(t.Context(), held, "SuspendFailed", "late"), ErrNotFound,
		"a stopped holder's failure is not recorded once the claim moved on")
	got, err = client.GetSessionByID(t.Context(), session.Id)
	require.NoError(t, err)
	require.Equal(t, "deadline exceeded", got.GetLastQuiescenceFailure().GetMessage())

	snapshot := &SessionTaskSnapshot{Atespace: "team-a", URI: "s3://snapshots/" + successor.TaskID, Fidelity: "SNAPSHOT_FIDELITY_VOLUMES"}
	require.NoError(t, client.FinishSessionQuiescence(t.Context(), successor, snapshot))
	got, err = client.GetSessionByID(t.Context(), session.Id)
	require.NoError(t, err)
	require.Nil(t, got.GetLastQuiescenceFailure())
}
