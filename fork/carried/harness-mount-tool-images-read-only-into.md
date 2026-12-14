---
id: harness-mount-tool-images-read-only-into
fork: kagent
theme: harness-variety
category: feature
status: carried
commits:
  - 'feat(harness): mount tool images read-only into the runtime'
upstream:
  outcome: open
  refs: [kagent-dev/kagent#3190, kagent-dev/kagent#3192]
  exit: 'with #3192'
depends_on: []
verified: 2026-12-10
---
# feat(harness): mount tool images read-only into the runtime

## Change

`feat(harness): mount tool images read-only into the runtime`

## Reason

a coding agent needs language toolchains (Go, Node, Helm, …) that the Harness image does not carry, and baking each one into the Harness image makes one image per combination. `Harness.spec.workload.toolImages` lists digest-pinned OCI images; the controller mounts each one read-only into the runtime as a Substrate image volume at `/opt/kagent/tools/<name>` and sets `KAGENT_TOOL_PATHS` to their `bin/` directories, which the Go ADK, Claude and Codex runtimes append to their `PATH` after the image's own; a BYO image is image-managed and extends its own `PATH` from the variable, and the Python ADK is not wired (its `extend_path_from_tool_images` helper has no caller and stays until the exit). The session tool images (`sessions-mount-the-tool-images-a.md`) build on this contract. Carried as the head of the upstream pull request

## History

open — kagent-dev/kagent#3192 (for kagent-dev/kagent#3190)

- 2026-12-10: kagent-dev/kagent#3192 is still open. Re-seated on kagent v1.0.1 (`release/v1.0.x@ef9b671e`) on `HarnessWorkload`, whose `image` is now a pointer. The tool image volumes and mounts come after the workspace ones and before the skill image volumes, so the existing check of 32 volumes and 32 mounts per container covers them. `ToolImages` joins the revision digest with `omitempty`, so a revision without tool images keeps its digest. The Go ADK extends its `PATH` before it reads the bootstrap bundle. The Claude adapter keeps only `childEnvironment` from the line. `pinnedEnvironment` belongs to a later row. The Agent CRD gains no field, because an Agent on v1.0.1 names its Harness by `harnessRef` and does not embed it. The Python `extend_path_from_tool_images` has no caller, on the line or here, and the platform does not ship the Python ADK. That is left to the review before the release.
- 2026-12-17: the API type doc, the generated Harness CRD and `docs/architecture/configuration-and-compilation.md` claim the `PATH` extension for the Go ADK, Claude and Codex only. BYO images manage their own `PATH`; the Python ADK is unwired and keeps its helper pending kagent-dev/kagent#3192, still the exit
