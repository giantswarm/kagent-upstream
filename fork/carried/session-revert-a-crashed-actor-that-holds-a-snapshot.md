---
id: session-revert-a-crashed-actor-that-holds-a-snapshot
fork: kagent
theme: session-lifecycle
category: bugfix
status: carried
commits:
  - 'fix(session): revert a crashed Actor that holds a snapshot and resume it again'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3255]
  exit: kagent upstream bounds crash recovery that restores the same snapshot twice (to file with the recovery-on-send follow-ups of kagent-dev/kagent#3399); giantswarm/000006's `session.crash_recovery_snapshot_uri` leaves with it, dropped in a new giantswarm migration, in the release before the re-pin if upstream names its column the same
depends_on: []
verified: 2026-12-15
---
# fix(session): revert a crashed Actor that holds a snapshot and resume it again

## Change

`fix(session): revert a crashed Actor that holds a snapshot and resume it again`

## Reason

a gVisor sandbox that died under its runtime right after a restore (Substrate's sandbox exit report marks the Actor `CRASHED` at once) ended the turn with "the conversation goes on from its last snapshot", yet the next send was refused `runtime lost: Actor … crashed and cannot be resumed; start a new conversation`: Substrate refuses to resume a crashed Actor (`FailedPrecondition`) and only `RevertActor` takes it back to `SUSPENDED`, which `AwaitRuntime` called only for a session holding no task. It now reverts every crashed Actor that holds an external snapshot (the last suspend, or the template's golden it started from) and resumes it once more; only a second crash, or a crashed Actor with nothing to return to, is the loss. `FailLostTurn` reverts such an Actor as it ends the turn its crash ended (`RevertCrashed`): Substrate's router otherwise asks again to resume the crashed Actor on the next send's dial for its whole 30 s parking budget before the send's own revert. `TestAwaitRuntime`, `TestRevertCrashed`. Docs: `docs/architecture/a2a-gateway.md`, `docs/architecture/runtime-and-lifecycle.md`

## History

to file with the lost-runtime family: upstream has no `RuntimeLost` or `AwaitRuntime` to patch, the family goes up as one

2026-10-20: [kagent-dev/kagent#3255](https://github.com/kagent-dev/kagent/pull/3255) (adalundhe, opened 2026-10-16) recovers accepted turns whose Actor crashed and adds `SessionService.RevertSession` on the same session workflow paths; this change is read against it before the family's design issue, the outcome stays to-file.

dropped at the re-pin onto kagent v1.0.1 (`release/v1.0.x@558e3d7`), upstream provides it: partial: kagent-dev/kagent#3395 RevertSession + RUNTIME_OPERATION_REVERT (core 000003) in target; automatic on send = kagent-dev/kagent#3399 not in target. The next landed re-pin removes this file
- 2026-12-08: back to carried at the re-pin onto `release/v1.0.x@ef9b671e` (the re-pin's row review), partial: as the resume row (kagent-dev/kagent#3395, kagent-dev/kagent#3399); the re-crash bound remains; to re-seat on v1.0.1
- 2026-12-08: re-seated on kagent-dev/kagent#3399's recovery (picked; agent-platform sets `config.sessions.automaticRecovery: true`) as the re-crash bound alone: admission records the snapshot it reverts to (`session.crash_recovery_snapshot_uri`, the line's migration `giantswarm/000006`), and a recovery that would revert to the same snapshot again records the session lost. `fix(session): revert a crashed Actor right after the turn its crash ended` and `test(session): the remaining session workflow fakes answer RevertCrashed` leave: kagent-dev/kagent#3399 runs Revert once for a send refused for an open turn
- 2026-12-22: the Change names the carried commit alone; `fix(session): revert a crashed Actor right after the turn its crash ended` left with `session-end-a-turn-whose-runtime-is-lost` (dropped, following upstream), and the RevertCrashed fakes went at the re-pin.
