---
id: a2agateway-run-a-turn-a-share
fork: kagent
theme: writable-shares
category: bugfix
status: carried
commits:
  - 'fix(a2agateway): run a turn a share of the session authorizes in its owner''s session'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#3066, kagent-dev/kagent#3189, kagent-dev/kagent#3282]
  exit: 'class 6 fork-only. Reason: the Slack gateway''s thread collaborators send turns through a writable share, and upstream removed writable shares for its GA (kagent-dev/kagent#3189; #3066 closed for that reason). Carried: at the re-pin past #3189 this fork reshapes the patch additively rather than reverting #3189: a writable scope beside upstream''s read-only share (a new value, column or table, never upstream''s removed fields), on the re-pin that theme T13''s conversion targets (a pure-add migration in T13''s reserved goose range, a down-conversion at this row''s exit). The shape keeps the actor policy of kagent-dev/kagent#3282, under which a share token never widens an actor''s access. Held: no reply goes to the closed #3065 and #3066 stays closed unmerged (history). Queued for after GA, target kagent-dev/kagent: a new multi-party Sessions proposal covering contributor identity (the owner''s session, the visitor as the person of the turn with the visitor''s credentials) on every runtime and per-sender workspace isolation on the harnesses that keep a working directory. Test: this fork''s shared-turn e2e and the platform lab''s coding test share stage. Dependencies: theme T13, adk-name-the-person-of-the-turn and session-refuse-a-share-on-a-session-whose-harness-runs-code ride with this row. Exit: the upstream issue is decided and its shape is on the line, or the Slack gateway''s fallback is on the line (a collaborator''s turn sent under the thread owner''s token, the collaborator named in message metadata); reviewed at each re-pin; no calendar date. Owner: unassigned. Draft: comment of 2026-10-22 on the identity theme issue (internal)'
depends_on: []
verified: 2026-12-08
---
# fix(a2agateway): run a turn a share of the session authorizes in its owner's session

## Change

`fix(a2agateway): run a turn a share of the session authorizes in its owner's session`

## Reason

the runtime keys its session on `x-user-id` and the context id, and the runtime dialer forwarded the visitor there, so a turn a session share authorized started an empty session in the conversation's context: a Slack collaborator klaus-gateway lets into a thread (giantswarm/klaus-gateway#356) got an agent with no history (seen on a production installation). The dialer now names the share's owner, as the HTTP A2A handler does for a session share; the visitor stays the person of the turn (`x-kagent-user`) and keeps their own credentials (MCP and model calls). What the runtime keys on `x-user-id` follows the owner too, as before klaus-gateway#356: the long-term memory of the agent and the sessions of its sub-agents

## History

kagent-dev/kagent#3066 (`71b1e7857`), carried as the pull request has it

2026-10-20: decided in the fork-reduction review of theme T9 (findings comment of that date on the theme issue, internal): class 6: writable shares stay in the fork with the #3189 revert carried from the re-pin past it; a new upstream issue on multi-party sessions is the exit, reviewed at each re-pin.
- 2026-12-08: re-seated on kagent v1.0.1, whose shares are read-only (kagent-dev/kagent#3189), additively as the exit planned: `CreateSessionShareRequest.permission` and `SessionShare.permission` (field 10001, `SessionSharePermission`), the scope in `session_share_scope`, the table the conversion giantswarm/000003 fills from the 1.x `permission` column. A `READ_WRITE` share lets its holder send and cancel A2A turns (create and update on its Session) and nothing else; unset is read-only, upstream's share. The 1.x line also let a writable share rename, revert and delete the Session through the Session service; v1.0.1's transport gate refuses a share every non-A2A write, and the line keeps that. The share's recipient is authorized for the verb as on v1.0.1 (kagent-dev/kagent#3282's policy identity), the owner supplies only the storage key. The dialer change is unchanged: the runtime still keys its native session on `x-user-id`
- 2026-12-16: upstream exit to file: `SessionShare.permission` and `CreateSessionShareRequest.permission` (10001, `SessionSharePermission`) have no open upstream item; kagent-dev/kagent#3065 and #3066 are closed and the identity-model reply on #3065 is not posted
- 2026-12-17: the exit no longer asks for a reply on the closed #3065: filing is held until after GA, and the queued step is a separate multi-party Sessions proposal for contributor identity and per-sender workspace isolation. kagent-dev/kagent#3066 closed unmerged and stays history
