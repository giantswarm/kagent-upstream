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
  exit: 'Retire with the conversion once every installation has crossed the required 1.x stop release.'
  class: 6
  destination: 'the conversion''s stop-version check; giantswarm/agent-platform validateKagentLineCrossing'
  first_step: 'The core precheck refuses the AgentInstance layout. The conversion has a separate release gate for Session databases.'
  source: 'giantswarm @ 44a6eda0c; PreCheck: new branch'
  test: 'TestAgentInstanceBaseline and TestConvertLineDatabase on PostgreSQL'
  recheck: 'At pre-release review and the seeded upgrade from the required 1.x stop release.'
  owner: unassigned
  draft: ''
  decision: 'issuecomment-6301319662, amended issuecomment-6339634309'
  couplings: [compat-migrations]
  open_question: ''
depends_on: []
verified: 2026-12-11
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
