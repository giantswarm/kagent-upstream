---
id: sessions-mount-the-tool-images-a
fork: kagent
theme: harness-variety
category: feature
status: carried
commits:
  - 'feat(sessions): mount the tool images a session is created with'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3192, agent-substrate/substrate#1051, agent-substrate/substrate#2754]
  exit: 'kagent-dev/kagent#3192 (open) merged and on the pin, with agent-manager selecting an Agent variant with its toolchains instead of per-Session tool images; the conversion of existing toolset Sessions (the upgrade''s repoint of a converted toolset Session) stays until the 1.x upgrade retires'
depends_on: [harness-mount-tool-images-read-only-into]
verified: 2026-12-10
---
# feat(sessions): mount the tool images a session is created with

## Change

`feat(sessions): mount the tool images a session is created with`

## Reason

the platform's coding agents pick their toolchains per Session (Go 1.26 for one Session, Go 1.25 for another of the same Agent), and a Harness's tool images serve every Session of every Agent on it. `CreateSession` takes up to 16 `tool_images` (a name, a digest-pinned `oci` reference, the `egress_destinations` the tools need); the controller prepares a toolset revision from the Agent's latest successful revision, the same ActorTemplate with the image volumes, mounts and tool path added and the origins added to its egress, shared by every Session of that revision naming the same set, and records it with the Session. The node pulls a tool image outside the runtime's egress, so the controller admits only images from `config.sessions.toolImageRepositories` (empty by default: every session tool image refused), and a tool image may name only the egress origins in `config.sessions.toolImageEgressOrigins` (empty by default), so a caller cannot widen a runtime's egress beyond what the operator allows. Resume, forks and checkpoints keep a Session's tool images and their origins; a Session never reaches another toolset's origins.

Two parts are the line's, not upstream's. On kagent v1.0.1 a revision boots from a bootstrap bundle bound to its ActorTemplate, so the toolset revision is an Agent runtime revision with its own bundle (the base revision's configuration and Agent Card under the toolset revision's identity) and a template whose bootstrap descriptor names it; the golden boot keeps the base revision's bootstrap egress policy and a Session's Actor takes the toolset revision's policy through `EnsureActorEgressPolicy`, with the Agent's grants. And the upgrade moves a quiesced Session converted from the line's 1.x schema onto its Agent's current revision, which Substrate refuses for a template whose volumes differ, so a converted toolset Session moves onto the toolset revision derived from the current revision for its own tool images, the template created by the first repoint and taken once its golden snapshot is ready (the Session stays meanwhile, no turn waits for it). Cleanup keeps an unreferenced toolset revision (marked `toolset` in its source snapshot) for 30 minutes after it was last recorded. The 1.x database conversion maps `Session.tool_images` from 21 to 10003 and `Checkpoint.tool_images` from 9 to 10001. Docs: `docs/architecture/configuration-and-compilation.md`

## History

to file — prepared in the fork: branch `upstream/session-tool-images-6`, one commit on the head of kagent-dev/kagent#3192, with `upstream/codex-profile-tool-path` for the codex Harness image (`gh search prs -R kagent-dev/kagent "session tool images"`: none, 2026-10-22)

- 2026-12-10: re-seated on kagent v1.0.1 (`release/v1.0.x@ef9b671e`), a redesign, not a merge. A toolset revision gets its own `agent_revision` row and bootstrap bundle (`bootstrap.NewBundle` with the base bundle's configuration and Agent Card), and the derived template's `KAGENT_BOOTSTRAP_JSON` names the toolset revision and the bundle's SHA, so `GetBootstrapBinding` serves its golden boot; the revision is reserved (`ReserveToolsetRevision`) before its template is created and bound with the template's UID and spec digest right after. v1.0.1 has no `DefaultEgressPolicy`: the golden policy stays the bootstrap one and a Session's policy comes from `EnsureActorEgressPolicy` on the toolset revision's `egress_destinations` with the Agent's grants. `KAGENT_TOOL_PATHS` is the Harness's tool paths followed by the Session's, within the 32 env, volume and mount bounds. The binding has to exist before any Session references the revision, so cleanup holds an unreferenced revision whose source snapshot carries `toolset` for 30 minutes after it was last recorded (the line set the UID only in the Session's transaction), and collects the template of a reservation that never recorded its UID; the line's repoint created the toolset template without a reservation, which left it behind when the Session was deleted before it moved. `RepointQuiesced` moves a toolset Session onto the toolset revision of the current revision once its golden snapshot is ready; v1.0.1 has no Resume operation, so the line's `RepointToolsetSessionOperation` is not carried. The allowlists move from `KAGENT_SESSION_TOOL_IMAGE_REPOSITORIES`/`_EGRESS_ORIGINS` to `config.sessions.toolImageRepositories` (10003) and `config.sessions.toolImageEgressOrigins` (10004), empty by default; `CreateSessionRequest.tool_images` is 10001, `Session.tool_images` 21 and `Checkpoint.tool_images` 9 keep their 1.x numbers. A failed golden boot of a new toolset reserves no Session. Upstream checked 2026-12-10: kagent-dev/kagent#3192 open, no pull request for session tool images (`gh search prs -R kagent-dev/kagent "session tool images"`: none).
- 2026-12-10 (review, Quentin): the repoint moves only a Session converted from the line's 1.x schema (`fix(session): resume a superseded revision's session on the current one`), so a toolset Session this release prepared keeps its toolset revision, as upstream pins every Session; a converted toolset Session still moves onto the toolset revision of the current revision once its golden snapshot is ready.
- 2026-12-16: upstream exit to file: the per-Session tool images (`Session.tool_images` 21, `CreateSessionRequest.tool_images` 10001, `Checkpoint.tool_images` 9) have no upstream issue or pull request; the branch `upstream/session-tool-images-6` is not opened. The re-pin row review of 2026-12-10 makes kagent-dev/kagent#3192 (open) the exit: once it merges, agent-manager creates an Agent variant with toolchains and these fields leave the line
- 2026-12-17: `Session.tool_images` is 10003 and `Checkpoint.tool_images` is 10001. `CreateSessionRequest.tool_images` is 10001.
- 2026-12-17: the exit no longer names the unfiled branch `upstream/session-tool-images-6`: it is kagent-dev/kagent#3192 plus agent-manager selecting Agent variants with toolchains; the converted-Session move stays until the upgrade retires
