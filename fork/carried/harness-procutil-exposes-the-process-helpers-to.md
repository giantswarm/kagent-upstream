---
id: harness-procutil-exposes-the-process-helpers-to
fork: kagent
theme: harness-variety
category: gs-specific
status: carried
commits:
  - 'feat(harness): procutil exposes the process helpers to BYO harness images'
  - 'feat(harness): procutil exposes KillProcessGroup'
upstream:
  outcome: to-file
  refs: [kagent-dev/kagent#2884]
  exit: "an upstream public package for BYO harness images with the same helpers (issue to file, linked from #2884)"
depends_on: []
verified: 2026-12-10
---
# feat(harness): procutil exposes the process helpers to BYO harness images

## Change

`go/harness/runtime/procutil` wraps the process-group, bounded-buffer and private-file helpers of `go/harness/internal/utils` in a public package.

## Reason

the omp harness moves out of this tree to giantswarm/harness-images, a separate Go module that cannot import an `internal` package. The wrapper only adds code: claude, codex, runtime and workspace keep importing `internal/utils`, so a re-pin never conflicts on it

## History

2026-12-10: added for the omp move to giantswarm/harness-images (giantswarm/giantswarm#39850)
