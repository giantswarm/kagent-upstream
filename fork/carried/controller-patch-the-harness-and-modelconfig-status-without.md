---
id: controller-patch-the-harness-and-modelconfig-status-without
fork: kagent
theme: golden-boot
category: bugfix
status: carried
commits:
  - 'fix(controller): patch the ModelConfig status without a resourceVersion'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3258]
  exit: 'file on its own for all three status writers, after #3340'
depends_on: []
verified: 2026-12-10
---
# fix(controller): patch the Harness and ModelConfig status without a resourceVersion

## Change

`fix(controller): patch the Harness and ModelConfig status without a resourceVersion`

## Reason

the controller wrote `Harness.status` and `ModelConfig.status` with `UpdateStatus` on a copy of its informer cache, so any write to the object the cache had not observed yet (a Helm upgrade applying the chart's Harness, the controller's own previous status write) failed the next status write with `the object has been modified` and sent it back to the queue; a production installation logged it once on the Harness right after the 1.4.0 rollout. Both status writes are a JSON merge patch of the status subresource that carries no resourceVersion and only the fields the controller derives: `observedGeneration` and `conditions` on the Harness (never `status.capabilities`), `observedGeneration`, `secretHash` and `conditions` on the ModelConfig

## History

to file: the ModelConfig half on its own (upstream `main` has the same `UpdateStatus`), the Harness half with branch `upstream/harness-ready-condition`

2026-10-24: kept out of kagent-dev/kagent#3340 on purpose. Upstream writes every status through the typed clientset's `UpdateStatus`, and a Conflict on a stale cache requeues through the status queue's exponential failure limiter (1 s to 30 s), so the status lands; this commit removes conflict churn and backoff noise, not a lost write. It files as one issue for the Agent, ModelConfig and Harness writers together, once #3340 has settled the Harness writer.

2026-12-10, re-seated at the re-pin onto release/v1.0.x under a narrower subject: v1.0.1 still writes `ModelConfig.status` with `UpdateStatus`, and writes no `Harness.status` at all, so the commit patches the ModelConfig status only; the Harness half returns with `controller-write-the-harness-ready-condition`, which must use the same `statusMergePatch`.
