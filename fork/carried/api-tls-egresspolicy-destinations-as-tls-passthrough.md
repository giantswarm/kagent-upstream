---
id: api-tls-egresspolicy-destinations-as-tls-passthrough
fork: kagent
theme: egress-policies
category: feature
status: carried
commits:
  - 'feat(api): tls:// EgressPolicy destinations as TLS passthrough'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3177, giantswarm/kagent-upstream#709]
  exit: upstream takes the tls:// kind and a re-pin brings it; the line then drops this port; re-check each re-pin
depends_on: []
verified: 2026-12-14
---
# feat(api): tls:// EgressPolicy destinations as TLS passthrough

## Change

An `EgressPolicy` destination also accepts `tls://<host>:<port>`, compiled into one Substrate `TlsPassthroughRule` per entry (SNI server name and port, no effects). The CRD pattern and CEL rules, `egress.ParseOrigin` and `egress.CanonicalAccess` share the one origin grammar; `egress.CanonicalCredentials`, `egress.CanonicalGatewayTargets` and the `EgressPolicy` compiler refuse a `tls://` origin for a credential or a tokenPassthrough target; `egress.Origin` yields an opaque origin for a URL of any other scheme, so a model, MCP server or artifact URL never infers a passthrough grant. `docs/architecture/egress-policies.md` documents the kind.

## Reason

an agent that needs a TLS service that is not HTTP, such as a database or a message broker, cannot reach it: kagent v1.0.1's `EgressPolicy` origin is HTTP(S) only, although Substrate has a TLS passthrough rule matched on the SNI server name and a port set. A passthrough destination carries no authentication, since the gateway does not decrypt it, and HTTP, HTTPS and TLS passthrough cannot share a hostname pattern and port, because Substrate selects the three rule kinds by the same pattern and port. Persisted state keeps its format: a revision's destinations are origin strings, and a `tls://` entry is one more of them; a controller without this change refuses to prepare a revision that holds one. Upstream has no non-HTTP kind for `EgressPolicy`, so the change is carried until it is filed and merged.

## History

to file — prepared in the fork: branch `upstream/egress-policy-tls-passthrough-v2` (one DCO-signed commit on upstream `main` at `7a0a4fd0`, which contains kagent-dev/kagent#3177; no fork references; its message the pull request text). kagent-dev/kagent searched 2026-10-19: nothing proposes a TLS passthrough or non-HTTP kind for `EgressPolicy`.

kagent-dev/kagent#3177 merged 2026-10-17 (`a0ad6cb9`) is the `EgressPolicy` this kind extends, not its exit, so it stays in `refs` as related work and the outcome stays to-file.

2026-12-14: re-seated at the re-pin onto `release/v1.0.x@ef9b671e` from the prepared upstream branch (`upstream/egress-policy-tls-passthrough-v2`, keyed by origin), which v1.0.1's `EgressPolicy` matches: kagent v1.0.1 still admits HTTP(S) origins only, and its pinned Substrate line already has `EgressRule.tls_passthrough` (`TlsPassthroughRule`, upstream's field 3), so no Substrate change is needed. New on v1.0.1: a `tls://` origin is refused as a tokenPassthrough target too. `TestTLSPassthroughOrigins`, `TestActorPolicyCompilesTLSPassthrough`, `TestEgressPolicyTLSPassthrough`, the `TLS auth` case of `TestEgressPolicyResolutionFailsClosed`, the `TLS` cases of the EgressPolicy CEL tests.
