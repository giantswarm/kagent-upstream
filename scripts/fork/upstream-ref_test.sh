#!/usr/bin/env bash
# Tests of the upstream ref the line follows (scripts/fork/upstream-ref.sh),
# the mirror of upstream's branches and tags (scripts/fork/mirror.sh) and the
# re-pin's resolution of that ref (scripts/fork/repin.sh), on local Git
# repositories standing in for kagent-dev/kagent and this fork.
#
#   scripts/fork/upstream-ref_test.sh
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0

export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.test
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.test
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
git() { command git -c init.defaultBranch=main -c commit.gpgsign=false -c tag.gpgsign=false "$@"; }

ok() { echo "ok: $1"; }
fail() {
  echo "FAIL: $1" >&2
  failures=$((failures + 1))
}
expect_eq() {
  if [ "$2" = "$3" ]; then ok "$1"; else fail "$1: got '$2', want '$3'"; fi
}
expect_in() {
  if grep -qF -- "$3" <<<"$2"; then ok "$1"; else fail "$1: no '$3' in: $2"; fi
}

# ref_of <file content> [mode]: upstream-ref.sh on a fork/upstream-ref of that content.
ref_of() {
  printf '%s\n' "$1" > "$work/upstream-ref"
  UPSTREAM_REF_FILE="$work/upstream-ref" "$here/upstream-ref.sh" "${@:2}"
}

# The ref, its short name and its mirror in a clone of the fork.
expect_eq "main: ref" "$(ref_of refs/heads/main)" refs/heads/main
expect_eq "main: name" "$(ref_of refs/heads/main name)" main
expect_eq "main: mirror" "$(ref_of refs/heads/main mirror)" origin/main
expect_eq "release branch: name" "$(ref_of refs/heads/release/v1.0.x name)" release/v1.0.x
expect_eq "release branch: mirror" "$(ref_of refs/heads/release/v1.0.x mirror)" origin/release/v1.0.x
expect_eq "tag: name" "$(ref_of refs/tags/v1.0.1 name)" v1.0.1
expect_eq "tag: mirror under upstream/" "$(ref_of refs/tags/v1.0.1 mirror)" refs/tags/upstream/v1.0.1
expect_eq "comments and blank lines are skipped" "$(ref_of $'# the followed ref\n\n  refs/heads/release/v1.0.x  ')" refs/heads/release/v1.0.x

for invalid in main v1.0.1 release/v1.0.x refs/heads/ refs/tags/ refs/remotes/origin/main ''; do
  if out=$(ref_of "$invalid" 2>&1); then
    fail "invalid ref '${invalid}' is refused: got '${out}'"
  else
    expect_in "invalid ref '${invalid}' is refused" "$out" "is not a full upstream ref"
  fi
done
status=0
ref_of refs/heads/main other >/dev/null 2>&1 || status=$?
expect_eq "an unknown mode is a usage error" "$status" 64

# commit <repo> <file> <content> <message>: a commit in a working repository.
commit() {
  printf '%s\n' "$3" > "$1/$2"
  git -C "$1" add "$2"
  git -C "$1" commit -q -m "$4"
}

# Upstream: main, release/v1.0.x, an annotated release tag v1.0.1 and a
# lightweight tag v1.0.0.
git init -q "$work/upstream-src"
commit "$work/upstream-src" base.txt base "upstream: base"
git -C "$work/upstream-src" tag v1.0.0
git -C "$work/upstream-src" checkout -q -b release/v1.0.x
commit "$work/upstream-src" release.txt one "upstream: release v1.0.1"
git -C "$work/upstream-src" tag -a -m "v1.0.1" v1.0.1
upstream_release=$(git -C "$work/upstream-src" rev-parse 'v1.0.1^{commit}')
upstream_release_tag=$(git -C "$work/upstream-src" rev-parse v1.0.1)
git -C "$work/upstream-src" checkout -q main
commit "$work/upstream-src" main.txt next "upstream: main moves on"
git clone -q --bare "$work/upstream-src" "$work/upstream.git"

# The fork: the consumed branch giantswarm (upstream's base and a carried
# commit that brings the re-pin's hunk check) and its own release tag v1.0.1,
# which names another commit than upstream's v1.0.1.
git clone -q "$work/upstream.git" "$work/fork-src"
git -C "$work/fork-src" checkout -q -b giantswarm v1.0.0
mkdir -p "$work/fork-src/scripts/fork"
cp "$here/hunks.py" "$work/fork-src/scripts/fork/hunks.py"
git -C "$work/fork-src" add scripts/fork/hunks.py
commit "$work/fork-src" carried.txt carried "feat: a carried change"
git -C "$work/fork-src" tag -f -a -m "the line's v1.0.1" v1.0.1 >/dev/null
fork_release_tag=$(git -C "$work/fork-src" rev-parse v1.0.1)
git init -q --bare "$work/origin.git"
git -C "$work/fork-src" push -q "$work/origin.git" giantswarm refs/tags/v1.0.1

# mirror <name>: mirror.sh from a fresh clone of the fork with upstream as a
# remote; its output lands in $out and its exit code in $status.
mirror() {
  rm -rf "${work:?}/${1:?}"
  git clone -q --no-tags -b giantswarm "$work/origin.git" "$work/$1"
  git -C "$work/$1" remote add upstream "$work/upstream.git"
  status=0
  out=$(cd "$work/$1" && MIRROR_PUSHED="$work/$1.pushed" "$here/mirror.sh" token 2>&1) || status=$?
}

mirror first
expect_eq "mirror: succeeds" "$status" 0
expect_eq "mirror: upstream's main" "$(git -C "$work/origin.git" rev-parse refs/heads/main)" "$(git -C "$work/upstream.git" rev-parse main)"
expect_eq "mirror: upstream's release branch" "$(git -C "$work/origin.git" rev-parse refs/heads/release/v1.0.x)" "$upstream_release"
expect_eq "mirror: an annotated tag under upstream/, the same tag object" "$(git -C "$work/origin.git" rev-parse refs/tags/upstream/v1.0.1)" "$upstream_release_tag"
expect_eq "mirror: a lightweight tag under upstream/" "$(git -C "$work/origin.git" rev-parse refs/tags/upstream/v1.0.0)" "$(git -C "$work/upstream.git" rev-parse v1.0.0)"
expect_eq "mirror: the fork's own v1.0.1 is kept" "$(git -C "$work/origin.git" rev-parse refs/tags/v1.0.1)" "$fork_release_tag"
expect_eq "mirror: no bare upstream tag is pushed" "$(git -C "$work/origin.git" tag -l v1.0.0)" ""
expect_in "mirror: names what it pushed" "$(cat "$work/first.pushed")" upstream/v1.0.1

mirror again
expect_eq "mirror again: succeeds" "$status" 0
expect_in "mirror again: is current" "$out" "mirror is current"

# The followed ref resolves to upstream's commit in a clone of the fork, for a
# branch and for a tag whose bare name is also one of the line's releases.
git clone -q -b giantswarm "$work/origin.git" "$work/consumer"
git -C "$work/consumer" fetch -q origin 'refs/heads/*:refs/remotes/origin/*' 'refs/tags/*:refs/tags/*'
for ref in refs/heads/release/v1.0.x refs/tags/v1.0.1; do
  mirror_ref=$(ref_of "$ref" mirror)
  expect_eq "resolve ${ref}: upstream's commit" "$(git -C "$work/consumer" rev-parse "${mirror_ref}^{commit}")" "$upstream_release"
  expect_eq "resolve ${ref}: the pin is the merge base" \
    "$(git -C "$work/consumer" merge-base origin/giantswarm "$mirror_ref")" "$(git -C "$work/upstream.git" rev-parse v1.0.0)"
done

# The re-pin onto upstream's annotated tag v1.0.1: its target is upstream's
# commit, never the line's own v1.0.1, and the line's tag is not overwritten.
git clone -q -b giantswarm "$work/origin.git" "$work/repin"
git -C "$work/repin" remote add upstream "$work/upstream.git"
status=0
out=$(cd "$work/repin" && UPSTREAM_REF=refs/tags/v1.0.1 CANDIDATE=sync/test \
  REPORT="$work/repin.md" REPORT_ENV="$work/repin.env" "$here/repin.sh" 2>&1) || status=$?
expect_eq "re-pin onto a tag: succeeds" "$status" 0
[ "$status" -eq 0 ] || echo "$out" >&2
expect_in "re-pin onto a tag: targets upstream's commit" "$(cat "$work/repin.env")" "target=${upstream_release}"
expect_in "re-pin onto a tag: rebased" "$(cat "$work/repin.env")" "status=rebased"
# shellcheck disable=SC2016 # the backquotes are the report's markdown.
expect_in "re-pin onto a tag: names the tag" "$(cat "$work/repin.md")" 'onto `upstream/v1.0.1`'
expect_eq "re-pin onto a tag: the line's v1.0.1 is kept" "$(git -C "$work/repin" rev-parse refs/tags/v1.0.1)" "$fork_release_tag"
expect_eq "re-pin onto a tag: the candidate sits on upstream's commit" \
  "$(git -C "$work/repin" merge-base sync/test "$upstream_release")" "$upstream_release"

# Upstream moves a tag it already published: the mirror stops and moves nothing.
git -C "$work/upstream-src" tag -f -a -m "v1.0.1 again" v1.0.1 main >/dev/null
git -C "$work/upstream-src" push -q -f "$work/upstream.git" refs/tags/v1.0.1
mirror moved
expect_eq "moved tag: the mirror stops" "$status" 1
expect_in "moved tag: names the tag" "$out" "upstream moved the tag"
expect_eq "moved tag: the fork's upstream/v1.0.1 is kept" "$(git -C "$work/origin.git" rev-parse refs/tags/upstream/v1.0.1)" "$upstream_release_tag"

# A mirror branch that is not an ancestor of upstream's stops the run.
git -C "$work/upstream-src" tag -f -a -m "v1.0.1" v1.0.1 "$upstream_release" >/dev/null
git -C "$work/upstream-src" push -q -f "$work/upstream.git" refs/tags/v1.0.1
git -C "$work/fork-src" push -q -f "$work/origin.git" giantswarm:refs/heads/main
mirror edited
expect_eq "edited mirror branch: the mirror stops" "$status" 1
expect_in "edited mirror branch: names the branch" "$out" "origin/main is not an ancestor of upstream/main"

if ((failures)); then
  echo "$failures failure(s)" >&2
  exit 1
fi
