---
id: adk-name-the-person-of-the-turn
fork: kagent
theme: writable-shares
category: feature
status: carried
commits:
  - 'fix(adk): name the person of the turn as the request span''s end user'
upstream:
  outcome: fork-only
  refs: []
  exit: 'leaves with writable shares: upstream''s shares are read-only (docs/architecture/a2a-transports.md), so upstream runs no turn whose sender is not the owner and its request span already names the trusted user. The row drops when writable shares move out of the fork (the share-modes follow-up, giantswarm/giantswarm#39847, e.g. a session manager on kagent''s public API), or earlier if kagent-dev/kagent#3327 lands and its per-turn event naming the verified sender is what traces are read for. Test: TestRuntimeDialerRunsASharedTurnInTheOwnersSession, TestRequestSpanNamesThePersonOfTheTurn; the S7 shared-turn check reads user.id on the runtime''s invoke_agent span. Re-check: at each re-pin. Owner: Quentin'
depends_on: [a2agateway-run-a-turn-a-share]
verified: 2026-12-10
---
# fix(adk): name the person of the turn as the request span's end user

## Change

`fix(adk): name the person of the turn as the request span's end user`

## Reason

a turn a writable share authorizes runs in the owner's session: the gateway sets `x-user-id` to the owner, whose conversation the runtime keys on, so the runtime's request span named the owner as `user.id` on a turn the share holder sent. On such a turn the gateway now forwards the holder it authenticated (the principal ID, the same form `x-user-id` carries) as `x-kagent-user` (`apia2a.UserHeader`), and the span takes the person of the turn from it; every other turn carries no `x-kagent-user` and the span keeps `x-user-id`. Only the request span reads it: authorization, credentials and usage do not. The Go ADK's own child spans and the Python runtime still name the owner, as on 1.x.

## History

to file with "name the agent and the user on every model call", which brings `x-kagent-user` upstream, and the shared-turn row

2026-10-20: decided in the fork-reduction review of theme T9 (findings comment of that date on the theme issue, internal): class 6, rides the writable-share row; nothing to file on its own.

2026-12-10, re-seated at the re-pin onto release/v1.0.x: the gateway part moved into this row, since `runtime-name-the-agent-and-the-user` is not re-seated with it, and `x-kagent-user` is now sent only on a share's turn instead of on every turn of a resolved caller. Exit tied to writable shares leaving the fork (decided with Quentin).
