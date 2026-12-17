---
id: api-set-runtime-cpu-and-memory-limits
fork: kagent
theme: harness-variety
category: feature
status: carried
commits:
  - 'feat(api): set runtime CPU and memory limits per Harness'
upstream:
  outcome: merged
  refs: [kagent-dev/kagent#3625, kagent-dev/kagent#3626]
  exit: 'cherry-pick of 5972637d (kagent-dev/kagent#3625, merged on main after v1.1.0-beta1, not on release/v1.0.x); drops when the pin includes #3625'
depends_on: []
verified: 2026-12-17
---
# Set runtime CPU and memory limits per Harness

## Change

`Harness.spec.resources.cpu` and `Harness.spec.resources.memory` override the controller's
`runtimeDefaults.cpu` and `runtimeDefaults.memory` independently for every runtime started from the Harness. Admission
refuses a non-positive quantity, the compiler resolves the limits into the revision (`harnessLimits` in
`go/core/internal/translator/compiler.go`), and they join the revision digest, so a changed limit prepares a new
revision while existing Sessions keep theirs.

## Reason

A Harness whose image carries heavier toolchains needs more compute than the controller-wide default without resizing
every Agent in the installation. The 1.x line had the same field in `feat(runtime): apply controller defaults and
per-Harness resource limits`; v1.0.1 has only the controller-wide `ControllerConfig.runtime_defaults`.

## History

2026-12-08: dropped at the re-pin onto `release/v1.0.x` with `feat(runtime): apply controller defaults and per-Harness
resource limits`, as half upstream (the controller defaults) and half unconsumed (the per-Harness limits).

2026-12-17: the row review keeps `Harness.spec.resources`. Picked from kagent-dev/kagent#3625 (`5972637d`,
`cherry-pick -x`) without its `Harness.spec.securityContext` context, which the pin does not have, and with the tests on
v1.0.2's `ObjectReference`, so it does not drop by patch id. The API shape is the 1.x line's (`cpu` and `memory`
quantities beside `env`). The 1.x chart's `harness.resources` and `harnesses[].resources` values are not carried: the
platform renders its own Harness objects.
