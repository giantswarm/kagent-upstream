#!/usr/bin/env bash
# A stable release of the line runs on a stable Substrate (FORK.md, "Release
# scheme"). `make substrate-pin-check` calls this with the two pins and the
# version being published:
#
#   substrate-pin-check.sh <chart pin> <module pin> [<release version>]
#
# The chart pin is the Makefile's SUBSTRATE_VERSION (the charts' substrate
# dependency and the worker image), the module pin the go/go.mod replace
# target's version (the ate-api contract the controller is compiled against),
# the release version the tag the pipeline publishes (`v1.6.1`,
# `v1.6.1-rc.1`) or empty for a dev build. A stable release (`vX.Y.Z`) needs
# a stable chart pin, and a module pin that is a stable version or a Go
# pseudo-version naming the commit the chart pin's tag `v<chart pin>` points to
# on giantswarm/substrate (SUBSTRATE_REPO, any git remote, overrides it): the
# module path has no /v2, so Go cannot take the line's v2 tags as module
# versions and the replace names the tagged commit. Anything else is refused,
# naming the version, with exit 1: the Substrate release is promoted first, the
# pin moved to it and a new candidate cut. A candidate or a dev build passes
# whatever the pin: a candidate exists to prove a prerelease Substrate.
set -euo pipefail

if [ $# -lt 2 ] || [ $# -gt 3 ]; then
  echo "usage: $0 <chart pin> <module pin> [<release version>]" >&2
  exit 64
fi

chart=$1
module=$2
release=${3:-}
stable='^v?[0-9]+\.[0-9]+\.[0-9]+$'

if [[ ! "$release" =~ $stable ]]; then
  echo "${release:-dev build}: not a stable release, the Substrate pin is not checked (chart ${chart}, module ${module})"
  exit 0
fi

repo=${SUBSTRATE_REPO:-https://github.com/giantswarm/substrate.git}
pseudo='[.-][0-9]{14}-([0-9a-f]{12})$'

refused=()
[[ "$chart" =~ $stable ]] || refused+=("the charts' SUBSTRATE_VERSION ${chart} is a prerelease")
if [[ "$module" =~ $stable ]]; then
  :
elif [[ "$module" =~ $pseudo ]]; then
  commit=${BASH_REMATCH[1]}
  if [[ "$chart" =~ $stable ]]; then
    tag=v${chart#v}
    refs=$(git ls-remote "$repo" "refs/tags/${tag}" "refs/tags/${tag}^{}") || {
      echo "ERROR: cannot read the tags of ${repo}" >&2
      exit 1
    }
    tagged=$(awk -v peeled="refs/tags/${tag}^{}" -v plain="refs/tags/${tag}" '$2 == peeled { p = $1 } $2 == plain { t = $1 } END { print (p != "" ? p : t) }' <<<"$refs")
    if [ -z "$tagged" ]; then
      refused+=("Substrate ${tag} is not tagged on ${repo}")
    elif [[ "$tagged" != "$commit"* ]]; then
      refused+=("the go.mod replace target github.com/giantswarm/substrate ${module} names ${commit}, not ${tag} (${tagged:0:12})")
    fi
  fi
else
  refused+=("the go.mod replace target github.com/giantswarm/substrate ${module} is a prerelease")
fi

if [ ${#refused[@]} -gt 0 ]; then
  printf -v named '%s; ' "${refused[@]}"
  echo "ERROR: ${release} is a stable release that does not run on a stable Substrate: ${named%; }. Promote the Substrate release first, move the pin to it (Makefile SUBSTRATE_VERSION, go/go.mod replace to the tag's commit) and cut a new candidate." >&2
  exit 1
fi

echo "${release} runs on Substrate ${chart} (module ${module})"
