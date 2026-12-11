---
id: fork-follow-every-controller-pods-log-through
fork: kagent
theme: ci-publish-infra
category: infra
status: carried
commits:
  - 'ci(fork): follow every controller pod''s log through the e2e run'
upstream:
  outcome: fork-only
  refs: []
  exit: keep
depends_on: []
verified: 2026-10-19
---
# ci(fork): follow every controller pod's log through the e2e run

## Change

`ci(fork): follow every controller pod's log through the e2e run`

## Reason

The e2e run replaces controller pods during tests. A Deployment log read after the run contains only the final pod, so the artifacts follow each controller pod from test start and keep a separate file per pod.

## History

fork-only
