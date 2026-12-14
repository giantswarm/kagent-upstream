---
id: e2e-cancel-and-resend-an-mcp-turn
fork: kagent
theme: test-flakes
category: test
status: carried
commits:
  - 'chore(e2e): cancel and resend an MCP turn lost in working once'
upstream:
  outcome: to-file
  refs: []
  exit: 'drops once the gVisor lane no longer loses a delivered model response (the Substrate networking cause behind giantswarm/kagent-upstream#641), proven by MCP turns that pass without a resend; until then a resent turn fails the gVisor lane (not a clean proof) and the resend only gathers diagnostics'
depends_on: [e2e-name-the-sessions-actor-when-a-send]
verified: 2026-12-14
---
# chore(e2e): cancel and resend an MCP turn lost in working once

## Change

`chore(e2e): cancel and resend an MCP turn lost in working once`

## Reason

`TestMCPSessionInteraction/byo-adk` waited two minutes for a task stuck in `working` in the gVisor lane (giantswarm/kagent-upstream#641): the runtime's model request got the mock's 200 at the egress gateway within 35 ms, but the response never reached the runtime inside the sandbox, so the turn waited on the model client's 30-minute timeout with its Actor idle. A task-capable invocation now gives its task one minute to leave `working`, then cancels it, waits for the cancellation and invokes the turn once more; only a task last seen `working` is resent. A lost turn is logged, and every failed MCP task wait reports, with the Session's, its tasks' and its Actor's state. Its unit test shows which outcomes are resent. `TestMCPAgentInvocation` (kagent v1.0.1) keeps a plain wait: its retry reuses the invocation's `message_id`, so a resend would return the cancelled task

## History

to file with `chore(e2e): name the Session's Actor when a send stays refused`, whose Actor report it uses

dropped at the re-pin onto kagent v1.0.1 (`release/v1.0.x@558e3d7`), retired: n/a: masks a lost model response; fix cause. The next landed re-pin removes this file
- 2026-12-08: back to carried at the re-pin onto `release/v1.0.x@ef9b671e` (the re-pin's row review), kept: its cause, Substrate gVisor networking, is unfixed; to re-seat on v1.0.1
- 2026-12-14: re-seated on kagent v1.0.1's MCP e2e helpers (`waitForStep`, `mcpStep`, `actorReport`); kagent v1.0.1's e2e suite has no resend of a lost turn. Compile-only (`go vet`, `TestRetryLostMCPTurn` passes) until the e2e lane runs
- 2026-12-17: a resent turn is not a clean gVisor proof (Quentin). The resend still runs and logs the Session, task and Actor state, then fails the test on the gVisor lane (`KIND_SANDBOX_CLASS` gvisor or unset, as `scripts/kind/setup-kind.sh` reads it, through the registered accessor `E2EKindSandboxClass` in `go/core/pkg/env/testing.go`) naming both tasks; on the microvm lane it still counts. Closed giantswarm/kagent-upstream#641 does not establish a Substrate networking fix
