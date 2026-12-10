---
id: harness-forward-the-callers-credential-on-mcp-calls
fork: kagent
theme: mcp-forwarder
category: feature
status: carried
commits:
  - 'feat(harness): forward the caller''s credential on MCP calls from the Claude harness'
upstream:
  outcome: open
  refs: [kagent-dev/kagent#3018, kagent-dev/kagent#3257]
  exit: 'kagent-dev/kagent#3257 (in v1.0.1) is the contract this row now implements for Claude: RemoteMCPServer tokenPassthrough. Exit: upstream implements tokenPassthrough on the Claude harness (offer this commit against #3018, or a new PR once #3018 is closed); the row drops at the re-pin that carries it. Re-check: at each re-pin'
depends_on: []
verified: 2026-12-10
---
# feat(harness): forward the caller's credential on MCP calls from the Claude harness

## Change

`feat(harness): forward the caller's credential on MCP calls from the Claude harness`

## Reason

a coding agent on the `claude` Harness must call muster as the invoking person: the claude executor never read the A2A `authorization`, so the harness could reach MCP servers with static credentials only; gated on `KAGENT_PROPAGATE_TOKEN` like the ADK, the credential rides a per-turn loopback forwarder and is dropped before a turn parks; the forwarded path stays absolute for an upstream URL without a path, a path with a dot segment, an encoded slash, backslash or `%`, a `;` or a control byte is refused before it is matched (D23), and only the transport and trace headers of Claude's request reach the server

## History

kagent-dev/kagent#3018 (`a9617a48d`), carried as the pull request has it; the two forwarder fixes are to file on top of it

kagent-dev/kagent#3257 merged 2026-10-18 (`7a0a4fd0`) adds `tokenPassthrough` for the Go runtime and rejects it on the Claude and Codex harnesses, so it does not cover this change: it stays in `refs` as related work and the outcome stays open.

2026-12-10, re-seated at the re-pin onto release/v1.0.x: v1.0.1 has RemoteMCPServer `tokenPassthrough` (kagent-dev/kagent#3257) on the Go runtime and refuses it for Claude at compilation. The row now implements that field for Claude instead of the 1.x `KAGENT_PROPAGATE_TOKEN` switch: only passthrough servers are fronted, SSE passthrough is refused at compilation, and a forwarded call without a caller bearer token is refused (401) as the Go runtime refuses one. The two forwarder fixes are folded into the one commit. Consumer change (S5): agent-platform sets `tokenPassthrough: true` on the RemoteMCPServers a Claude agent reaches as the person (muster) instead of `KAGENT_PROPAGATE_TOKEN`. Forwarded bearer to muster stays an exception of giantswarm/giantswarm#39102 until delegation lands (MCP 2026-07-28 basic/authorization token handling forbids passthrough; follow-up there).
