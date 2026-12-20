---
id: build-share-one-alpine-version-across-the
fork: kagent
theme: version-pins
category: pin
status: carried
commits:
  - 'build: share one Alpine version across the Go images (#3618)'
upstream:
  outcome: merged
  refs: [kagent-dev/kagent#3618, kagent-dev/kagent#3589]
  exit: 'cherry-pick of 10dd11f5a (kagent-dev/kagent#3618, in v1.1.0-alpha1, not on release/v1.0.x); drops at the re-pin onto kagent v1.1'
depends_on: []
verified: 2026-12-20
---
# One Alpine version across the Go images

## Change

`go/Dockerfile`, the Claude and Codex harness images and the sandbox guest take their runtime stage from
`alpine:${ALPINE_VERSION}`, 3.24 by default, set once in the `Makefile`. The Claude, Codex and sandbox guest images move
from `alpine:3.22` to 3.24; `go/Dockerfile` was already on 3.24.

## Reason

Alpine 3.22 ships git 2.49, Alpine 3.24 git 2.54. Git 2.54 runs hooks defined in git configuration
(`hook.<name>.event` and `hook.<name>.command`), which the platform sets on every Harness through `GIT_CONFIG_*` to
record the agent and the Session in the commits a Session makes (giantswarm/giantswarm#39421). Git 2.49 ignores those
keys without an error, so the Claude and Codex Sessions would record nothing.

## History

2026-12-20: picked from kagent-dev/kagent#3618 (`10dd11f5a`, `cherry-pick -x`). The Codex and sandbox guest conflicts
are resolved by keeping the line's stages (the pinned Codex CLI, the apk retry loop, no `ant` CLI stage in the guest)
and taking only `alpine:${ALPINE_VERSION}`, so the pick does not drop by patch id.
