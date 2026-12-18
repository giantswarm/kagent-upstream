---
id: migrations-convert-a-line-1-x-database-to-the
fork: kagent
theme: compat-migrations
category: compat
status: carried
commits:
  - 'feat(migrations): convert a line 1.x database to the kagent v1.0.1 schema in the giantswarm track'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#3399]
  exit: 'giantswarm/000001 and 000002 catch a 1.x database up to upstream''s core 000001, giantswarm/000003 converts it, giantswarm/000007 removes the revision credentials a converted database carried without a source; the four leave with the 2.x line once every installation runs it, each kept as a no-op body under its version (the runner refuses a database version below the newest embedded one that has no file). The giantswarm track (app.Options.ExtraMigrations) ends with its last row: a row that leaves drops its schema in a new giantswarm migration, in the release before the re-pin that brings upstream''s version of it when the names collide (the core track runs first); once no row is left and every installation ran the drops, the next release removes the source behind a precheck like CheckLineRelease'
depends_on: []
verified: 2026-12-15
---
# feat(migrations): convert a line 1.x database to the kagent v1.0.1 schema in the giantswarm track

## Change

`feat(migrations): convert a line 1.x database to the kagent v1.0.1 schema in the giantswarm track`, `feat(controller): run the migrations alone as a job, with a report before and after` and `feat(helm): run the line's migration job before the controller of a release starts`

## Reason

A database the line's 1.x releases migrated holds core versions 1 to 7: upstream's `000001` as it was at the previous pin `92dd6caa` and the line's own `000002` to `000007`. Upstream's core track at v1.0.1 has `000001` edited in place, `000002_runtime_bootstrap` and `000003_session_revert_operation`; goose applies no version at or below the highest one a database holds, so the core track does nothing there, the controller fails on the missing columns at runtime, and every later upstream core version up to 7 (upstream `main` already has `000004_push_signing_state`) would be skipped silently. Stored bytes changed too: `Session` field 15 is `AgentProvenance` in `kagent.api.v1` (a 1.x row fails to decode), `SessionShare` was renumbered by kagent-dev/kagent#3189 and lost its permission, the push outbox and the snapshot content scope are gone, and long-term memory is keyed `<namespace>/<name>`.

The conversion is the line's giantswarm track, registered through upstream's `app.Options.ExtraMigrations`, migration `000003`, one transaction: upstream's deltas, the snapshot fidelity (`VOLUMES`, what the Substrate 2.x line converts every snapshot to), the share permission in `session_share_scope`, the proto rewrites in PL/pgSQL, one pending push delivery per registration with undelivered outbox rows, the memory keys, and core's tracking table left at upstream's versions 1 to 3. It also keeps the line's own schema on every database (the quiescence lease, the fencing sequence, `agent_deleted`). `go/core/pkg/lineconvert` reports row counts and digests of selected content projections; private table-name constants keep repeated SQL identifiers consistent; `-migrate-only` runs it before and after the migrations and fails on a difference, and the chart's `migrationJob` runs that as a hook after stopping the previous controller.

## History

2026-11-26: written for the re-pin onto kagent v1.0.1.
- 2026-12-17: `000003` writes the new fork field numbers directly in Session and Checkpoint payloads and drops `Session.last_turn_time` and `Session.last_quiescence_failure`. Already-converted lab databases must be converted again from 1.x.
- 2026-12-17: `000003` writes a session the line's 1.x controller suspended while idle as RUNTIME_STATE_READY. Upstream keeps an idle session READY while its Actor sleeps in Substrate and has no way back from SUSPENDED for a session, so a converted suspended session refused every message (S7 lab).
- 2026-12-18: `000007` removes from every runtime revision a credential with neither a URI nor an Actor token source: the 1.x ChatGPT Session provider's `fromSession` binding, which `000003` carried with its origin and which the v1 controller refuses (`decode runtime egress base`), so a converted codex Session's Actor egress failed to apply (S7 lab). The binding is dropped, not mapped to an `ate-secret://<provider>/<namespace>/<path>` URI: the 1.x row names neither the provider nor the path, which a v1 EgressPolicy `credentialProvider` chooses. Every other credential is kept unchanged. A database an earlier 2.0 release converted is repaired by the next migration run; no conversion from 1.x again is needed.
