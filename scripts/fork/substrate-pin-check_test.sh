#!/usr/bin/env bash
# Tests of scripts/fork/substrate-pin-check.sh against a local stand-in for
# giantswarm/substrate.
#
#   scripts/fork/substrate-pin-check_test.sh
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0

git_() { git -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false -c tag.gpgsign=false "$@"; }

upstream=$work/substrate
git_ init -q -b giantswarm "$upstream"
git_ -C "$upstream" commit -q --allow-empty -m candidate
candidate=$(git -C "$upstream" rev-parse HEAD)
git_ -C "$upstream" tag v2.0.0-rc.1
git_ -C "$upstream" commit -q --allow-empty -m stable
stable=$(git -C "$upstream" rev-parse HEAD)
git_ -C "$upstream" tag -a -m v2.0.0 v2.0.0
git_ -C "$upstream" commit -q --allow-empty -m lightweight
light=$(git -C "$upstream" rev-parse HEAD)
git_ -C "$upstream" tag v2.0.1

pseudo() { printf 'v0.0.0-20261222202127-%s' "${1:0:12}"; }

expect() {
  local want=$1 name=$2 chart=$3 module=$4 release=$5 got=0
  SUBSTRATE_REPO=$upstream "$here/substrate-pin-check.sh" "$chart" "$module" "$release" >"$work/out" 2>&1 || got=$?
  if [[ "$got" == "$want" ]]; then
    echo "ok: $name"
  else
    echo "FAIL: $name: exit $got, want $want"
    sed 's/^/  /' "$work/out"
    failures=$((failures + 1))
  fi
}

expect 0 "a candidate passes on a prerelease pin" 2.0.0-rc.1 "$(pseudo "$candidate")" v2.0.0-rc.1
expect 0 "a dev build passes whatever the pin" 2.0.0-rc.1 "$(pseudo "$candidate")" ""
expect 0 "stable on the commit an annotated stable tag names" 2.0.0 "$(pseudo "$stable")" v2.0.0
expect 0 "stable on the commit a lightweight stable tag names" 2.0.1 "$(pseudo "$light")" v2.0.1
expect 0 "stable on a stable module version" 2.0.0 v2.0.0 v2.0.0
expect 0 "a pseudo-version with a base version" 2.0.0 "v1.0.2-0.20261222202127-${stable:0:12}" v2.0.0
expect 1 "stable on a prerelease chart pin" 2.0.0-rc.1 "$(pseudo "$stable")" v2.0.0
expect 1 "stable on another commit than the tag's" 2.0.0 "$(pseudo "$candidate")" v2.0.0
expect 1 "stable on a chart version the line never tagged" 2.0.2 "$(pseudo "$stable")" v2.0.0
expect 1 "stable on a prerelease module version" 2.0.0 v2.0.0-rc.1 v2.0.0
got=0
"$here/substrate-pin-check.sh" 2.0.0 >/dev/null 2>&1 || got=$?
if [[ "$got" == 64 ]]; then echo "ok: refuses a missing argument"; else echo "FAIL: refuses a missing argument: exit $got, want 64"; failures=$((failures + 1)); fi

if [ "$failures" -gt 0 ]; then
  echo "$failures failure(s)" >&2
  exit 1
fi
