-- +goose Up

-- The generation of a quiescence holder's fencing token: every Suspend a
-- holder sends takes the next value, so Substrate refuses a late Suspend of
-- a holder another one replaced (the Substrate line's FencingToken). A 1.x
-- database already has it.
CREATE SEQUENCE IF NOT EXISTS quiescence_fencing_generation;

-- +goose Down

DROP SEQUENCE IF EXISTS quiescence_fencing_generation;
