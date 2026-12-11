---
id: session-end-a-turn-whose-runtime-is-lost
fork: kagent
theme: session-lifecycle
category: bugfix
status: carried
commits:
  - 'fix(session): settle accepted sends after a confirmed runtime crash'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3399]
  exit: remove when upstream recovery on send covers interrupted responses after acceptance
depends_on: []
verified: 2026-12-11
---
# Recover the response to an accepted send

## Change

When a unary or streaming connection breaks, the gateway looks up the task by the accepted message ID. For an active task with automatic recovery enabled, the Session service attempts the bounded, update-authorized RevertSession operation and reads the durable task result.

## Reason

A runtime can crash after accepting the input and before publishing the response. The original sender needs the failed task. A later send with a new message ID can trigger recovery independently.

## History

The consumed fix followed a broken stream into a fork-specific lost-turn workflow. GA supplies crash confirmation, generation checks, task settlement and idle-claim cleanup through kagent-dev/kagent#3399.
