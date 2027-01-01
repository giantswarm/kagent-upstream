---
id: build-install-lsof-in-the-images-that-run
fork: kagent
theme: session-lifecycle
category: bugfix
status: carried
commits:
  - 'fix(build): install lsof in the images that run an agent''s commands'
upstream:
  outcome: to-file
  refs: []
  exit: 'to file: the same package in the four Dockerfiles as a kagent-dev/kagent pull request, once its text is reviewed. Exit: that pull request is on the pin, or the runtime no longer shares its user with an agent''s commands'
depends_on: [build-retry-the-alpine-package-step-on-a]
verified: 2026-12-31
---
# fix(build): install lsof in the images that run an agent's commands

## Change

`fix(build): install lsof in the images that run an agent's commands`

## Reason

BusyBox's `lsof` ignores its options and lists every process. An agent that freed a port with `kill $(lsof -t -i:4317)` therefore stopped its own runtime, which has the same user, and Substrate marked the Actor as crashed in the middle of the turn. With the real `lsof` the command stops the listener on that port only. An agent can still stop its runtime on purpose, which needs a separate user for its commands

## History

- 2026-12-31: added on kagent v1.0.3, for 2.0. The images are `go/Dockerfile` (shared with the controller), `go/harness/claude`, `go/harness/codex` and `go/sandbox/guest`
