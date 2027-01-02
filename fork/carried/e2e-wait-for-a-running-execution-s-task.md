---
id: e2e-wait-for-a-running-execution-s-task
fork: kagent
theme: test-flakes
category: test
status: carried
commits:
  - 'test(e2e): wait for a running execution''s task ID'
upstream:
  outcome: to-file
  refs: []
  exit: file
depends_on: []
verified: 2027-01-02
---
# test(e2e): wait for a running execution's task ID

## Change

`test(e2e): wait for a running execution's task ID`

## Reason

`TestScheduledRunControllerRestart` failed now and then with an empty task ID. The controller stores a scheduled execution as `RUNNING` when it claims the dispatch, before it sends the message, and stores the task ID with the runtime's first event. `waitExecution` returned on the state alone, so a poll between the two writes gave an execution without a task ID. One variant failing there also fails the others, since the shared controller restart never runs. No fork change causes it: upstream `main` has the same order of writes and the same wait. The wait now also needs the task ID, unless the execution has completed.

## History

2027-01-02: added; to file upstream with the next test batch.
