---
id: ui-start-nginx-before-the-controller-service-resolves
fork: kagent
theme: chart-knobs
category: bugfix
status: carried
commits:
  - 'fix(ui): start nginx before the controller Service resolves'
upstream:
  outcome: to-file
  refs: []
  exit: 'Upstream the chart upstream group and entrypoint resolver support.'
depends_on: []
verified: 2026-12-11
---
# fix(ui): start nginx before the controller Service resolves

## Change

`fix(ui): start nginx before the controller Service resolves`

## Reason

The UI must serve its static assets even when the controller Service has no DNS answer yet (giantswarm/kagent-upstream#142). The Go entrypoint supplies the pod's DNS servers to nginx. The `kagent_backend` group resolves the configured controller hostname at runtime. The API, A2A, MCP and JWKS locations already use that group.

## History

to file — prepared in the fork: branch `upstream/ui-nginx-resolver` (mirror `main` + the patch, DCO-signed, no fork references)
