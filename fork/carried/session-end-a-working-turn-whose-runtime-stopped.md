---
id: session-end-a-working-turn-whose-runtime-stopped
fork: kagent
theme: session-lifecycle
category: bugfix
status: carried
commits:
  - 'fix(session): end a working turn whose runtime stopped saving events'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#2939]
  exit: 'file a stalled-turn bound against kagent-dev/kagent main with the lost-runtime family''s issue (v1.0.1 has no sweep for a turn whose runtime stopped saving events); the row drops at the re-pin that carries an upstream bound. Re-check: at each re-pin'
depends_on: []
verified: 2026-12-10
---
# fix(session): end a working turn whose runtime stopped saving events

## Change

`fix(session): end a working turn whose runtime stopped saving events`

## Reason

a turn's events reach its task only through the gateway run that dispatched or observes it, so a runtime lost after the turn's first event (a spot reclaim, a worker roll) or a controller restarted mid-turn left the task `TASK_STATE_WORKING` for good: the instance kept it as its active task, refused every later message as a conflict, and every client showed a turn that never ends. `SUBMITTED` had the dispatch grace period; `WORKING` had no bound. The controller's leader now sweeps working tasks that recorded no event for longer than `KAGENT_STALLED_TURN_TIMEOUT` (1h; `controller.stalledTurnTimeout`; 0 disables) and that no run of the gateway follows, and fails each with the interruption message, under the instance's quiesce lock taken without waiting. Docs: `docs/architecture/runtime-and-lifecycle.md`

## History

superseded structurally by kagent-dev/kagent#2939 at the re-pin, rebuilt as `KAGENT_STALLED_TURN_TIMEOUT` on the Session model in the candidate; it goes upstream with the lost-runtime family's issue

2026-12-08, row review with Quentin: kept, v1.0.1 has no stalled-turn sweep (the earlier drop note above was wrong).

2026-12-10, re-seated at the re-pin onto release/v1.0.x: `KAGENT_STALLED_TURN_TIMEOUT` became `config.sessions.stalledTurnTimeout` (line field 10005, default 1h, polled on `sessions.expirationInterval`; the chart leaves it unrendered). The sweep no longer records a lost runtime after it ends a turn: v1.0.1's next send recovers a crashed Actor (`RecoverRejectedSend`, with `automaticRecovery`) or answers a lost one (`RuntimeLost`).
- 2026-12-08: back to carried at the re-pin onto `release/v1.0.x@ef9b671e` (the re-pin's row review), kept: upstream has no stalled-turn sweep; to re-seat on v1.0.1
