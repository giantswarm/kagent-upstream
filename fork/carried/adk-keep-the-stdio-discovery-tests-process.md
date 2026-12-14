---
id: adk-keep-the-stdio-discovery-tests-process
fork: kagent
theme: test-flakes
category: test
status: carried
commits:
  - 'test(adk): keep the stdio discovery test''s process alive until its cleanup'
upstream:
  outcome: to-file
  refs: []
  exit: file
depends_on: []
verified: 2026-12-14
---
# test(adk): keep the stdio discovery test's process alive until its cleanup

## Change

`test(adk): keep the stdio discovery test's process alive until its cleanup`

## Reason

`TestStdioDiscoveryStartsOnlyOneProcess` failed now and then with `close stdio: context canceled`: it started its MCP server process under `t.Context()`, which the testing package cancels before cleanups run, and closed the toolset in a cleanup. `exec` then signalled the process while the cleanup closed its stdin: a kill that landed first gave `signal: killed`, which the test ignored, and a process that had already exited 0 made `Wait` return the context's error, which failed it. No fork change causes it: kagent v1.0.1 and upstream `main` carry the same test and fail it too, less often. The process now runs on `context.WithoutCancel(t.Context())`, so the close is the stdio shutdown alone and any error fails the test

## History

2026-12-14: added at the re-pin onto release/v1.0.x; to file upstream with the next test batch.
