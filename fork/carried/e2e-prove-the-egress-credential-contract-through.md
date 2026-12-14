---
id: e2e-prove-the-egress-credential-contract-through
fork: kagent
theme: test-flakes
category: test
status: carried
commits:
  - 'test(e2e): prove the egress credential contract through the gateway for every client kind'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#3099]
  exit: 'with #3099'
depends_on: [api-a-per-source-credential-for-private-git]
verified: 2026-12-11
---
# test(e2e): prove the egress credential contract through the gateway for every client kind

## Change

`test(e2e): prove the egress credential contract through the gateway for every client kind`

## Reason

Substrate's egress gateway replaces a credential header only when the request carries it, and private git skills once stopped booting on a production installation without a test noticing: no e2e sent a credentialed request through the real gateway and looked at what the upstream received. On the GA base the suite records the upstream of the client kinds GA does not already prove: `RemoteMCPServer` `headersFrom` `Authorization` on every harness, on every MCP request (GA's `TestCrossNamespaceMCPCredentialDelivery` checks only the `tools/call` request on a custom header), and git skill and plugin sources with a `credentialRef` at golden boot, plus a Session sandbox's own requests to that source, which the gateway must leave unreplaced. It requires the Secret value on every request and the placeholder on none. The CI job mounts the runner's CA bundle plus a per-run CA over the egress gateway's `/etc/ssl/certs/ca-certificates.crt` (Substrate 2.0 has no upstream trust value) and lets atespace `ate-golden` read `kagent` Secrets

## History

fork-only while `credentialRef` is; the model and MCP cases fit upstream next to kagent-dev/kagent#3099

2026-12-11: re-seated on GA `ef9b671e` as `go/core/test/e2e/egress_credential_contract_test.go`. Kept: the MCP `headersFrom` case on every harness (byo-adk included), the git golden-boot and sandbox cases, and the unit tests of the violation checks and the git fixture. Dropped: the model case (GA `TestModelCredentialDelivery` matches the exact header at the origin, so a placeholder or a missing header fails the turn), the ChatGPT login case (its row is an agreed drop, `7059c0cf9`), the Claude `KAGENT_PROPAGATE_TOKEN` case (GA refuses a Secret-backed `Authorization` beside `tokenPassthrough` in `CompileCredentials`, and the opt-in forwarder has its own e2e in `3a3b0b2c8`) and the git credential helper placeholder (workspace Git as the person moved to kagent-extensions). The Ollama Cloud fix the consumed squash merge carried is its own row, `translator-send-an-ollama-cloud-model-of`. `atenetEgress.upstreamTrust.caBundle` went with the Substrate extra-CA row; the CI job mounts the bundle instead. Unit tests and lint pass; the journeys compile and skip without an E2E API. S7: run both journeys on agentlab-3, and check that production golden boots of private git sources have an `ate-golden` credential provider policy.
