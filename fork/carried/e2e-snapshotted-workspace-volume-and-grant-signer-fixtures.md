---
id: e2e-snapshotted-workspace-volume-and-grant-signer-fixtures
fork: kagent
theme: test-flakes
category: test
status: carried
commits:
  - 'chore(e2e): workspace volume and grant signer fixtures'
upstream:
  outcome: to-file
  refs: []
  exit: 'drops when upstream has a shared volume a Session works in (the open agent-substrate/substrate#2567 stack) and an e2e fixture that proves signed admission of a Session onto it; filed with the workspace API rows, which hold the filing decision'
depends_on: [session-the-sessions-actor-with-its-workspace-directory, api-workspace-volume-reference-and-admission-token, session-configurable-admission-verifying-a-signed]
verified: 2026-12-11
---
# chore(e2e): workspace volume and grant signer fixtures

## Change

`chore(e2e): workspace volume and grant signer fixtures`

## Reason

a Session started in a clone of a snapshotted volume needs, in the e2e lane, a CSI driver with snapshots, a volume holding git clones, its snapshot handle and an issuer of the signed grant the Session is admitted with (giantswarm/kagent-upstream#293). The Kind lane installs the external snapshotter and the CSI hostpath driver (`scripts/kind/setup-csi-snapshots.sh`); `newWorkspaceFixture` clones two repositories of the git fixture into a volume, snapshots it and reads the driver and handle, then moves one origin; `go/core/test/grant` signs ES256 grants and serves their JWKS; `requireNoTokenInSandbox` and `requireNoOriginRequest` are the assertions the Session workspace tests share. Test code and lane setup only

## History

to file with the Session volume source series it serves

The grant signer half is upstream-ready: `go/core/test/grant` (without the providers of the caller-credential series) is part of the admission's upstream-ready commit, branch `upstream/session-volume-admission-2` (`5d3f43d1`), and the lane's grant signer behind a fixed Service with the refusal e2e is branch `upstream/session-admission-e2e` (`3dfdc7086`, stacked on it). The snapshotted workspace volume half (the CSI snapshot lane setup, `newWorkspaceFixture`, `requireNoTokenInSandbox`, `requireNoOriginRequest`) serves the Session's actor mount and waits with `session-the-sessions-actor-with-its-workspace-directory.md` on agent-substrate/substrate#1637.

The actor mount it serves waits on upstream's shared-volume stack, agent-substrate/substrate#3053 on #2828 and #2567 (all open drafts), and on #1988; its exit is that row's.
- 2026-12-11: re-seated on kagent v1.0.1 in the shape the 1.x line ended with, not the first commit's: the workspace is the Substrate line's existing volume on the NFS class (the CSI hostpath snapshot lane went away with `feat(session): the Session's actor with its workspace directory`), so `scripts/kind/setup-csi-nfs.sh` runs the Kind setup of the Substrate module `go/go.mod` pins (the 2.0 line has no release tag to clone) after the install, whose CRDs and pod certificate signers it needs. `newWorkspaceFixture` is the volume fixture with the public-origin variant; the git fixture's `head` and `push` join it in `egress_credential_contract_test.go`. The grant signer issues what the re-seated admission verifies (`agent_namespace`, `volume`, `mounts`, `changed`) and no `providers`, which grant nothing on this line. The lane's jwt admission configuration and the admission, Session workspace and Claude workspace e2e return with their rows
- 2026-12-17: depends on the volume-source row (`api-workspace-volume-reference-and-admission-token`) and the JWT admission row (`session-configurable-admission-verifying-a-signed`); the exit is upstream's shared volume plus a fixture proving signed admission
