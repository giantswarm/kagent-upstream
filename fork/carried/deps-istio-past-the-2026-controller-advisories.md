---
id: deps-istio-past-the-2026-controller-advisories
fork: kagent
theme: version-pins
category: pin
status: carried
commits:
  - 'fix(deps): bump istio to clear controller CVEs'
  - 'test(controller): check registered types against a real API server'
upstream:
  outcome: open
  refs: [kagent-dev/kagent#4001]
  exit: 'Drop at the first pin that contains kagent-dev/kagent#4001 (or any istio.io/istio at or past f36614deb086); the picks drop by patch id.'
depends_on: []
verified: 2026-12-14
---
# Istio past the 2026 controller advisories

## Change

`istio.io/istio` moves from `v0.0.0-20260820015531-47320ba1a73b` to `v0.0.0-20261203004201-f36614deb086`, the
commit agentgateway `main` already uses, with the `kubeclient.Register` and `krt` collection API changes it brings.

## Reason

The controller image scan and govulncheck report 17 Istio advisories against the August pin (GO-2026-7078 to
GO-2026-7095, CVE-2026-144419 and others), all fixed at or before `f36614deb086`. The controller links only Istio's
`krt` and Kubernetes client packages, but both gates report the module version.

## History

2026-12-14: picked from kagent-dev/kagent#4001 (`9af77b756`, `35760ad78`, `cherry-pick -x`). Ported to the v1.0.x
API: `corev1.LocalObjectReference` for `EgressPolicyRefs` and `v1alpha3.ObjectReference` for `ModelConfig` in the
tests; `workspace_preparation_test.go` stays deleted as on the line.
