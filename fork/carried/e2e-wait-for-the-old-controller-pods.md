---
id: e2e-wait-for-the-old-controller-pods
fork: kagent
theme: test-flakes
category: test
status: carried
commits:
  - 'test(e2e): wait for the old controller pods and a settled session'
upstream:
  outcome: to-file
  refs: []
  exit: file in the test batch
depends_on: []
verified: 2026-10-19
---
# test(e2e): wait for the old controller pods and a settled session

## Change

`test(e2e): wait for the old controller pods and a settled session`

## Reason

The controller rollout helper waits for all previously running controller pods to be deleted in addition to the Deployment counters, then checks API reachability. MCP invocation retries only the exact `ErrSendNotAccepted` response, matching the A2A retry boundary. The consumed commit's `runtime_resilience_test.go` deletion was not replayed because that file has no counterpart on the 1.0.x line.

## History

to file — prepared in the fork: branch `upstream/e2e-rollout-and-mcp-refusal-waits` (mirror `main` + the patch, DCO-signed, no fork references)
