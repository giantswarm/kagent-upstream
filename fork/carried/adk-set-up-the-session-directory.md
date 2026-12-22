---
id: adk-set-up-the-session-directory
fork: kagent
theme: workspace-volumes
category: feature
status: carried
commits:
  - 'feat(adk): set up the session directory, fetch changed repos'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3131, kagent-dev/kagent#3157, kagent-dev/kagent#3158]
  exit: 'an upstream session volume source lands (issue to file, the re-pin''s workspace decision), then kagent-dev/kagent#3157 and kagent-dev/kagent#3158 reopened on v1.0.x'
depends_on: [harness-claude-in-its-session-directory-changed]
verified: 2026-12-08
---
# feat(adk): set up the session directory, fetch changed repos

## Change

`feat(adk): set up the session directory, fetch changed repos`

## Reason

on the `kagent` Harness a Session admitted on a workspace volume started with an empty directory and the Go ADK's tools never reached it: `bash` ran in the scratch directory and the file tools resolved paths there. The Go ADK now reads the turn's dispatch per turn (`x-kagent-working-directory`, `x-kagent-mirrors-directory`, `x-kagent-changed-repositories`): before the first turn in a directory with mirrors it sets the directory up with the shared `go/harness/workspace` (moved out of `go/harness/internal` for it), a clone with alternates of every mirror (`git clone --shared --no-checkout`, `origin` the provider's URL, checked out at the agent's first `git switch`), then fetches exactly the changed repositories inside the dispatched turn, under a per-repository timeout and a total budget, so the fetch leaves through the egress gateway as the turn's caller with no token in the sandbox, in the environment `bash` gets (`turn.CommandEnvironment`, moved from the tools). `AGENTS.md` notes say how to start work in a repository, and the working-directory rule names them; `.kagent/workspace.json` records the setup, a later turn retrying only what it records as failed, a resumed turn (an answer or an approval) sets up nothing, and a session with earlier turns whose directory is set up again is told so. A clone or fetch that fails is the message of the turn's first working status, naming the repository and the reason, and the turn runs. `bash` runs in the turn's directory and the file tools resolve relative paths there, the scratch directory staying reachable by its absolute path; a turn without a directory keeps the scratch directory. Proven by unit tests on the executor (no volume, a refused fetch, a resumed turn, a returning session) and the tools, and by the fork e2e `TestSessionWorkspaceDirectory` on a Declarative agent with the bash tool

## History

open upstream as kagent-dev/kagent#3158 (branch `upstream/adk-session-directory`, stacked on #3157). The upstream form builds on upstream's skills-only `NewSkillExecutionTools` rather than on `adk-register-the-execution-tools-without-skills.md`, and keeps the turn's directory in a `go/adk/pkg/turn` package (`directory.go`), beside kagent-dev/kagent#3131's files in that package; the tools resolve paths in the turn's directory exactly as here. #3158 conflicts with upstream `main`; its rebased head is prepared as branch `upstream/adk-session-directory-2` (`f01184e29`, on `upstream/claude-session-directory-2`) Rebased onto upstream `main` @ `7a0a4fd0` and folded with the Go ADK setup and the returning-session notice into one upstream-ready commit as branch `upstream/session-first-turn-fetch` (`12de768a`, DCO-signed, no fork references, `make -C go test` and lint green there); it supersedes the heads above, and a human decides whether it replaces kagent-dev/kagent#3157 and #3158. On 2026-10-27 kagent-dev/kagent#3157 and #3158 were rebased onto upstream `main` @ `bc2a745ca` from `upstream/session-first-turn-fetch`, split back into one commit each (`cb75c2695` on `upstream/claude-session-directory`, `96990f006` on `upstream/adk-session-directory`), with the retry of a failed clone or fetch, the clone that keeps no mirror path as origin, the fetch failure label and the workspace setup notice mark folded in; the Go ADK part follows upstream's builtin tools (kagent-dev/kagent#3283), which have no scratch directory. kagent-dev/kagent#3155 and #3156 (the volume source on CreateSession) were closed on 2026-10-20 in favour of Substrate's shared volumes (agent-substrate/substrate#2567).

- 2026-12-08: re-seated on kagent v1.0.1 (`release/v1.0.x@ef9b671e`). The dispatch headers are read from `go/api/a2a` (`apia2a.`), not `go/api/adk`. v1.0.1's builtin tools (kagent-dev/kagent#3283) have no scratch directory: a turn whose dispatch names no directory keeps the configured workspace. The setup uses `go/harness/workspace` with `AGENTS.md` as its notes, as on the line. The line's allowlisted command environment (`turn.CommandEnvironment`) is not part of this commit: it stays with `adk-run-bash-tool-commands-on-an-allowlisted`, since v1.0.1 keeps the Actor environment for bash on purpose.

2026-12-22: the proof is the fork e2e `TestSessionWorkspaceDirectory` on the `kagent` Harness, which asserts the set-up directory (`.kagent`, `AGENTS.md`, a clone of every mirror) before a Session's first command; the earlier `TestGoADKSessionWorkspace` was not carried at the re-pin.
