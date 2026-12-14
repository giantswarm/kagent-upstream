---
id: egress-support-external-credential-providers-for
fork: kagent
theme: egress-policies
category: pin
status: carried
commits:
  - 'feat(egress): support external credential providers for egress and workspaces'
upstream:
  outcome: merged
  refs: [kagent-dev/kagent#3967]
  exit: 'drops by patch id at the re-pin onto kagent v1.1'
depends_on: []
verified: 2026-12-14
---
# feat(egress): support external credential providers for egress and workspaces

## Change

`cherry-pick -x` of kagent-dev/kagent#3967 (`f5926c885` on upstream `main`, in v1.1.0-beta1) onto kagent v1.0.1: `EgressAuthentication.credentialProvider {name, path}` on EgressPolicy destinations, compiled to `ate-secret://<name>/<policy namespace>/<path>`, with `k8s.io`, `kagent.dev` and names under `kagent.dev` reserved and the namespace segment fixed by the resource. The Git workspace source (kagent-dev/kagent#3345) is not on v1.0.1, so its API, translator, CRD and docs hunks are dropped; the UI hunks are dropped (the platform does not run the kagent UI); the tests take v1.0.1's `LocalObjectReference` policy references and leave out the `InvalidKind` cases, which are not on v1.0.1.

## Reason

A person's ChatGPT login lives in muster's `chatgptDeviceCode` provider (giantswarm/muster#1639), registered with the egress gateway as a credential provider; v1.0.1 can name only a Secret or an Actor JWT on an EgressPolicy, so without this backport the platform has no way to point a destination at muster.

## History

2026-12-14: picked for the re-pin onto kagent v1.0.1, as the credential source of the re-seated ChatGPT login (`codex-a-persons-chatgpt-login-as`). The backport leaves out the workspace and UI hunks, so its patch id differs from upstream's: the re-pin onto v1.1 drops it by its upstream subject and this file's review, not by patch id alone.
