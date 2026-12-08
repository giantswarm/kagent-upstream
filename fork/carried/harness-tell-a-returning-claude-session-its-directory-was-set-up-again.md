---
id: harness-tell-a-returning-claude-session-its-directory-was-set-up-again
fork: kagent
theme: workspace-volumes
category: feature
status: carried
commits:
  - 'feat(harness): tell a returning claude Session its directory was set up again'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3157, kagent-dev/kagent#3158]
  exit: 'an upstream session volume source lands (issue to file, the re-pin''s workspace decision), then kagent-dev/kagent#3157 and kagent-dev/kagent#3158 reopened on v1.0.x'
depends_on: [adk-set-up-the-session-directory]
verified: 2026-12-08
---
# feat(harness): tell a returning claude Session its directory was set up again

## Change

`feat(harness): tell a returning claude Session its directory was set up again`

## Reason

a Session that returns after its session directory was cleaned up gets a fresh directory from the workspace's mirrors. The Go ADK runtime told such a Session in its turn's first status message; the `claude` Harness set the directory up silently, so a returning `claude` Session could assume files it wrote before still exist. The notice and the composition of a turn's setup status message now live in `go/harness/workspace` (`FreshDirectoryNotice`, `Report.TurnNotice`) for both runtimes; the `claude` Harness counts a turn that continues an earlier conversation (a continuation ID) as returning

## History

to file — prepared in the fork: branch `upstream/claude-fresh-directory-notice`, stacked on `upstream/adk-session-directory` (kagent-dev/kagent#3158). The upstream form names the dispatch headers from `go/api/a2a`, as #3157 declares them. Rebased onto the mirror `main` @ `b42a6c53a` as branch `upstream/claude-fresh-directory-notice-2` (`80c3ffee1`, on `upstream/adk-session-directory-2`) Rebased onto upstream `main` @ `7a0a4fd0` and folded with the Go ADK setup and the returning-session notice into one upstream-ready commit as branch `upstream/session-first-turn-fetch` (`12de768a`, DCO-signed, no fork references, `make -C go test` and lint green there); it supersedes the heads above, and a human decides whether it replaces kagent-dev/kagent#3157 and #3158. On 2026-10-27 kagent-dev/kagent#3157 and #3158 were rebased onto upstream `main` @ `bc2a745ca` from `upstream/session-first-turn-fetch`, split back into one commit each (`cb75c2695` on `upstream/claude-session-directory`, `96990f006` on `upstream/adk-session-directory`), with the retry of a failed clone or fetch, the clone that keeps no mirror path as origin, the fetch failure label and the workspace setup notice mark folded in; the Go ADK part follows upstream's builtin tools (kagent-dev/kagent#3283), which have no scratch directory. kagent-dev/kagent#3155 and #3156 (the volume source on CreateSession) were closed on 2026-10-20 in favour of Substrate's shared volumes (agent-substrate/substrate#2567).

- 2026-12-08: kagent-dev/kagent#3157 and kagent-dev/kagent#3158 were closed unmerged by the stale bot. Re-seated on kagent v1.0.1 (`release/v1.0.x@ef9b671e`): the claude driver's `prepareWorkspace` keeps v1.0.1's `setUp` (no setup for a turn that resumes deferred input) and takes `returning` (`turn.ContinuationID != ""`) for `Report.TurnNotice`; the driver test names the dispatch headers from `go/api/a2a`.
