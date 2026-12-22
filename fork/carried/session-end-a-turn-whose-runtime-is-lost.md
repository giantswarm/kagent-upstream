---
id: session-end-a-turn-whose-runtime-is-lost
fork: kagent
theme: session-lifecycle
category: bugfix
status: dropped
commits:
  - 'fix(session): settle accepted sends after a confirmed runtime crash'
upstream:
  outcome: superseded
  refs: [kagent-dev/kagent#3399]
  exit: "Dropped on 2026-12-22, following upstream: kagent-dev/kagent#3399 recovers a crashed runtime on the next send (automaticRecovery, which agent-platform sets) or RevertSession, and the interrupted sender gets an error; upstream's TestSessionSendRecoversCrashedRuntime expects the Actor CRASHED until then. The fixup that reverts it folds the commit away at the next re-pin"
depends_on: []
verified: 2026-12-22
---
# Recover the response to an accepted send

## Change

When a unary or streaming connection breaks, the gateway looks up the task by the accepted message ID. For an active task with automatic recovery enabled, the Session service attempts the bounded, update-authorized RevertSession operation and reads the durable task result.

## Reason

A runtime can crash after accepting the input and before publishing the response. The original sender needs the failed task. A later send with a new message ID can trigger recovery independently.

## History

The consumed fix followed a broken stream into a fork-specific lost-turn workflow. GA supplies crash confirmation, generation checks, task settlement and idle-claim cleanup through kagent-dev/kagent#3399.

2026-12-22: dropped, following upstream. The interrupted send reverted the crashed Actor itself, about 60 ms after the crash, so the CRASHED state upstream's `TestSessionSendRecoversCrashedRuntime` waits for was gone before it could be read. No platform client needs the failed task on the interrupted send: the Developer Portal retries `KAGENT_SEND_NOT_ACCEPTED` as upstream's chat does, and with automaticRecovery the next send recovers the runtime. It was never filed upstream. A `fixup!` commit reverts the change; the next re-pin folds both into an empty commit and drops it.
