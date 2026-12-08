package database

import (
	"context"
	"fmt"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
)

// SessionQuiescence grants one worker permission to suspend an idle session
// and record its snapshot. Task publication has already completed. TakenOver
// is set when the claim's previous holder let its lease run out.
type SessionQuiescence struct {
	Session    *apiv1.Session
	TaskID     string
	State      a2a.TaskState
	Version    int64
	ExecutorID uuid.UUID
	TakenOver  bool
}

// QuiescenceLease bounds one holder's claim: its quiesce runs under
// RuntimeOperationTimeout, and a claim whose lease ran out is claimed again.
// The next holder quiesces under a newer fencing token, so a late Suspend of
// the previous one is refused by Substrate.
const QuiescenceLease = RuntimeOperationTimeout + 30*time.Second

// HasPendingSessionQuiescence includes ready sessions temporarily blocked by
// dispatch, checkpoints, lifecycle operations, or row locks. Work claimed
// under a live lease is excluded; an expired claim is pending again.
// Suspended/deleted sessions need no automatic runtime work.
func (c *Client) HasPendingSessionQuiescence(ctx context.Context) (bool, error) {
	return queryOne(ctx, c.db, `
		SELECT EXISTS (
			SELECT 1 FROM session_task_event e JOIN session_record i ON i.history_id = e.history_id
			WHERE e.published AND e.quiescence_pending = TRUE
			  AND (e.quiescence_executor_id IS NULL OR e.quiescence_expires_at IS NULL OR e.quiescence_expires_at <= clock_timestamp())
			  AND i.state = 'RUNTIME_STATE_READY'
		)
	`, pgx.RowTo[bool])
}

// ClaimSessionQuiescence claims an idle session at its latest settled task
// version. A new turn supersedes unclaimed idle work; a claim blocks task writes,
// checkpoints, and explicit lifecycle operations until it finishes. Missing work
// returns ErrNotFound. A claim whose lease ran out is claimed again with
// TakenOver set: its holder's outcome is uncertain, and the new holder settles
// it from the Actor under a newer fencing token.
func (c *Client) ClaimSessionQuiescence(ctx context.Context) (*SessionQuiescence, error) {
	var result *SessionQuiescence
	err := c.withTx(ctx, func(tx pgx.Tx) error {
		type candidate struct {
			SessionID string
			TaskID    string
			Sequence  int64
			TakenOver bool
		}
		row, err := queryOne(ctx, tx, `
			SELECT i.id::text AS session_id, e.task_id, e.sequence,
			    e.quiescence_executor_id IS NOT NULL AS taken_over
			FROM session_task_event e JOIN session_record i ON i.history_id = e.history_id
			WHERE e.published AND e.quiescence_pending = TRUE
			  AND (e.quiescence_executor_id IS NULL OR e.quiescence_expires_at IS NULL OR e.quiescence_expires_at <= clock_timestamp())
			  AND i.state = 'RUNTIME_STATE_READY'
			  AND i.operation = 'RUNTIME_OPERATION_NONE'
			  AND (i.dispatch_expires_at IS NULL OR i.dispatch_expires_at <= clock_timestamp())
			  AND NOT EXISTS (SELECT 1 FROM session_checkpoint WHERE source_session_id = i.id AND state = 'CREATING')
			ORDER BY e.sequence LIMIT 1 FOR UPDATE OF i SKIP LOCKED
		`, pgx.RowToStructByName[candidate])
		if err != nil {
			return notFoundOr(err)
		}
		session, err := readSession(ctx, tx, row.SessionID)
		if err != nil {
			return err
		}
		if session.State != "RUNTIME_STATE_READY" || session.Operation != "RUNTIME_OPERATION_NONE" {
			return ErrNotFound
		}
		stored, err := readSessionTask(ctx, tx, session.HistoryID, row.TaskID)
		if err != nil {
			return err
		}
		task, err := unmarshalSessionTask(stored.Data)
		if err != nil {
			return err
		}
		value, err := toSession(session)
		if err != nil {
			return err
		}
		result = &SessionQuiescence{Session: value, TaskID: row.TaskID, State: task.Status.State, Version: row.Sequence, ExecutorID: uuid.New(), TakenOver: row.TakenOver}
		// Recheck after locking: the candidate query's snapshot may predate a
		// new turn that committed just before we acquired the session lock.
		tag, err := tx.Exec(ctx, `
			UPDATE session_task_event e SET quiescence_executor_id = $2,
			    quiescence_expires_at = clock_timestamp() + $4 * interval '1 millisecond'
			WHERE e.sequence = $1 AND e.published AND e.quiescence_pending
			  AND (e.quiescence_executor_id IS NULL OR e.quiescence_expires_at IS NULL OR e.quiescence_expires_at <= clock_timestamp())
			  AND NOT EXISTS (SELECT 1 FROM session WHERE id = $3 AND dispatch_expires_at > clock_timestamp())
			  AND NOT EXISTS (SELECT 1 FROM session_checkpoint WHERE source_session_id = $3 AND state = 'CREATING')
		`, result.Version, result.ExecutorID, session.ID, QuiescenceLease.Milliseconds())
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrNotFound
		}
		return nil
	})
	return result, err
}

// FinishSessionQuiescence records a claimed suspension outcome and releases
// the session for new execution. Every settled task requires the matching snapshot.
// Retries are harmless, and a stale claim cannot release another operation.
// Task state and history remain readable throughout lifecycle work.
func (c *Client) FinishSessionQuiescence(ctx context.Context, work *SessionQuiescence, snapshot *SessionTaskSnapshot) error {
	if work == nil || work.ExecutorID == uuid.Nil {
		return fmt.Errorf("claimed task boundary is required")
	}
	if snapshot == nil || snapshot.URI == "" || snapshot.Atespace == "" || snapshot.Fidelity == "" {
		return fmt.Errorf("task quiescence requires a runtime snapshot")
	}
	return c.withTx(ctx, func(tx pgx.Tx) error {
		session, err := lockSession(ctx, tx, work.Session.Id)
		if err != nil {
			return notFoundOr(err)
		}
		if session.State == "RUNTIME_STATE_DELETED" {
			return ErrNotFound
		}
		pending, err := queryOne(ctx, tx, `
			SELECT quiescence_pending FROM session_task_event
			WHERE sequence = $1 AND history_id = $2 AND task_id = $3 AND quiescence_executor_id = $4
		`, pgx.RowTo[bool], work.Version, session.HistoryID, work.TaskID, work.ExecutorID)
		if err != nil {
			return notFoundOr(err)
		}
		if !pending {
			return nil
		}
		stored, err := readSessionTask(ctx, tx, session.HistoryID, work.TaskID)
		if err != nil {
			return err
		}
		if stored.State != string(work.State) {
			return ErrConflict
		}
		if snapshot != nil {
			if err := execSQL(ctx, tx, `
				UPDATE session_task SET snapshot_atespace = $3, snapshot_uri = $4,
				    snapshot_fidelity = $5, history_sequence = $6
				WHERE history_id = $1 AND id = $2
			`, session.HistoryID, work.TaskID, snapshot.Atespace, snapshot.URI, snapshot.Fidelity, work.Version); err != nil {
				return err
			}
			if err := execSQL(ctx, tx, `
				UPDATE session_task_event SET snapshot_atespace = $2, snapshot_uri = $3, snapshot_fidelity = $4
				WHERE sequence = $1
			`, work.Version, snapshot.Atespace, snapshot.URI, snapshot.Fidelity); err != nil {
				return err
			}
		}
		if err := clearQuiescenceFailure(ctx, tx, session); err != nil {
			return err
		}
		return execSQL(ctx, tx, `
			UPDATE session_task_event SET quiescence_pending = FALSE, quiescence_expires_at = NULL WHERE sequence = $1
		`, work.Version)
	})
}

// RecordSessionQuiescenceFailure stores on the session why its claimed
// boundary's suspend failed, while the claim is still this holder's. The claim
// stays held: the boundary is suspended again once its lease runs out.
func (c *Client) RecordSessionQuiescenceFailure(ctx context.Context, work *SessionQuiescence, reason, message string) error {
	if work == nil || work.ExecutorID == uuid.Nil {
		return fmt.Errorf("claimed task boundary is required")
	}
	if reason == "" || message == "" {
		return fmt.Errorf("quiescence failure requires a reason and a message: %w", ErrFailedPrecondition)
	}
	return c.withTx(ctx, func(tx pgx.Tx) error {
		row, err := lockSession(ctx, tx, work.Session.Id)
		if err != nil {
			return notFoundOr(err)
		}
		if row.State == "RUNTIME_STATE_DELETED" {
			return ErrNotFound
		}
		pending, err := queryOne(ctx, tx, `
			SELECT quiescence_pending FROM session_task_event
			WHERE sequence = $1 AND history_id = $2 AND task_id = $3 AND quiescence_executor_id = $4
		`, pgx.RowTo[bool], work.Version, row.HistoryID, work.TaskID, work.ExecutorID)
		if err != nil {
			return notFoundOr(err)
		}
		if !pending {
			return nil
		}
		session, err := toSession(row)
		if err != nil {
			return err
		}
		session.LastQuiescenceFailure = &apiv1.QuiescenceFailure{
			TaskId: work.TaskID, Reason: reason, Message: message, FailedAt: timestamppb.Now(),
		}
		data, err := marshalSession(session)
		if err != nil {
			return err
		}
		return execSQL(ctx, tx, `UPDATE session SET data = $2 WHERE id = $1`, row.ID, data)
	})
}

// clearQuiescenceFailure drops an earlier failure from a locked session once a
// boundary records its snapshot.
func clearQuiescenceFailure(ctx context.Context, tx pgx.Tx, row sessionRow) error {
	session, err := toSession(row)
	if err != nil {
		return err
	}
	if session.LastQuiescenceFailure == nil {
		return nil
	}
	session.LastQuiescenceFailure = nil
	data, err := marshalSession(session)
	if err != nil {
		return err
	}
	return execSQL(ctx, tx, `UPDATE session SET data = $2 WHERE id = $1`, row.ID, data)
}

// NextQuiescenceFencingGeneration returns the generation of the fencing token
// a quiescence holder's next Suspend carries. It grows with every call, so a
// later holder's token is newer than any an earlier holder sent.
func (c *Client) NextQuiescenceFencingGeneration(ctx context.Context) (int64, error) {
	return queryOne(ctx, c.db, `SELECT nextval('quiescence_fencing_generation')`, pgx.RowTo[int64])
}
