---
id: deps-sandbox-guest-apk-upgrade
fork: kagent
theme: version-pins
category: pin
status: carried
commits:
  - 'fix(sandbox): run apk upgrade in sandbox-guest image'
upstream:
  outcome: merged
  refs: [kagent-dev/kagent#3664]
  exit: 'cherry-pick of 98fc5eb01 (kagent-dev/kagent#3664, in v1.1.0-alpha1, not on release/v1.0.x); drops at the re-pin onto kagent v1.1'
depends_on: []
verified: 2026-12-14
---
# Sandbox guest image runs apk upgrade

## Change

The sandbox-guest image runs `apk upgrade --no-cache` before its `apk add`, inside the retry loop the line's other
Alpine images already use.

## Reason

The line publishes no sandbox-guest image, but upstream's `image-scan.yaml` scans it and `ci.yaml` builds it for the
e2e, so `scan-ok` gates every pull request on it. The scan reports busybox 1.37.0-r20 (CVE-2026-140044, fixed in r21)
and openssl 3.5.9-r0 (CVE-2026-107494, fixed in 3.5.10-r0) from the `alpine:3.22` base. Upgrading the base packages at
build time takes the fixed releases, as `go/Dockerfile` and the harness images on the line already do.

## History

2026-12-08: dropped at the re-pin onto `release/v1.0.x` as not needed, since no published image carries it.

2026-12-14: carried again for the scan gate. Picked from kagent-dev/kagent#3664 (`98fc5eb01`, `cherry-pick -x`). The
conflict with `fix(build): retry the Alpine package step on a transient mirror error` is resolved by putting the
upgrade inside the retry loop, so the pick does not drop by patch id; the base image stays `alpine:3.22` (upstream
`main` uses 3.24 through `ALPINE_VERSION`).

2026-12-20: the base image moves to `alpine:3.24` with row `build-share-one-alpine-version-across-the`.
