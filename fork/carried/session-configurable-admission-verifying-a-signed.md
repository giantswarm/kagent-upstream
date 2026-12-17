---
id: session-configurable-admission-verifying-a-signed
fork: kagent
theme: workspace-volumes
category: feature
status: carried
commits:
  - 'feat(session): configurable admission verifying a signed grant'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3153, kagent-dev/kagent#3155, kagent-dev/kagent#3156, giantswarm/kagent-upstream#770]
  exit: 'after agent-substrate/substrate#2567 lands, reshaped onto its shared volumes'
depends_on: [api-workspace-volume-reference-and-admission-token]
verified: 2026-12-08
---
# feat(session): configurable admission verifying a signed grant

## Change

`feat(session): configurable admission verifying a signed grant`

## Reason

a Session on a workspace's shared volume is admitted by a short-lived JWT grant the platform's workspace issuer signs once it has checked that the person can read every repository of the workspace, so the check holds for every surface and for a direct API call alike. The built-in `jwt` admission (`go/core/internal/service/session/jwtadmission`, configured by `KAGENT_SESSION_ADMISSION_JWT_{JWKS_URL,ISSUER,AUDIENCE}` and the chart's `controller.session.admission.jwt`) verifies the signature against the issuer's JWKS (cached, refetched on an unknown `kid`, so a rotation needs no restart), `iss`, `aud`, `exp` and `nbf`, that `sub` is the caller, that the grant's volume (CSI driver and handle) is the request's and every requested mount one it allows (the Session's `sessions/${SESSION_ID}` read-write, `mirrors` read-only). What it admits, the providers (hostname, audience, scheme, Basic user name, broker) and the repositories changed since the last sync, is stored on the Session as `providers` and `changed` and shown on get and list; the token is stored or shown nowhere. Every refusal is `PermissionDenied` with its reason, an unreachable JWKS `Unavailable`; the e2e proves on the installed controller that no grant, a malformed, an expired, another person's and another volume's grant are refused and a valid one passes. The test signer (`go/core/test/grant`) signs the volume and its allowed mounts. Unset, a volume source is refused as before

## History

open upstream as kagent-dev/kagent#3156 (branch `upstream/session-admission-jwt`, stacked on #3155). The upstream form makes the grant's claim names configuration (`KAGENT_SESSION_ADMISSION_JWT_{VOLUME,MOUNTS,CHANGED}_CLAIM`, chart `controller.session.admission.jwt.claims`, defaults `volume`, `mounts`, `changed`) and leaves out `providers`, which belongs to the per-Session caller credentials still to be opened; `changed` is `Session` field 19 as here. At the re-pin onto an upstream with #3156 this commit shrinks to the `providers` delta: `Session` field 18, persisted on the Session row, keeps its number or ships an automatic migration. Since kagent-dev/kagent#3153 removed the controller's application environment variables, the rebased upstream form is configured by the controller config's `sessions.admission.jwt` (`jwksUrl`, `issuer`, `audience`, `claims`; chart `config.sessions.admission.jwt`) instead: branch `upstream/session-admission-jwt-5` (`859b5ed81`, `upstream/session-admission-jwt-4` (`952973fd5`) plus the `agent_namespace` claim of `session-refuse-a-workspace-grant-for-another.md`; on `upstream/session-volume-source-3`, the mirror `main` @ `b42a6c53a`; `upstream/session-admission-jwt-3` plus an https-only `jwksUrl` with the `allowHttp` opt-in, a plain http one without it logged and refusing every volume source while the controller keeps running), for #3156's owner to move the pull request to; the line keeps its environment variables until the re-pin onto that `main` Rebased onto upstream `main` @ `7a0a4fd0` and folded with the jwt admission into one upstream-ready commit as branch `upstream/session-volume-admission-2` (`5d3f43d1`, on upstream `main` @ `2261632c`, Substrate v0.6.0-alpha3; DCO-signed, no fork references, `make -C go test` green there); it supersedes the heads above, and a human decides whether it replaces kagent-dev/kagent#3155 and #3156.

The e2e of the admission's refusals on the installed controller (`chore(e2e): refuse an expired, another person's and another volume's grant`, with `test(e2e): retry a Session create while the grant keys are unavailable`) is prepared as its own upstream-ready commit, branch `upstream/session-admission-e2e` (`3dfdc7086`, stacked on `upstream/session-volume-admission-2`; DCO-signed, no fork references; `go vet` of the e2e package clean there): upstream's lane configures `config.sessions.admission.jwt` with a JWKS behind a fixed Service, and `TestCreateSessionVolumeSourceNeedsAGrant` serves it from the test signer and proves no grant, a grant that is no JWT, an expired, another person's and another volume's grant refused and a valid one passing the admission. It goes upstream with the admission it proves.

kagent-dev/kagent#3153 merged 2026-10-13 (`16e63ca5`) is the configuration schema the rebased upstream form follows, not this change's exit, so it stays in `refs` as related work.

kagent-dev/kagent#3155 and #3156 were closed upstream unmerged on 2026-10-20: upstream's maintainers prefer Substrate's shared volumes to a per-Session volume reference, and the work returns once agent-substrate/substrate#2567 lands. The upstream-ready commit stays prepared as branch `upstream/session-volume-admission-2` (`5d3f43d1`) with its e2e on `upstream/session-admission-e2e` (`3dfdc7086`); it is reshaped onto Substrate's shared-volume API before a human files it again.
- 2026-12-08: re-seated on kagent v1.0.1 as one commit: configured by `config.sessions.admission.jwt` (SessionsConfig field 10001) instead of `KAGENT_SESSION_ADMISSION_JWT_*`, keys through upstream's jwx `AutoRefresh` instead of the line's own key set, and the fixes of the 1.x row folded in (keys that never answer are Unavailable, the refusal logged on the controller's logger, the `owner/repository` rule for changed entries, the Agent namespace check and the https requirement with a running controller on a refused URL, the last two from their own rows). A grant's `providers` grant nothing: a Session's egress credentials are the person's own (the re-pin's git-as-the-person decision). Its e2e commits return with the workspace e2e rows
- 2026-12-08: `test(e2e): wait for the admission's grant keys before signing grants` returns with the workspace e2e rows, like the row's other e2e commits
- 2026-12-11: its e2e re-seated as `chore(e2e): refuse an expired, another person's and another volume's grant`, with `test(e2e): wait for the admission's grant keys before signing grants` and `test(e2e): retry a Session create while the grant keys are unavailable` folded in: the lane sets `config.sessions.admission.jwt` with `allowHttp` for the in-cluster Service the suite's signer serves its JWKS behind, and the key wait also waits out a key set the admission fetched before the signer served (`signed by an unknown key` until its next refetch)
- 2026-12-17: `Session.changed` is 10002. The 1.x database conversion writes the new field number directly.
