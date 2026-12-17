#!/usr/bin/env bash
# The controller-extensions image builds the giantswarm/kagent-extensions
# commit go/kagent-extensions.commit pins (go/extensions.Dockerfile). A commit
# that no branch or tag of that repository contains can be garbage-collected,
# and the image could then no longer be built from source. The fork-ledger
# workflow and the release gate call:
#
#   extensions-pin-check.sh [<release version>]
#
# Without a version, or for a candidate (`v2.0.0-rc.1`), the pin must be on a
# branch or a tag; for a stable release (`v2.0.0`), on main or a tag.
# EXTENSIONS_REPO overrides the repository URL (tests use a local one).
set -euo pipefail

if [ $# -gt 1 ]; then
  echo "usage: $0 [<release version>]" >&2
  exit 64
fi

cd "$(git rev-parse --show-toplevel)"
release=${1:-}
repo=${EXTENSIONS_REPO:-https://github.com/giantswarm/kagent-extensions}
commit=$(tr -d '[:space:]' < go/kagent-extensions.commit)
if [[ ! "$commit" =~ ^[0-9a-f]{40}$ ]]; then
  echo "ERROR: go/kagent-extensions.commit must hold one full commit SHA, got '${commit}'" >&2
  exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git -C "$work" init -q --bare
git -C "$work" fetch -q --filter=blob:none "$repo" '+refs/heads/*:refs/heads/*' '+refs/tags/*:refs/tags/*'

contains() {
  git -C "$work" for-each-ref --contains "$commit" --format='%(refname)' "$@" 2>/dev/null || true
}

if [[ "$release" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  refs=$(contains refs/heads/main refs/tags)
  if [ -z "$refs" ]; then
    echo "ERROR: ${release} is a stable release built on kagent-extensions ${commit}, which main and every tag lack: merge it and pin the commit of main" >&2
    exit 1
  fi
else
  refs=$(contains refs/heads refs/tags)
  if [ -z "$refs" ]; then
    echo "ERROR: ${commit} is on no branch or tag of ${repo}: push it to a branch (its pull request's) and pin that, or pin a commit of main" >&2
    exit 1
  fi
fi
echo "kagent-extensions ${commit} is on $(head -n1 <<<"$refs")${release:+ (release ${release})}"
