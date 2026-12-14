---
id: harness-settle-a-cancel-for-a-task
fork: kagent
theme: session-lifecycle
category: bugfix
status: carried
commits:
  - 'fix(harness): settle a cancel for a task the runtime holds nothing for as canceled'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#2939]
  exit: 'file the one-line fix and its test against kagent-dev/kagent main (go/harness/runtime/a2a/executor.go Cancel, the case with no active or parked task); the row drops at the re-pin that carries it. Re-check: at each re-pin'
depends_on: []
verified: 2026-12-10
---
# fix(harness): settle a cancel for a task the runtime holds nothing for as canceled

## Change

`fix(harness): settle a cancel for a task the runtime holds nothing for as canceled`

## Reason

a Stop pressed right after a turn starts reaches the runtime before its first event; the runtime then ends the dispatch stream with gRPC `INTERNAL` instead of a `CANCELED` update and no longer answers for the task, so the gateway took it for a dispatch the runtime never took and recorded `TASK_STATE_FAILED`, and the cancel answered `FAILED` (2 of 3 Stop runs in the agentlab, giantswarm/kagent-upstream#128). The gateway now marks the run before it forwards the cancel, and a stream that ends with an error while its task is being cancelled settles the task `TASK_STATE_CANCELED` through the terminal path (quiesce, snapshot, one event to every observer); a lost runtime still fails the task first

## History

superseded structurally by kagent-dev/kagent#2939 at the re-pin (`cancelTask` recovers a cancel through `GetCancelResult`); still carried as `ce687161` after the 2026-10-12 re-pin onto `92dd6caa`, to verify against this race on the new path before re-porting or dropping

dropped at the re-pin onto kagent v1.0.1 (`release/v1.0.x@558e3d7`), upstream provides it: kagent-dev/kagent#2939 8be872b23 (in target). The next landed re-pin removes this file
- 2026-12-08: back to carried at the re-pin onto `release/v1.0.x@ef9b671e` (the re-pin's row review), kept: the bug is still at go/harness/runtime/a2a/executor.go:686-688; to re-seat on v1.0.1

2026-12-10, verified at the re-pin onto release/v1.0.x and re-seated: v1.0.1's harness `Executor.Cancel` still unlocks and returns without an event when it holds nothing for the task (`TestCancelWithoutActiveTaskYieldsCanceled` fails without the fix), so the race is live on the new path and the row is not dropped.
