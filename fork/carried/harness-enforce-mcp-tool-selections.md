---
id: harness-enforce-mcp-tool-selections
fork: kagent
theme: mcp-forwarder
category: bugfix
status: carried
commits:
  - 'feat(harness): forward the caller''s credential on MCP calls from the Claude harness'
  - 'fix(harness): enforce MCP tool selections on the Claude harness'
  - 'refactor(harness): the Claude MCP forwarder fronts tool selections only'
upstream:
  outcome: open
  refs: [kagent-dev/kagent#2818, kagent-dev/kagent#3018]
  exit: 'Remove when upstream Claude enforces the binding for both tool listing and invocation, or a tested replacement enforces the same contract. The credential forwarder alone in #3018 does not provide selection.'
depends_on: []
verified: 2026-12-11
---
# fix(harness): enforce MCP tool selections on the Claude harness

## Change

`fix(harness): enforce MCP tool selections on the Claude harness`

## Reason

the agent chart renders each agent's muster RemoteMCPServer with tool discovery disabled (`kagent.dev/discovery=disabled`: muster's tools depend on the caller) and the agent's binding selects muster's meta tools; Claude Code exposes every tool a server lists, so the Claude compiler accepted a selection only when it equalled a current discovered tool set and otherwise compiled the whole server with the warning `cannot verify selected tools … exposing the whole server`, shown on every Claude agent in Backstage. The compiler now carries a streamable HTTP server's selection into the compiled server and the harness fronts every server with a selection through its MCP forwarder, which keeps only the selected tools in `tools/list` results (JSON or event stream) and answers a `tools/call` of another tool with JSON-RPC `-32602` itself, fails closed on a request it cannot decide (not JSON-RPC, a case-variant member, no string tool name) and forwards what it checked re-encoded, so a duplicate member cannot reach the server unchecked; an SSE server still exposes the whole server and is reported. Claude config version 7

## History

to file — the defect is kagent-dev/kagent#2818 (open, no pull request: `gh search prs -R kagent-dev/kagent "claude tool selection"`, 2026-10-13); the enforcement builds on the fork-only credential forwarder (upstream main's Claude harness has none; it rides on kagent-dev/kagent#3018), so the upstream filing waits on that pull request

The GA adapter filters selected streamable HTTP servers independently of tokenPassthrough. Upstream closed #2818 as a Claude limitation.

At the re-pin onto kagent v1.0.1 the forwarder's caller-credential half left: the Claude compiler refuses `tokenPassthrough` again as upstream does, and the forwarder carries the loopback proxy this row needs and the compiled headers of the server it fronts (an `actorJwt` server's placeholder among them), no caller token. Its first commit keeps its subject until compaction folds the three.
