---
id: session-the-sessions-actor-with-its-workspace-directory
fork: kagent
theme: workspace-volumes
category: feature
status: carried
commits:
  - 'feat(session): the Session''s actor with its workspace directory'
  - 'chore(e2e): Sessions in their own directories of one workspace volume'
upstream:
  outcome: to-file
  refs: [agent-substrate/substrate#1637, agent-substrate/substrate#1988, agent-substrate/substrate#2567, agent-substrate/substrate#2828, agent-substrate/substrate#3053]
  exit: 'prerequisites, all open: agent-substrate/substrate#2567 (shared volume), #2828 (per-mount sub_path and read_only) and #3053 (per-actor sub-path of a shared volume); the commit drops once those merge and upstream also has an equivalent for concurrent writable mounts of one volume by several Actors (what as#1988, closed unmerged, proposed), at a pin that carries all of it'
depends_on: []
verified: 2026-12-08
---
# feat(session): the Session's actor with its workspace directory

## Change

`feat(session): the Session's actor with its workspace directory`

## Reason

a Session admitted on a workspace volume works in its own directory of that one shared read-write-many volume: every revision's ActorTemplate declares two existing volumes (the Session's own directory read-write at `/workspace`, the shared mirrors read-only at `/mirrors`), and the Session's Actor supplies its volume source's directories for them at create (`${SESSION_ID}` expanded), through the Substrate line's mount of an existing volume at a sub-path (`Actor.existing_volumes`, Substrate 1.7.0); a source outside that layout or with a handle over Substrate's 256 characters is refused. An Actor without a source supplies none and its create request is byte-identical to before. Deleting the Session deletes its Actor and records a `SessionDirectoryReleased` Event naming the volume and the directory, for the volume's owner to delete; kagent never touches the volume. Upstream `sessions.idleTtl` deletes idle Sessions, and the volume owner drops directories for Sessions kagent no longer lists. Every dispatch carries the turn's working directory (`x-kagent-working-directory`: `/workspace` with a volume, `/data/workspace` without). The Kind lane moves from the CSI hostpath snapshot fixture to an NFS read-write-many class with the workspace's bare mirrors

## History

to file; with the volume source and the admission, once the Substrate mount of an existing volume (agent-substrate/substrate#1637) has landed upstream. It waits on agent-substrate/substrate#1637 and #1988.

The ref kagent-dev/kagent#1988 (an unrelated CEL validation pull request, merged 2026-06-12) is corrected to agent-substrate/substrate#1988 (open, configurable volume access modes), the item the exit names.

Upstream's mount of one shared volume across actors is a stack of open drafts under agent-substrate/substrate#1637: #2567 (an atespace-scoped `SharedVolume` an actor mounts, on the merged `Volume.external` union of #2653), #2828 (`VolumeMount.sub_path` and `VolumeMount.read_only`, the per-mount directory view and permission) and #3053 (`Actor.shared_volume_sub_paths`, set at `CreateActor` and keyed by the template's volume name, the per-actor directory). Together they are the upstream shape of the line's `Actor.existing_volumes` with `${SESSION_ID}` expanded: the filing reshapes this commit onto `external.shared_volume` with a per-actor sub-path once #3053 and its stack have merged, and concurrent read-write holders still need #1988's `READ_WRITE_MANY`. agent-substrate/substrate#1994 (the preview gate for external volumes) merged on 2026-10-15; the installation's ate-api enables it.
- 2026-12-08: re-seated on the Substrate 2.0 line's existing volumes (`Volume.existing_volume`, `Actor.existing_volumes` 10001, `VolumeMount.sub_path`/`read_only`): every template declares `workspace` and `workspace-mirrors`, a Session supplies them at create, a fork on a source is refused (no Actor with existing volumes from a tag). `Session.last_turn_time` is field 20, the working directory rides `x-kagent-working-directory`, and the chart's management Role may now create the `SessionDirectoryReleased` Event (the 1.x line had no such grant). The Kind lane's NFS class returns with the workspace e2e rows
- 2026-12-11: its e2e re-seated as `chore(e2e): Sessions in their own directories of one workspace volume` (`session_workspace_test.go`, `mocks/invoke_workspace_session.json`, `newInteractionFixtureWith`, and the fixture's `workspaceGrant` and `admit`): on `kagent.api.v1`, the Session's model requests picked by `x-kagent-agent-instance-id`, the pause by the Actor's `SUSPENDED` state and the answer sent with `sendResume`. The 1.x commit's skip is not carried: `test(e2e): run the session directory proofs on Substrate 1.7.0-rc.2` removed it on the 1.x line and is squashed into the Substrate pin, whose line creates a missing read-write `sub_path` at the bind (giantswarm/substrate#239)
- 2026-12-16: upstream exit to file for `Session.last_turn_time` (field 20, read by workspace-manager's directory cleanup): no upstream issue or pull request carries it, and agent-substrate/substrate#1988, which the exit names, was closed unmerged
- 2026-12-17: last_turn_time dropped (Quentin): upstream sessions.idleTtl deletes idle Sessions and the volume owner drops a directory kagent no longer lists.
- 2026-12-17: agent-substrate/substrate#1988 closed unmerged and leaves the exit (history); the exit names the open #2567, #2828 and #3053 and an upstream equivalent for concurrent writable mounts. The removed `Session.last_turn_time` is replaced by upstream `sessions.idleTtl`, which deletes idle Sessions, plus the volume owner's cleanup of directories for Sessions kagent no longer lists
