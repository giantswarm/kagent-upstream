---
id: ci-fork-publish-the-controller-with-giant-swarms
fork: kagent
theme: identity-authorizer
category: gs-specific
status: carried
commits:
  - 'ci(fork): publish the controller with Giant Swarm''s authenticator and authorizer as controller-extensions'
upstream:
  outcome: fork-only
  refs: [kagent-dev/kagent#2658, kagent-dev/kagent#3326]
  exit: 'the platform runs the stock controller image, its authorization and egress policy compilation answered by webhooks (kagent-dev/kagent#3326); the image is then no longer consumed and this commit drops at the following re-pin. Re-check: 2026-11-17'
depends_on: []
verified: 2026-10-22
---
# ci(fork): publish the controller with Giant Swarm's authenticator and authorizer as controller-extensions

## Change

`ci(fork): publish the controller with Giant Swarm's authenticator and authorizer as controller-extensions`

## Reason

the platform's controller is giantswarm/kagent-extensions: the kagent controller embedded through upstream's `app.Options` with Giant Swarm's authenticator and authorizer. A consumer runs it under the kagent chart, which is written for the controller of its own release: the CRDs, the configuration and the database schema the controller migrates at start. Built and released in its own repository, the binary pins one release of this line while the chart follows the installation's range, and nothing keeps the two on one release. The line therefore publishes it beside the controller, from the same commit: `go/extensions.Dockerfile` builds the kagent-extensions source at the commit `go/kagent-extensions.commit` pins (moved by Renovate's regex manager) against this tree, with this tree's replace lines and `FORK_VERSION` set to the build's version, and the pipeline publishes it as `giantswarm/kagent/controller-extensions` with the line's version, multi-arch, cosign-signed and attested, its digest the last column of `builds.md`. A consumer sets the controller's image repository to it, and the chart's own tag names the same release. The binary refuses to start under a chart of another release (its `FORK_VERSION` against the chart's `IMAGE_TAG`)

## History

fork-only, never upstream: it builds a Giant Swarm component. Its exit is the webhook proposal kagent-dev/kagent#3326 (filed 2026-10-22).
- 2026-12-17: the build fetches the pinned kagent-extensions commit as a Go module (`go mod download`, GOPROXY and GOSUMDB) instead of a Git fetch, and `scripts/fork/extensions-pin-check.sh` (fork-ledger workflow, release gate) refuses a pin on no branch or tag, and for a stable release one that main and every tag lack. A commit no ref holds can be garbage-collected, and the image could then no longer be built from source.
- 2026-12-24: the build accepts a pin whose commit carries a tag. Go resolves such a commit to the tag, so the check compares the origin hash of the downloaded module with the pin; a pseudo-version is still checked by its suffix.
