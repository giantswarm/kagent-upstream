---
id: codex-carry-the-turns-error-message
fork: kagent
theme: credential-injection
category: bugfix
status: carried
commits:
  - 'fix(codex): classify a refused model credential as connection_required'
upstream:
  outcome: open
  refs: [agentgateway/agentgateway#2162, kagent-dev/kagent#3377, agentgateway/agentgateway#4131]
  exit: "waits for agentgateway/agentgateway#4131, a machine-readable egress refusal reason, after which the classification and klaus-gateway match on that reason and the change drops; re-check each re-pin"
depends_on: [codex-a-persons-chatgpt-login-as]
verified: 2026-12-14
---
# fix(codex): classify a refused model credential as connection_required

## Change

`fix(codex): classify a refused model credential as connection_required`: a failed Codex turn reports `runtime.Failure.Reason` `connection_required` when Codex 0.174.0's `turn.error.codexErrorInfo` is `httpConnectionFailed` with `httpStatusCode` 401 (the model refused the credential) or 403 with "actor egress policy denied" in the message (the egress gateway refused the credential a policy names). Codex's `unauthorized` (a failed login refresh) has no class. The harness A2A runtime puts a failure's reason on the failed status message under `kagent.dev/a2a/failure-reason` (documented in `docs/architecture/a2a-metadata.md`). It applies to any Codex model; the turn's error message itself is upstream's (kagent-dev/kagent#3377).

## Reason

a person whose ChatGPT login is missing, expired or refused saw only the failure text; a channel needs a class to turn it into "connect your ChatGPT subscription". The classification matches the gateway's refusal text, which agentgateway/agentgateway#2162 makes generic, so it holds until agentgateway/agentgateway#4131 gives the refusal a machine-readable reason.

## History


new with this change.

2026-10-22, decided on internal issue 38652, comment 6340015449: split: the message half is class 5 (a small pull request, uncapped), the classification half is class 4; agentgateway/agentgateway#2162 (merged 2026-10-21) makes every egress refusal body generic (`authorization failed`), so classifying the refusal by its text stops working at the agentgateway re-pin past be8864a88, and klaus-gateway's connection-required detection with it; the upstream ask is a machine-readable refusal reason on the response, never re-exposed error details; destination kagent-dev/kagent for the message, agentgateway/agentgateway for the reason; first step the agentgateway issue, and hold the agentgateway re-pin until the reason lands or a stopgap is decided; test the codex driver's error cases; depends on theme T6; owner Quentin.

2026-10-26: the message half filed as kagent-dev/kagent#3377 by fiunchinho from `upstream/codex-turn-error-message` on upstream `main` `e480daa3f` (+44/-1): the driver carries `turn.error.message` trimmed, capped at 400 bytes on a UTF-8 boundary and prefixed "Codex execution failed: ", which stays under the A2A executor's 512-byte failure limit; a turn without a message keeps the bare text; a table test covers both and a cut multi-byte character. The classification half, `runtime.Failure.Reason` and the A2A metadata, is not in it.

2026-10-27: kagent-dev/kagent#3377 merged (`bc2a745c`) after a maintainer re-ran the microvm e2e lane, whose first run failed on a Claude egress test the change does not touch; the message half drops at the first re-pin onto a commit containing `bc2a745c`. The classification half stays until agentgateway/agentgateway#4131 (opened 2026-10-24) lands.

dropped at the re-pin onto kagent v1.0.1 (`release/v1.0.x@558e3d7`), upstream provides it: kagent-dev/kagent#3377 bc2a745ca: go/harness/codex/internal/driver/events.go:138 turnFailure. The next landed re-pin removes this file
- 2026-12-08: back to carried at the re-pin onto `release/v1.0.x@ef9b671e` (the re-pin's row review), partial: upstream carries the message (kagent-dev/kagent#3377); the connection_required classification remains; to re-seat on v1.0.1
- 2026-12-14: re-seated on kagent v1.0.1 as the classification alone, for any Codex model: upstream carries the message (kagent-dev/kagent#3377, on the candidate); the 1.x match on `credential provider <authority> denied:` gives way to Codex's `codexErrorInfo` (401, or 403 with "actor egress policy denied"). The 1.x subject `fix(codex): carry the turn's error message, and classify the credential refusal as connection_required` is dropped
