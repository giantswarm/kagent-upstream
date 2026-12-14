---
id: api-a-per-source-credential-for-private-git
fork: kagent
theme: credential-injection
category: feature
status: carried
commits:
  - 'feat(api): a per-source credential for private git skill and plugin sources'
  - 'fix(skills): git sends the Authorization the egress gateway replaces'
upstream:
  outcome: open
  refs: [kagent-dev/kagent#2815, kagent-dev/kagent#3345, kagent-dev/kagent#3099, agent-substrate/substrate#2159]
  exit: Adopt upstream preparation when it supports every pinned source in converted templates with independent session Git grants.
depends_on: []
verified: 2026-12-11
---
# feat(api): a per-source credential for private git skill and plugin sources

## Change

`feat(api): a per-source credential for private git skill and plugin sources` (with `fix(skills): git sends the Authorization the egress gateway replaces`)

## Reason

Converted Agents and AgentTemplates select private repositories by HTTPS URL, commit and a same-namespace Secret key. The key holds the base64 encoding of `username:token`. Golden preparation uses the gateway to resolve that key. The bootstrap configuration carries the URL, commit and a flag telling Git to send a placeholder for this fetch. Public sources send no header. Credentialed sources in a shared tree use one Secret key per origin.

## History

2026-12-11. Upstream #3345 provides preparation-only credentials for one workspace checkout on main. The GA base lacks that API. Upstream #2815 tracks skill delivery and #3099 is closed.

kagent-dev/kagent#3099 (draft, `GitArtifact.authorizationFrom`: the Secret holds the full header value, fetched at the first task inside the Session actor), which replaced the line's closed kagent-dev/kagent#2899; the re-pin that carries it adopts `authorizationFrom` here, in the e2e, the agentlab fixture and the agent chart, the golden-only scope unchanged

2026-10-20, decided on internal issue 38652, comment 6301541135: class 4 upstream issue; destination kagent-dev/kagent#3099 (a third-party draft) with #3258 and #2604, design step the golden-boot fetch (agent-substrate/substrate#2159); first step a review comment on #3099 and a lab proof of a private fetch on its branch, kagent-dev/kagent; branch `upstream/artifact-source-credential-ref` @ `0e5a0496f` as the reference shape; test `TestGitArtifactCredentialDelivery`; depends on theme T2; owner unassigned; draft: internal issue 38652, comment 6301542453.

2026-10-26: agent-substrate/substrate#2159 (golden egress policies on actor templates, the design step) merged on 2026-10-21 as `5ddce4f0d`; the exit still waits on kagent-dev/kagent#3099, which is open.
