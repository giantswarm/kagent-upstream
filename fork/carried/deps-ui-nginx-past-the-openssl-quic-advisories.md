---
id: deps-ui-nginx-past-the-openssl-quic-advisories
fork: kagent
theme: version-pins
category: pin
status: carried
commits:
  - 'fix(ui): bump Chainguard nginx digest for the openssl QUIC CVEs'
upstream:
  outcome: to-file
  refs: []
  exit: 'Drop at the first pin whose ui/Dockerfile pins a Chainguard nginx with openssl-4.0 at 4.0.4-r0 or newer.'
depends_on: []
verified: 2026-12-14
---
# UI nginx past the openssl QUIC advisories

## Change

`NGINX_DIGEST` in `ui/Dockerfile` moves from upstream v1.0.2's `d660885b` (nginx 1.31.9) to the
`cgr.dev/chainguard/nginx:latest` index `462eb4d9` (nginx 1.31.11, openssl-4.0 4.0.4-r4).

## Reason

The ui image scan reports CVE-2026-107494 and CVE-2026-124709 (openssl QUIC denial of service) against
openssl-4.0 4.0.3-r8, fixed in 4.0.4-r0. Upstream `main`'s digest from kagent-dev/kagent#3962 (`d239032a`)
still carries 4.0.3-r8, and release/v1.0.x has neither #3838 nor #3962.

## History

2026-12-14: digest read from the registry index; openssl and nginx versions read from the image's apk database.
