---
id: e2e-prove-the-paused-runtime-ttl-the-lost
fork: kagent
theme: test-flakes
category: test
status: carried
commits:
  - 'test(e2e): verify Claude task usage and opt-in MCP caller credentials'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#3018]
  exit: with upstream coverage of the native harness usage extension and MCP tokenPassthrough
depends_on: [harness-the-codex-turns-usage-on-its-final, harness-forward-the-callers-credential-on-mcp-calls]
verified: 2026-12-11
---
# test(e2e): verify Claude task usage and opt-in MCP caller credentials

## Change

The built-in tool journey reads input and output token counts from the completed task's A2A usage extension. The whole-server MCP journey checks the credential on each tool call with and without `RemoteMCPServer.spec.tokenPassthrough`.

## Reason

Both cases cross the native Claude process, the runtime and the controller. GA suspends an idle Actor directly. `TestSessionAskUserSurvivesSuspension` covers the waiting turn and `TestSessionSendRecoversCrashedRuntime` covers recovery after worker loss.

## History

fork-only until the behaviours are upstream; the credential case belongs with kagent-dev/kagent#3018
