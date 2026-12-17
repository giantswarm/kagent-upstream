#!/usr/bin/env bash
# Tests of scripts/fork/extensions-pin-check.sh against a local stand-in for
# giantswarm/kagent-extensions.
#
#   scripts/fork/extensions-pin-check_test.sh
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0

git_() { git -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false -c tag.gpgsign=false "$@"; }

upstream=$work/extensions
git_ init -q -b main "$upstream"
git_ -C "$upstream" commit -q --allow-empty -m main
on_main=$(git -C "$upstream" rev-parse HEAD)
git_ -C "$upstream" checkout -q -b feature
git_ -C "$upstream" commit -q --allow-empty -m feature
on_branch=$(git -C "$upstream" rev-parse HEAD)
git_ -C "$upstream" checkout -q --detach main
git_ -C "$upstream" commit -q --allow-empty -m tagged
on_tag=$(git -C "$upstream" rev-parse HEAD)
git_ -C "$upstream" tag v0.1.0
git_ -C "$upstream" commit -q --allow-empty -m orphan
orphan=$(git -C "$upstream" rev-parse HEAD)
git_ -C "$upstream" checkout -q main

line=$work/line
git_ init -q "$line"
mkdir -p "$line/go" "$line/scripts/fork"
cp "$here/extensions-pin-check.sh" "$line/scripts/fork/"

expect() {
  local want=$1 name=$2 pin=$3 release=${4:-} got=0
  printf '%s\n' "$pin" >"$line/go/kagent-extensions.commit"
  (cd "$line" && EXTENSIONS_REPO=$upstream scripts/fork/extensions-pin-check.sh ${release:+"$release"}) >/dev/null 2>&1 || got=$?
  if [[ "$got" == "$want" ]]; then
    echo "ok: $name"
  else
    echo "FAIL: $name: exit $got, want $want" >&2
    failures=$((failures + 1))
  fi
}

expect 0 "a commit of main" "$on_main"
expect 0 "a commit of a branch" "$on_branch"
expect 0 "a tagged commit" "$on_tag"
expect 1 "a commit on no branch or tag" "$orphan"
expect 1 "a short SHA" "${on_main:0:12}"
expect 0 "a candidate on a branch" "$on_branch" v2.0.0-rc.1
expect 0 "a stable release on main" "$on_main" v2.0.0
expect 0 "a stable release on a tag" "$on_tag" v2.0.0
expect 1 "a stable release on a branch only" "$on_branch" v2.0.0

if ((failures)); then
  echo "$failures failure(s)" >&2
  exit 1
fi
