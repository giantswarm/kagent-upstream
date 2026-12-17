---
id: session-retry-a-failed-quiesce-once-the-actor
fork: kagent
theme: durable-pause
category: bugfix
status: carried
commits:
  - 'fix(session): retry a failed quiesce once the Actor runs again'
upstream:
  outcome: to-file
  refs: []
  exit: with the T4 design issue
depends_on: [session-fence-a-frozen-quiescence-holders-late-pause]
verified: 2026-12-16
---
# fix(session): retry a failed quiesce once the Actor runs again

## Change

`fix(session): retry a failed quiesce once the Actor runs again`

## Reason

the settle of a failed quiesce (the row above it) released the claim without a snapshot as soon as the Actor was `RUNNING` again, so a first `SuspendActor` that outlived its deadline and was abandoned by Substrate (the first suspend after an atelet restart, giantswarm/substrate#162) left the turn without a snapshot for good, and nothing on the session said why (giantswarm/kagent-upstream#213). A `RUNNING` Actor now gets the pause or suspend once more, fenced with a newer token, at the settle backoff; the claim is released without a snapshot only when the retry fails too or the Actor is crashed or gone, and the release records why on the session as the output-only `Session.last_quiescence_failure` (task, reason `SuspendFailed`/`PauseFailed`/`RuntimeUnavailable`, message, time), shown by `GetSession`, `ListSessions` and the CLI's session details and cleared by the next snapshot; a successor that took over a frozen holder's claim pauses or suspends a running Actor itself. On kagent v1.0.1 the takeover makes the retry, and this commit keeps only the signal: a failed Suspend is logged with the session, the task and the error and counted by `kagent.session.suspend_failed` (reason `SuspendFailed`); no Session field carries it (`Session` reserves the name `last_quiescence_failure`). Docs: `docs/architecture/runtime-and-lifecycle.md`

## History

prepared, not opened: branch `upstream/session-retry-failed-quiesce` (the settle row's upstream branch + the commit without the fencing token)
- 2026-12-08: partial at the re-pin onto kagent v1.0.1: the retry is the takeover's re-quiesce under a newer fencing token once the claim's lease runs out (`fix(session): take over a quiescence claim whose holder stopped`); the output-only `Session.last_quiescence_failure` remains to re-seat on `kagent.api.v1`
- 2026-12-08: re-seated on kagent v1.0.1. The retry is the takeover of a claim whose lease ran out (`fix(session): take over a quiescence claim whose holder stopped`), fenced by `fix(session): fence a frozen quiescence holder's late Pause or Suspend`; this commit keeps the status half: a failed Suspend records `Session.last_quiescence_failure` (field 16, the 1.x number, so converted sessions decode it) while the holder still owns the claim, and a boundary with a snapshot clears it. v1.0.1 never releases a boundary without a snapshot, so the 1.x `PauseFailed` and `RuntimeUnavailable` reasons have no writer
- 2026-12-16: `Session.last_quiescence_failure` dropped (re-pin row review decision of 2026-12-10: only kagent wrote it, no consumer reads it). Mechanism: the error log `runtime boundary outcome unknown` (session, task, reason, error) and the counter `kagent.session.suspend_failed` at the same point; `Session` reserves field 16 and the name, and the 1.x conversion (giantswarm/000003) drops field 16 from converted sessions
- 2026-12-17: `Session` releases field number 16 for upstream's `available_revision` and keeps the `last_quiescence_failure` name reserved.
