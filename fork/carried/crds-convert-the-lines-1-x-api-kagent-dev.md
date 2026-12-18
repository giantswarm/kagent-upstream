---
id: crds-convert-the-lines-1-x-api-kagent-dev
fork: kagent
theme: compat-migrations
category: compat
status: carried
commits:
  - 'feat(crds): convert the line''s 1.x api.kagent.dev objects around the CRD upgrade'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#3177]
  exit: 'leaves with the 2.x line once every installation runs it: no object of the 1.x shape is left'
depends_on: []
verified: 2026-11-26
---
# feat(crds): convert the line's 1.x api.kagent.dev objects around the CRD upgrade

## Change

`feat(crds): convert the line's 1.x api.kagent.dev objects around the CRD upgrade`

## Reason

kagent v1.0.1 keeps `api.kagent.dev/v1alpha3` and changes its shape: `Agent.spec.template` is a union (`inline` or `ref`), `templateRef` is gone, `harnessRef` is required and an inline harness is gone, `spec.egress` gave way to `EgressPolicy` objects in `egressPolicyRefs` (kagent-dev/kagent#3177), and `ModelConfig.spec.apiKeyPassthrough` is `tokenPassthrough`. With one stored version no conversion webhook can move an object, and once the new CRDs are installed the API server prunes the old fields on every read. The kagent-crds chart's `conversion` hooks save every object into Secrets before the CRD upgrade and write each object's new shape from that backup after it, failing on any field the installed CRDs would drop. A generated Harness or EgressPolicy can be reused only when its spec matches and its sole owner is the same Agent, identified by API version, kind, name and UID. Conflicting or absent ownership is refused without adoption. A backup counts only with all its parts: one a stopped backup run left behind is deleted and saved again before the CRD upgrade, and the apply step refuses it.

## History

2026-11-26: written for the re-pin onto kagent v1.0.1.
2026-12-04: an interrupted multi-part backup is saved again, never taken as complete.
2026-12-17: a generated Harness or EgressPolicy carries no copy of the Agent's Helm release annotations. Flux helm-controller takes ownership of an existing object on install and upgrade unless the HelmRelease disables it, which agent-manager never does; proven on the S7 lab, where the agent chart 4.0.0 (giantswarm/agent#162) upgrade adopted an unannotated converted EgressPolicy.
2026-12-18: a ModelConfig's 1.x `openAI.credentialType` is dropped; `chatgptOAuth` also sets `openAI.baseUrl` to `https://chatgpt.com/backend-api/codex` when unset, the keyless codex model of `codex-a-persons-chatgpt-login-as`. The installed CRD prunes the field, so the apply step refused every such ModelConfig.
