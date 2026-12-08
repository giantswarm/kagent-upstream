---
id: runtime-defaults-and-harness-resource-limits
fork: kagent
theme: harness-variety
category: feature
status: carried
commits:
  - 'feat(runtime): apply controller defaults and per-Harness resource limits'
  - 'fix(runtime): check pinned toolset limits before preparation'
upstream:
  outcome: open
  refs: [kagent-dev/kagent#3179, kagent-dev/kagent#3625]
  exit: 'Drop the sizing backport when the upstream pin contains runtimeDefaults plumbing and the merged per-Harness resource API from #3625.'
depends_on: []
verified: 2026-12-08
---
# Runtime defaults and per-Harness resource limits

## Change

Controller CPU and memory defaults and optional `Harness.spec.resources` resolve independently into compiled revisions, revision identity and ActorTemplate limits. Session tool templates copy these limits. Persisted unsized revisions retain their original identity and template contents. The lifecycle adapter refuses automatic repoints between templates with different resources so existing Sessions keep their compute envelope, including on Resume or the idle sweep. A toolset checks the pinned template's identity and limits before preparing a replacement, so refused moves create no unrecorded golden snapshots.

## Reason

The consumed pin predates upstream's sizing path. Backport the `runtimeDefaults` CPU and memory mechanism and the approved semantics of kagent-dev/kagent#3625 at `d262f03fe16daf7b2c5f899ff398f33703fd1a81`, without the unrelated typed configuration, bootstrap or Substrate API migrations. The fork's environment registry bridges `config.runtimeDefaults` chart values to compiler inputs. The existing Substrate contract carries quantity strings; the adapter validates the same positive limits and upper bounds as upstream before constructing them.

## History

2026-11-20: kagent-dev/kagent#3625 is open with approval on its current head. Upstream main contains controller defaults, revision hashing and actor resource construction. No canonical upstream mutation is needed for this backport.

dropped at the re-pin onto kagent v1.0.1 (`release/v1.0.x@558e3d7`), upstream provides it: kagent-dev/kagent#3179 3935624da config.runtimeDefaults.cpu/memory (helm/kagent/values.yaml:210). The next landed re-pin removes this file
- 2026-12-08: back to carried at the re-pin onto `release/v1.0.x@ef9b671e` (the re-pin's row review), partial: config.runtimeDefaults.cpu/memory (kagent-dev/kagent#3179); Harness.spec.resources and the pinned-limit check remain; to re-seat on v1.0.1
