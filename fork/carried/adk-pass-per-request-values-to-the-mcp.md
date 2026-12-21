---
id: adk-pass-per-request-values-to-the-mcp
fork: kagent
theme: mcp-forwarder
category: feature
status: carried
commits:
  - 'feat(adk): forward request-scoped metadata to MCP tool calls'
  - 'fix(adk): refuse request metadata under prefixes MCP reserves'
upstream:
  outcome: open
  refs: [kagent-dev/kagent#3791]
  exit: 'drops at the re-pin onto a release carrying kagent-dev/kagent#3791; the reserved-prefix commit drops only once that release refuses keys under a prefix whose second label is modelcontextprotocol or mcp before dispatch'
depends_on: []
verified: 2026-12-21
---
# Request-scoped MCP metadata

## Change

The Go ADK forwards ordinary A2A request-level metadata directly into MCP `tools/call` `_meta`, without custom A2A or MCP extensions, activation or capability declarations. Keys that do not follow MCP's `_meta` key syntax, keys the transport owns, and keys under a prefix whose second label is `modelcontextprotocol` or `mcp` (in any case), which MCP reserves, are refused before execution.

## Reason

Applications can supply request-scoped values outside model prompts and tool arguments. Every called server can receive the complete application metadata; absent follow-up values inherit nothing. See `docs/architecture/mcp-request-metadata.md`.

The change is kagent-dev/kagent#3791's head (`71b2eef4f`) as one commit. Only the conflict in `newMCPAppClient` differs: kagent v1.0.1 has no image-capturing sending middleware, so only the metadata middleware is added. Forwarding values neither implements application semantics nor supplies authorization.

## History

2026-11-26: carried, cherry-picked from kagent-dev/kagent#3791 (`87db9fef6`).

2026-11-26: aligned the negotiated metadata contract, naming, public discovery, and protocol tests with the upstream review.

2026-11-26: carried kagent-dev/kagent#3791's contract text: values are not credentials, only `tools/call` carries them, and the key grammar is the contract's own rule.

2026-11-26: distinguished HTTP bearer headers from stdio environment credentials in the authorization contract.

2026-11-26: aligned with the opaque payload contract prepared for kagent-dev/kagent#3791; extension support replaces accepted-key settings and nested-key validation.

2026-11-26: replaced the dedicated MCP carrier and capability with generic request-scoped `_meta` forwarding through a new A2A bridge URI.

2026-11-26: removed the custom A2A bridge, activation and capability advertisement; ordinary request metadata is forwarded directly.

2026-11-27: keys under a prefix whose second label is `modelcontextprotocol` or `mcp`, in any case, are refused, as muster and klaus-gateway refuse them.

2026-12-14: re-seated at the re-pin onto `release/v1.0.x@ef9b671e` as kagent-dev/kagent#3791's head (`71b2eef4f`) in one commit; the reserved second-label prefix guard is dropped with it.

2026-12-21: `fix(adk): refuse request metadata under prefixes MCP reserves` re-seated on top of kagent-dev/kagent#3791's head (giantswarm `1ab3fe00d`, `cherry-pick -x`). kagent v1.0.2 forwards no request metadata, #3791's head (`ValidateMCPRequestMetadata`) refuses only the fixed transport-owned keys, and the MCP Go SDK v1.8.0 client refuses none, so the 2026-12-14 drop had no upstream mechanism.
