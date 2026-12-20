---
id: api-scope-an-egresspolicy-credential-to
fork: kagent
theme: egress-policies
category: feature
status: carried
commits:
  - 'feat(egress): compile path-scoped credential replacements'
  - 'feat(api): scope an EgressPolicy credential to a request path prefix'
upstream:
  outcome: to-file
  refs: [agent-substrate/substrate#2541, agent-substrate/substrate#4493]
  exit: 'upstream settles path-scoped credentials in agent-substrate/substrate#2541 and kagent exposes it'
depends_on: [egress-support-external-credential-providers-for, giantswarm/substrate:egress-scopes-credential-header-to-request-path-prefix]
verified: 2026-12-14
---
# feat(api): scope an EgressPolicy credential to a request path prefix

## Change

`feat(egress): compile path-scoped credential replacements`: `egress.Credential` carries a path prefix, and the actor egress policy puts a scoped credential in the Substrate rule's `path_header_replacements` (field 10001 on the Giant Swarm Substrate line, wire format of agent-substrate/substrate#4493), separate from the rule-wide `replace_headers`. `feat(api): scope an EgressPolicy credential to a request path prefix`: `EgressDestination.overrides`, at most 16 entries, each a `match` (today `match.path.prefix`, each prefix once) and an `authentication` (header, prefix and one of `secretKeyRef`, `actorJwt` or `credentialProvider`) that replaces the destination's for the matching requests; `authentication`, upstream's field unchanged, stays the origin-wide credential. The shape mirrors the `effect_overrides` (match plus effects) proposed on agent-substrate/substrate#2541. One override compiles into one `path_header_replacements` group, the wire format of agent-substrate/substrate#4493, so one host can take Basic for git and Bearer under `/api/` (GitLab with its API under the git host) in one policy. Admission holds the Substrate line's `path_prefix` rules: a leading `/`, URI unreserved characters and slashes, no dot or empty segments, at most 1024 characters. Documented in `docs/architecture/egress-policies.md`.

## Reason

A person's ChatGPT token is account-wide; the Codex backend needs it only under `/backend-api/codex/` on `https://chatgpt.com`. Scoping the header to that prefix keeps the token off the rest of chatgpt.com. Upstream Substrate has no path-scoped credential yet (agent-substrate/substrate#2541 is open, #4493 the proposed wire format), and kagent can expose the field only once it has; until then the line carries both the compile and the API.

## History

2026-12-11: `feat(egress): compile path-scoped credential replacements` added under `codex-a-persons-chatgpt-login-as` for the re-pin onto kagent v1.0.1.
2026-12-14: the compile commit moves here with the API field that feeds it; the ChatGPT login row now consumes it through an EgressPolicy.
2026-12-20: the API field moves from `EgressAuthentication.pathPrefix` (one path per destination) to `EgressDestination.overrides` (a list of `match` plus `authentication`, the `effect_overrides` shape proposed on agent-substrate/substrate#2541, compiled to `path_header_replacements` one to one), so a GitLab or GitHub Enterprise host's git and API credentials fit one policy; upstream's `authentication` is unchanged again.
