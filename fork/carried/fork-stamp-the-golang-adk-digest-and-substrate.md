---
id: fork-stamp-the-golang-adk-digest-and-substrate
fork: kagent
theme: chart-knobs
category: gs-specific
status: carried
commits:
  - 'ci(fork): stamp the golang-adk digest and SUBSTRATE_VERSION into the chart at publish'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#3151]
  exit: 'The upstream release catalog in kagent-dev/kagent#3151 owns the runtime image defaults. Keep the registry adapter and worker stamp while CircleCI publishes the platform charts.'
depends_on: []
verified: 2026-12-11
---
# ci(fork): stamp the golang-adk digest and SUBSTRATE_VERSION into the chart at publish

## Change

`ci(fork): stamp the golang-adk digest and SUBSTRATE_VERSION into the chart at publish`

## Reason

the published chart carries the index digests of its own runtime images and the Substrate worker image of the Makefile's pin, so the platform's meta chart stops re-pinning by hand what the line already knows

## History

fork-only

dropped at the re-pin onto kagent v1.0.1 (`release/v1.0.x@558e3d7`), upstream provides it: kagent-dev/kagent#3151 8131dc77d: config.harnessImages (helm/kagent/values.yaml:156) defaults built-in Harness images from release charts. The next landed re-pin removes this file
- 2026-12-08: back to carried at the re-pin onto `release/v1.0.x@ef9b671e` (the re-pin's row review), partial: config.harnessImages (kagent-dev/kagent#3151) covers the runtime image; the Substrate worker image stamp remains; to re-seat on v1.0.1

CircleCI supplies the three gsoci image indexes to the upstream release catalog and checks the published catalog against those indexes. The default worker is ateworker-gvisor at the chart's Substrate pin.
