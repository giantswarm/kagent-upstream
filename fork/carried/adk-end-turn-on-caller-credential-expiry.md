---
id: adk-end-turn-on-caller-credential-expiry
fork: kagent
theme: mcp-forwarder
category: bugfix
status: carried
commits:
  - 'fix(adk): end a turn when its caller credential expires'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3018, kagent-dev/kagent#3257]
  exit: 'propose the Go ADK deadline and transport guard alongside caller-token passthrough'
depends_on: []
verified: 2026-12-04
---
# End an ADK turn when its caller credential expires

The Go ADK forwards one caller credential for a turn and cannot refresh it.
The executor uses the JWT expiry as a context deadline, ends the task as failed
with an actionable message, and preserves conversation history for the next turn.
The MCP transport checks the final outgoing Authorization after header overrides
and refuses expired caller bearers before dispatch. Static credentials impose
no caller deadline; explicit passthrough and subagents are included.

The upstream mechanisms are the ADK A2A executor, context cancellation, and
caller-token passthrough from kagent-dev/kagent#3257. A failed task releases the
active task slot; auth-required without a typed input request blocks ordinary
messages in the current UI. Native harness forwarding from
kagent-dev/kagent#3018 is absent from the #1022 candidate this change builds on.
Its restoration must retain the native turn's credential-expiry bound.

## History

Stacked on the v1.0.1 re-pin candidate. The deadline and final-header guard use
upstream ADK cancellation and passthrough APIs without altering their protocol.
