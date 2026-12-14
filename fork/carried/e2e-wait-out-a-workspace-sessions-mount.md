---
id: e2e-wait-out-a-workspace-sessions-mount
fork: kagent
theme: test-flakes
category: test
status: carried
commits:
  - 'chore(e2e): wait out a workspace Session''s mount, report a Pending claim'
upstream:
  outcome: to-file
  refs: []
  exit: 'drops when upstream''s workspace Session e2e waits for the volume mount before it gives up on a refused turn and names an unbound (Pending) claim with its phase and events; filed with the workspace API rows, which hold the filing decision'
depends_on: [session-the-sessions-actor-with-its-workspace-directory, api-workspace-volume-reference-and-admission-token, e2e-snapshotted-workspace-volume-and-grant-signer-fixtures]
verified: 2026-10-19
---
# chore(e2e): wait out a workspace Session's mount, report a Pending claim

## Change

`chore(e2e): wait out a workspace Session's mount, report a Pending claim`

## Reason

`TestSessionWorkspaceDirectory` failed on a claim of `csi-nfs-sc` left Pending with a bare phase comparison, and `TestClaudeSessionWorkspace` gave up on a refused turn after 30 s while its Actor's first resume was mounting the NFS volume (giantswarm/kagent-upstream#635). An unbound claim now fails after its three minutes naming its phase, its events oldest first (the provisioner's mount error among them) and the NFS server pod's state; a Session on the workspace volume resends a refused turn for three minutes, room for Substrate's retry after a 110 s mount timeout. Its unit test shows the report

## History

to file with the Session volume source series it serves
- 2026-12-11: re-seated as it was for the workspace fixture and `session_workspace_test.go`, on the fixture `retryWindow` of `chore(e2e): name the Session's Actor when a send stays refused`; the `claude_workspace_test.go` hunk returns with that test (`harness-claude-in-its-session-directory-changed`). The NFS server it reports on is Substrate's Kind setup's (`deployment/nfs-server`, label `app: nfs-server`, namespace `default`)
- 2026-12-17: depends on the workspace API row and the workspace fixture row; the exit requires the upstream proof to wait for the mount and name a Pending claim
