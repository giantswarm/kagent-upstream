---
id: session-refuse-a-share-on-a-session-whose-harness-runs-code
fork: kagent
theme: writable-shares
category: feature
status: carried
commits:
  - 'feat(session): refuse a share on a Session whose Harness runs code'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#3189]
  exit: 'class 6 fork-only, rides a2agateway-run-a-turn-a-share: the refusal protects writable shares on the harnesses that keep a working directory; upstream''s read-only shares cannot run a turn (go/core/internal/service/session/service.go:413 on kagent-dev/kagent main 96c40300), so upstream has nothing to refuse. First step: none; the per-sender isolation question goes into the multi-party sessions issue of that row. Test: the platform lab''s coding test share stage. Dependencies: a2agateway-run-a-turn-a-share. Exit: with that row. Re-check: at each re-pin. Owner: unassigned'
depends_on: []
verified: 2026-12-08
---
# feat(session): refuse a share on a Session whose Harness runs code

## Change

`feat(session): refuse a share on a Session whose Harness runs code` and `fix(session): refuse a share unless the Session's Harness runs the kagent runtime`

## Reason

a coding agent's runtime keeps what a turn leaves behind (a repository hook, a build target), so a share of its Session would run one sender's leftovers under the next sender's credentials; the platform's gateway refuses such shares on its own surfaces only, while `CreateSessionShare` let a creator mint one directly. `CreateSessionShare` reads the Session's Agent and its Harness (inline or `harnessRef`) and refuses a writable share with `FailedPrecondition` and a message naming the remedy (a Session of one's own) unless the Harness is the `kagent` runtime: `claude`, `codex` and `byo` are refused, and an Agent or Harness that cannot be read refuses the share too; a read-only share is not checked, as upstream, since it sends no turn, so the rule is fail-closed and needs no API field; reads, sends and existing shares are unchanged. The rule is derived from the runtime because a Harness field is one upstream will not carry (kagent-dev/kagent#3065 drops read-write shares) and one an inline Harness could leave out. It does not cover the `kagent` runtime's own file and bash tools, which can also leave files behind in a Session's working directory. Delete this patch when per-sender isolation runs each sender's turn apart

## History

to file — prepared in the fork: branch `upstream/session-share-runs-sender-code` (mirror `main` at the pin `6c4cfb2b` + the patch, no API change, DCO-signed, no fork references); no upstream pull request found for a share refusal on a Harness

2026-10-20: decided in the fork-reduction review of theme T9 (findings comment of that date on the theme issue, internal): class 6, rides the writable-share row; upstream's read-only shares make it moot there.
- 2026-12-08: re-seated on kagent v1.0.1 with `fix(session): refuse a share unless the Session's Harness runs the kagent runtime` folded in: the service reads the Agent's required `harnessRef` (v1.0.1 has no inline Harness) through `WithAgentReader`, the manager's client, and refuses every share, read-only or writable, unless that Harness is `kagent`, as on the 1.x line
- 2026-12-17: narrowed to writable shares (Quentin): upstream's read-only shares (`CreateSessionShare`, kagent v1.0.2) are issued on every Harness and send no turn, so the fork checks only the writable shares it adds
