-- +goose Up

-- The snapshot the session's last crash recovery reverted its Actor to. A
-- recovery that would revert to the same snapshot again finds a runtime that
-- crashed at it before saving anything new: the session is recorded lost
-- instead of reverting in a loop. A settled turn's quiescence saves a newer
-- snapshot, so a later crash reverts once more.
ALTER TABLE session ADD COLUMN IF NOT EXISTS crash_recovery_snapshot_uri TEXT;

-- +goose Down

ALTER TABLE session DROP COLUMN IF EXISTS crash_recovery_snapshot_uri;
