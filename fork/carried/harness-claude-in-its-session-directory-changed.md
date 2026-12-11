---
id: harness-claude-in-its-session-directory-changed
fork: kagent
theme: workspace-volumes
category: feature
status: carried
commits:
  - 'feat(harness): claude in its session directory, changed repos fetched'
  - 'fix(harness/workspace): a clone keeps no mirror path as origin'
  - "fix(harness/workspace): codex's workspace fixture names a provider origin"
  - 'fix(harness): retry a failed workspace clone or fetch on a later turn'
  - 'fix(harness/workspace): a failed fetch no longer blames the origin'
  - 'fix(harness/workspace): retry a clone whose mirror objects moved during it'
  - 'fix(harness/workspace): remove only a partial clone the setup made'
  - "fix(harness/workspace): read git's messages in the C locale"
  - 'fix(harness/workspace): remove a clone whose local branch was not removed'
  - 'chore(e2e): claude works in its session directory of a workspace volume'
  - 'fix(harness/workspace): move a clone into place only once it is finished'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3157, kagent-dev/kagent#3158, giantswarm/kagent-upstream#769, giantswarm/kagent-upstream#770]
  exit: 'an upstream session volume source lands (issue to file, the re-pin''s workspace decision), then kagent-dev/kagent#3157 and kagent-dev/kagent#3158 reopened on v1.0.x'
depends_on: [harness-agent-git-trusts-the-mirrors]
verified: 2026-12-08
---
# feat(harness): claude in its session directory, changed repos fetched

## Change

`feat(harness): claude in its session directory, changed repos fetched` and `fix(harness/workspace): a clone keeps no mirror path as origin`

## Reason

the `claude` Harness ran Claude Code in the fixed `/data/workspace`, so a Session admitted on a workspace volume never worked in its own directory, and that directory started empty. Claude Code is now spawned per turn in the directory the dispatch names (`x-kagent-working-directory`). Every dispatch of a Session whose source mounts the mirrors also names them (`x-kagent-mirrors-directory`) and the repositories its admission named as changed since the sync (`x-kagent-changed-repositories`). Before the first turn in such a directory the runtime clones every bare mirror with alternates (`git clone --shared --no-checkout`, `origin` the mirror's origin without user information, no working tree until the agent's `git switch`, network-filesystem settings), fetches exactly the changed repositories from origin inside the dispatched turn, under a per-repository timeout and a total budget, writes `CLAUDE.md` notes and records the setup in `.kagent/workspace.json`, so a later turn retries only the clones and fetches it records as failed (until they succeed, under the same timeout and budget) and a resumed turn sets up nothing; a changed entry that is not `<owner>/<repository>` is named in the notice, never dropped silently (giantswarm/kagent-upstream#769, giantswarm/kagent-upstream#770). A clone or fetch that fails is the turn's first status message (a new `runtime.Notice`, a working status of the A2A task) and the turn runs. The setup is the shared `go/harness/workspace` for the Go ADK runtime to reuse; a harness that runs as root runs it as the agent's user through its own `prepare-workspace` subcommand, since inside the sandbox root may not write the user's directory on the volume. A read of the mirror's origin that fails other than for a mirror without one (`git config` exit status 1), as one racing the workspace sync's rewrite of the mirror's config does, is tried again and then a problem `origin unknown: <cause>`, the clone left without an origin URL rather than with the mirror's path; a clone whose origin is a local path is never fetched (`not fetched: no provider origin`), and a git error's reason keeps its first `fatal:`/`error:` line beside the last (giantswarm/kagent-upstream#761; `TestPrepareReportsAnUnreadableMirrorOrigin`, `TestPrepareRetriesAMirrorOriginRead`, `TestPrepareWithAMirrorWithoutOrigin`, `TestReason`)

## History

open upstream as kagent-dev/kagent#3157 (branch `upstream/claude-session-directory`, off upstream `main`). The upstream form declares the dispatch headers in `go/api/a2a` beside `DispatchHeader`, folds in the mirrors' `safe.directory` fix (`harness-agent-git-trusts-the-mirrors.md`) and leaves out the run-as-root `prepare-workspace` subcommand: upstream's image starts Claude Code as its own user, so its setup needs no hand-over. At the re-pin onto an upstream with #3157 this commit shrinks to that subcommand. #3157 conflicts with upstream `main`; its rebased head is prepared as branch `upstream/claude-session-directory-2` (`e6c7072d9`, on the mirror `main` @ `b42a6c53a`) Rebased onto upstream `main` @ `7a0a4fd0` and folded with the Go ADK setup and the returning-session notice into one upstream-ready commit as branch `upstream/session-first-turn-fetch` (`12de768a`, DCO-signed, no fork references, `make -C go test` and lint green there); it supersedes the heads above, and a human decides whether it replaces kagent-dev/kagent#3157 and #3158.

2026-10-26: giantswarm/kagent-upstream#769 and #770 are the line's own bug reports, closed on 2026-10-21 as fixed on the line by giantswarm/kagent-upstream#796 (v1.22.4); the upstream thread is unchanged, kagent-dev/kagent#3157 and #3158 are still open. On 2026-10-27 kagent-dev/kagent#3157 and #3158 were rebased onto upstream `main` @ `bc2a745ca` from `upstream/session-first-turn-fetch`, split back into one commit each (`cb75c2695` on `upstream/claude-session-directory`, `96990f006` on `upstream/adk-session-directory`), with the retry of a failed clone or fetch, the clone that keeps no mirror path as origin, the fetch failure label and the workspace setup notice mark folded in; the Go ADK part follows upstream's builtin tools (kagent-dev/kagent#3283), which have no scratch directory. kagent-dev/kagent#3155 and #3156 (the volume source on CreateSession) were closed on 2026-10-20 in favour of Substrate's shared volumes (agent-substrate/substrate#2567).

- 2026-12-08: kagent-dev/kagent#3157 and kagent-dev/kagent#3158 were closed unmerged by the stale bot (2026-11-24, 2026-11-18). Re-seated on kagent v1.0.1 (`release/v1.0.x@ef9b671e`): the gateway forwards the mirrors directory and the changed repositories beside the working directory (`go/api/a2a` headers), and the setup runs in-process in the runtime through `go/harness/workspace`. The v1.0.1 image already starts Claude Code as uid 65532, so the line's run-as-root `prepare-workspace` subcommand and its hand-over are not carried.
- 2026-12-08: the workspace fixes are re-seated one commit each in the line's order, through the line's `go/harness/workspace` at each commit without what v1.0.1 does not carry (`PrepareAs`, glab's configuration, the placeholders, the actor-JWT helpers, `AsThePerson` until its own row). `fix(harness/workspace): a failed fetch no longer blames the origin` also moves the Go ADK, claude and codex tests to the new message, which the line did one commit later, so each commit stays green. The e2e expectations it changed return with the workspace e2e rows.
- 2026-12-11: its e2e re-seated as `chore(e2e): claude works in its session directory of a workspace volume` (`claude_workspace_test.go`, `mocks/invoke_claude_workspace.json`), with the later e2e changes of the 1.x line folded in: the workspace Sessions' resend window (`e2e-wait-out-a-workspace-sessions-mount`) and the message of a failed fetch (`the fetch from origin failed`). The Agent reaches the fixtures' origins through an EgressPolicy it references (kagent-dev/kagent#3177) instead of `Agent.spec.egress`. The git-as-the-person expectations of `chore(e2e): git and gh act as the person on the kagent and claude Harnesses` are not carried: that moved out of the fork with decision A1 and is proven in S7
