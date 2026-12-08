-- +goose Up

-- The lease of a quiescence claim, the way core leases a runtime operation
-- (runtime_instance.executor_expires_at): a claim whose lease ran out, or
-- that has none, is claimed again by the next worker, which quiesces the
-- Actor once more under a newer fencing token. A claim converted from a 1.x
-- database has no lease and is claimed again at once.
ALTER TABLE session_task_event ADD COLUMN IF NOT EXISTS quiescence_expires_at TIMESTAMPTZ;
ALTER TABLE session_task_event ADD CONSTRAINT session_task_event_quiescence_lease_held
    CHECK (quiescence_expires_at IS NULL OR quiescence_executor_id IS NOT NULL);

-- +goose Down

ALTER TABLE session_task_event DROP CONSTRAINT IF EXISTS session_task_event_quiescence_lease_held;
ALTER TABLE session_task_event DROP COLUMN IF EXISTS quiescence_expires_at;
