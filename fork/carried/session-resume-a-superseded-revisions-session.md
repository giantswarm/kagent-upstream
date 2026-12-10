---
id: session-resume-a-superseded-revisions-session
fork: kagent
theme: session-lifecycle
category: bugfix
status: carried
commits:
  - 'fix(session): resume a superseded revision''s session on the current one'
upstream:
  outcome: fork-only
  refs: [giantswarm/kagent-upstream#170]
  exit: the release after the fleet runs kagent 2.0 drops it and refuses a database that still holds a session converted from the line's 1.x schema
depends_on: []
verified: 2026-12-10
---
# fix(session): resume a superseded revision's session on the current one

## Change

`fix(session): resume a superseded revision's session on the current one`

## Reason

the workflow resumed a session's Actor on the runtime revision it was prepared on and refused an Actor of any other ActorTemplate, so a conversation started before its agent was re-rendered by a newer release kept the old revision's template for good: a revision rendered before the egress trust settings (`SSL_CERT_FILE`, `REQUESTS_CA_BUNDLE` → `/run/kagent/egress/trust-bundle.pem`) failed every model call with `x509: certificate signed by unknown authority` once the egress gateway intercepted TLS, while new conversations of the same agent worked, and on an installation upgraded through several releases most READY conversations sat on superseded revisions whose templates, rendered before credential injection, still carried the model credential inline and were never collected (giantswarm/kagent-upstream#170). Before a turn dials a quiesced Actor (under the turn's dispatch reservation), on the Resume RPC of a suspended session, and on the leader's sweep every `KAGENT_REVISION_REPOINT_INTERVAL` (5m; `controller.revisionRepointInterval`; 0 disables) over the settled READY sessions on superseded revisions, an Actor whose agent has a newer current revision in the same atespace is moved onto that revision's ActorTemplate (Substrate's `UpdateActor`, accepted while the Actor is suspended; the resume restores its data onto the new template's golden), given that revision's egress allowlist and recorded as prepared on it, so the superseded revision becomes unreferenced and the runtime revision GC deletes it with its ActorTemplate. The repoint is idempotent at every step, a lifecycle operation that claimed the session meanwhile wins and the Actor goes back, a template Substrate refuses for a different sandbox config or volume layout is logged and the session stays on its revision; a live or paused Actor is never moved. The 1.3 counterpart of `release-1.2`'s giantswarm/kagent-upstream#171 and #190 on the session workflow. Docs: `docs/architecture/runtime-and-lifecycle.md` "Sessions converted from the 1.x line"

## History

to file — prepared in the fork: branch `upstream/session-superseded-revision` (mirror `main` + the patch, DCO-signed, no fork references)

- 2026-12-10: re-seated on kagent v1.0.1 (`release/v1.0.x@ef9b671e`). v1.0.1 has no Resume operation, since Substrate's router wakes a suspended Actor for the next turn, so the 1.x resume path is not carried. Two paths move an Actor: a turn, from the gateway after `PrepareSend` reserves the dispatch and before the dial, and the leader's sweep. The interval moves from `KAGENT_REVISION_REPOINT_INTERVAL` to `config.sessions.revisionRepointInterval` (field 10002, 5m by default, `0s` disables), which the chart does not render by default. The egress policy follows the revision through `EnsureActorEgressPolicy` with the new revision in place of the line's `ReplaceActorEgressPolicy`. The sweep now also leaves a session whose idle boundary is pending but not yet claimed, so the quiescence worker never suspends an Actor the sweep is moving. Substrate 2.0 accepts the move under the same conditions as the 1.x line (volumes other than system info and existing volumes, and the snapshot location, unchanged). `fix(session): keep the repoint within the lint rules` is folded into the commit. A gateway test now checks that a send repoints once before it dials, also when the repoint fails.
- 2026-12-10 (review, Quentin): narrowed to the upgrade's one-time move. kagent pins a session to its revision on purpose ("Existing Sessions and creation retries keep their pinned revision", `docs/architecture/configuration-and-compilation.md:203-206` at `ef9b671e`; "Existing Sessions keep their pinned configuration after Agent edits", `:250`), and the row's 1.x triggers are gone on v1.0.1: every template carries the egress trust settings and no inline credential (`ActorTemplateForRevision`). Moving a session this release prepared would also fail its next start: the runtime's durable bootstrap cache names the old revision and `bootstrap.Load` refuses it. What remains is a session converted from the 1.x schema, whose 1.x runtime image calls `kagent.api.v1alpha1.TaskStoreService`, which v1.0.1 does not serve (it serves `kagent.runtime.v1`), so it cannot answer until moved once. A converted revision has no bootstrap bundle and every revision this release prepares has one: `GetConversionTarget` and `ListConvertedSessions` move only a session whose prepared revision has none onto a current revision that has one; a session this release prepared keeps its revision. A moved runtime has no cached bundle and its egress carries runtime authority only, so the bootstrap service also accepts a Session actor's runtime token for its own template's bundle. Upstream has no 1.x line to convert, so the row is fork-only and leaves once the fleet has upgraded.
