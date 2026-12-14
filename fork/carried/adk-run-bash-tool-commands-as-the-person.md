---
id: adk-run-bash-tool-commands-as-the-person
fork: kagent
theme: harness-variety
category: gs-specific
status: carried
commits:
  - 'feat(adk): the bash tool commits as the person of the turn'
  - 'fix(harness): claude and codex commit as the person of the turn'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#3014]
  exit: 'upstream gives a runtime the person of the turn as a git identity (name and email) on the kagent, Claude and Codex Harnesses. Today it forwards only an opaque principal ID (auth.PrincipalID), and the platform''s authenticator (kagent-extensions) forwards the verified email unencoded, which is what this row reads. Re-check: at each re-pin'
depends_on: [adk-name-the-person-of-the-turn]
verified: 2026-12-14
---
# feat(adk): the bash tool commits as the person of the turn

## Change

`feat(adk): the bash tool commits as the person of the turn`, `fix(harness): claude and codex commit as the person of the turn`

## Reason

a coding agent working as a person could not commit as them: git failed with "Author identity unknown" or recorded the sandbox user (giantswarm/kagent-upstream#290). A command of the Go ADK's bash tool, and every process the Claude and Codex drivers start for a turn, now gets `GIT_AUTHOR_NAME`, `GIT_AUTHOR_EMAIL`, `GIT_COMMITTER_NAME` and `GIT_COMMITTER_EMAIL` set to the person of the turn (`apia2a.PersonOfTurn`, `apia2a.WithGitIdentity`): the share holder in `x-kagent-user` on a turn a writable share authorizes (sent by the row `adk-name-the-person-of-the-turn`), otherwise the session's owner in `x-user-id`, which every turn carries. The ID is both the name and the email, and only an ID that is a bare email address gets an identity: the platform's authenticator keys a person by their verified email, while upstream's encodes an opaque principal ID and a ServiceAccount caller has no address. A turn without such a person gets no identity, and an identity the configured environment carries is dropped, so git's own error stands rather than a stand-in author. Credentials (`GH_TOKEN`, credential helpers, placeholders, `glab`) are not the runtime's: the platform's Harness environment configures them

## History

CLI credential setup is removed from the ADK and native drivers. Per-turn git
author and committer identity remain because they identify the authenticated
person independently of credential access. Platform Harness literals configure
git, gh and glab; Session grants still control real credentials at the gateway.

2026-11-20: kagent-dev/kagent#3014 adopted an allowlist and was closed unmerged by the stale bot. The replacement carries exact Harness literals through serialized ADK shell configuration after baseline filtering; it never passes an arbitrary runtime TOKEN variable. Placeholder values, git credential-helper configuration and GitLab OAuth/host settings belong to the platform. Keep per-turn commit identity separate from authentication. Keep the current helper until replacements pass on each Harness; see docs/architecture/cli-credential-integration.md.

2026-12-14, re-seated at the re-pin onto release/v1.0.x and narrowed to the commit identity: the `GH_TOKEN` placeholder half of the ADK commit is dropped (the platform's Harness literals configure the CLIs) and the omp half left with the omp Harness for giantswarm/harness-images. The person is `x-kagent-user` on a share's turn, else `x-user-id`, read from the A2A call by one helper in `go/api/a2a` the ADK and both drivers share; an ID that is not an email address gives no identity.
