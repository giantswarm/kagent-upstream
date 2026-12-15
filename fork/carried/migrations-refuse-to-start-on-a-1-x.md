---
id: migrations-refuse-to-start-on-a-1-x
fork: kagent
theme: compat-migrations
category: compat
status: carried
commits:
  - 'fix(migrations): refuse to start on a 1.x database instead of migrating it'
upstream:
  outcome: fork-only
  refs: []
  exit: 'Retire with the conversion once every installation runs the 2.x line.'
  class: 6
  destination: 'CheckLineRelease, the giantswarm source''s precheck: a line database short of core version 7 (every release from v1.23.0 holds it) is refused before any source writes; agent-platform''s kagent range keeps the fleet on 1.34 before 2.0; giantswarm/agent-platform validateKagentLineCrossing'
  first_step: 'The core precheck refuses the AgentInstance layout. The conversion has a separate release gate for Session databases.'
  source: 'giantswarm @ 44a6eda0c; PreCheck: new branch'
  test: 'TestAgentInstanceBaseline, TestConvertLineDatabase and TestLineReleaseCheck on PostgreSQL'
  recheck: 'At pre-release review and the seeded upgrade from kagent 1.34.'
  owner: unassigned
  draft: ''
  decision: 'issuecomment-6301319662, amended issuecomment-6339634309'
  couplings: [compat-migrations]
  open_question: ''
depends_on: []
verified: 2026-12-15
---
# fix(migrations): refuse to start on a 1.x database instead of migrating it

## Change

`fix(migrations): refuse to start on a 1.x database instead of migrating it`

## Reason

The AgentInstance-era releases recorded core version 1 under the same tracking table as the GA baseline. The core precheck and migration report recognize the old tables in the configured schema or their original public layout. An installation with that layout needs a fresh database and retains the old database. Later 1.x Session databases use the conversion in the giantswarm track.

## History

fork-only: upstream has no released baseline to protect

2026-10-21: decided in the fork-reduction review of the compat-migrations theme: fork-only (class 6): the refusal becomes the PreCheck of the conversion's fork migration source, the stop-version kagent 1.20.0, with the chart's line-crossing check refusing a running kagent below it.

2026-10-22: amended in the fork-reduction review of the compat-migrations theme: the conversion re-pin is the first past Substrate GA (fallback 2026-11-24), with one conversion written then against the frozen format; whether it runs as a one-shot agent-platform Job or as fork code for that one re-pin is decided then.
