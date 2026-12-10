---
id: harness-the-codex-turns-usage-on-its-final
fork: kagent
theme: harness-variety
category: feature
status: carried
commits:
  - 'feat(harness): report a turn''s usage through the A2A usage extension'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#2461, kagent-dev/kagent#3307]
  exit: 're-check against #2461 and #3307'
depends_on: []
verified: 2026-12-10
---
# feat(harness): the codex turn's usage on its final task status

## Change

`feat(harness): the codex turn's usage on its final task status`

## Reason

a turn on the codex Harness ended with no usage on its final task status, so a client that reads a turn's tokens from `kagent.dev/a2a/usage` (as it does for the claude Harness) showed nothing for codex (giantswarm/kagent-upstream#608). The codex driver now sums each `thread/tokenUsage/updated` of the turn — its own thread and its subagent threads, a replayed notification once, across an input-required pause — onto the outcome of a completed, failed or interrupted turn. Codex reports tokens, never a price: the usage's cost is optional, so a codex turn carries prompt, cached and output tokens and no `costUsd` (nor `numTurns`); a claude turn's carries both as before

## History

fork-only: it extends the turn usage that `api-withdraw-the-harness-turn-limits.md` carries, which upstream `main` does not have (upstream reports a codex turn's tokens per model call, on its chat spans). The re-pin that drops those commits drops this one with them

2026-10-21: kagent-dev/kagent#3307 (draft) reports a codex turn's tokens from the shared A2A executor through the #2461 extension, with no codex-specific code; it does not carry this row's `kagent.dev/a2a/usage` key.

2026-12-10, re-seated at the re-pin onto release/v1.0.x in a new shape, with `test(harness): guard the turn usage on the final task status` folded in: kagent v1.0.1 reports task usage through the versioned A2A extension `https://kagent.dev/extensions/usage/v1` (kagent-dev/kagent#2461), on the ADK runtimes only. The shared harness runtime now stamps that extension on the final status of claude and codex turns from the model calls the drivers already report (`runtime.ModelCall`), seeded from the stored task like the ADK; the 1.x `kagent.dev/a2a/usage` shape with `costUsd` and `numTurns` is gone. Exit: offer it upstream as the harness half of #2461. Consumer change (S5): agentlab's coding test reads `UsageFromMetadata` instead of `kagent.dev/a2a/usage`.
