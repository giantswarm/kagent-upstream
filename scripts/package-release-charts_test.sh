#!/usr/bin/env bash
set -Eeuo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
check="fixture setup"
trap 'echo "FAIL: $check (line $LINENO)" >&2; if [[ -f "$scratch/command.log" ]]; then cat "$scratch/command.log" >&2; fi' ERR

source_dir="$scratch/chart sources"
metadata_dir="$scratch/metadata"
output_dir="$scratch/release charts"
version=1.0.0-alpha9
digest="sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
config_digest="sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
mkdir -p "$source_dir/kagent/templates" "$source_dir/kagent/files" "$metadata_dir" "$output_dir"

# Use the real controller templates in dependency-free charts. The test invokes
# the same packaging target as CI without fetching charts or image manifests.
for chart in kagent kagent-crds; do
  mkdir -p "$source_dir/$chart"
  printf 'apiVersion: v2\nname: %s\nversion: ${VERSION}\n' "${chart##*/}" > "$source_dir/$chart/Chart-template.yaml"
done
cp "$root/helm/kagent/values.yaml" "$source_dir/kagent/values.yaml"
cp "$root/helm/kagent/templates/"*.tpl "$root/helm/kagent/templates/"{controller-configmap,runtime-images-configmap,harnesses}.yaml "$source_dir/kagent/templates/"
printf 'stale catalog\n' > "$source_dir/kagent/files/builtin-harness-images.json"
cp -R "$source_dir" "$scratch/source-before"
for image in golang-adk claude-harness codex-harness; do
  jq -n --arg digest "$digest" --arg config "$config_digest" \
    '{"containerimage.digest": $digest, "containerimage.config.digest": $config}' > "$metadata_dir/$image.json"
done

release() {
  make --no-print-directory -C "$root" VERSION="$version" AWK=awk \
    HELM_SOURCE_DIR="$source_dir" HELM_DIST_FOLDER="$output_dir" \
    RUNTIME_IMAGE_METADATA_DIR="$metadata_dir" "$@" > "$scratch/command.log" 2>&1
}

render_images() {
  local archive="$1"
  shift
  helm --kubeconfig /dev/null template release "$archive" --show-only templates/controller-configmap.yaml "$@" > "$scratch/rendered.yaml"
  yq -o=json '.data["controller.yaml"] | from_yaml | .harnessImages' \
    "$scratch/rendered.yaml" > "$scratch/rendered.json"
}

expect_failure() {
  local expected="$1"
  shift
  if release "$@"; then
    echo 'Expected release packaging to fail' >&2
    return 1
  fi
  [[ "$(< "$scratch/command.log")" == *"$expected"* ]]
  diff -r "$scratch/previous-release" "$output_dir"
}

check="release defaults replace a stale source catalog"
release helm-release
archive="$output_dir/kagent-$version.tgz"
test -f "$output_dir/kagent-crds-$version.tgz"
render_images "$archive"
jq -e --arg digest "$digest" --arg version "$version" '
  .release == $version and
  .kagent == "ghcr.io/kagent-dev/kagent/golang-adk@" + $digest and
  .claude == "ghcr.io/kagent-dev/kagent/claude-harness@" + $digest and
  .codex == "ghcr.io/kagent-dev/kagent/codex-harness@" + $digest
' "$scratch/rendered.json" >/dev/null
cp "$scratch/rendered.json" "$scratch/defaults.json"
diff -r "$scratch/source-before" "$source_dir"

check="long release versions produce valid chart and version labels"
mkdir "$scratch/long-version"
tar -xzf "$archive" -C "$scratch/long-version"
for prefix in 47 54; do
  long_version="1.0.0-$(printf '%0*d' "$prefix" 0)a-.0+build"
  VERSION="$long_version" yq -i '.version = strenv(VERSION)' "$scratch/long-version/kagent/Chart.yaml"
  helm --kubeconfig /dev/null template release "$scratch/long-version/kagent" --show-only templates/runtime-images-configmap.yaml \
    | yq -o=json '.metadata.labels' \
    | jq -se 'length == 1 and (.[0] | [."helm.sh/chart", ."app.kubernetes.io/version"] | all(length <= 63 and test("^[A-Za-z0-9]([A-Za-z0-9_.-]*[A-Za-z0-9])?$")))' >/dev/null
done

check="override one image"
render_images "$archive" --set-string "config.harnessImages.codex=custom.example/team/codex@$config_digest"
jq -e --slurpfile defaults "$scratch/defaults.json" --arg config "$config_digest" \
  '. == ($defaults[0] + {codex: ("custom.example/team/codex@" + $config)})' "$scratch/rendered.json" >/dev/null

check="mirror defaults and overrides"
render_images "$archive" --set global.imageRegistry=mirror.example/ \
  --set-string "config.harnessImages.codex=custom.example/team/codex@$config_digest"
jq -e --arg digest "$digest" --arg config "$config_digest" --arg version "$version" '
  .release == $version and
  .kagent == "mirror.example/kagent-dev/kagent/golang-adk@" + $digest and
  .claude == "mirror.example/kagent-dev/kagent/claude-harness@" + $digest and
  .codex == "mirror.example/team/codex@" + $config
' "$scratch/rendered.json" >/dev/null

check="named Codex Harness uses the same mirrored release digest as the image cache"
helm --kubeconfig /dev/null template release "$archive" --set global.imageRegistry=mirror.example/ \
  --set-string "config.harnessImages.codex=custom.example/team/codex@$config_digest" \
  --set 'harnesses.additional[0].name=team-codex,harnesses.additional[0].runtime=codex,harnesses.additional[0].snapshotLocation=s3://snapshots/team' \
  > "$scratch/with-codex.yaml"
yq -e 'select(.kind == "Harness" and .metadata.name == "team-codex") | (.spec | has("codex")) and (.spec | has("workload") | not)' \
  "$scratch/with-codex.yaml" >/dev/null
yq -o=json 'select(.kind == "ConfigMap" and (.data | has("substrate-values.yaml"))) | .data["substrate-values.yaml"] | from_yaml | .atelet.imageCache.pinnedImages' \
  "$scratch/with-codex.yaml" | jq -se --slurpfile images "$scratch/rendered.json" \
    '. == [($images[0] | [.kagent, .claude, .codex])]' >/dev/null

check="clear one image"
render_images "$archive" --set-string config.harnessImages.codex=
jq -e --slurpfile defaults "$scratch/defaults.json" \
  '. == ($defaults[0] + {codex: ""})' "$scratch/rendered.json" >/dev/null

check="local registry and version with v prefix"
release helm-release VERSION=v0.0.1-test RUNTIME_IMAGE_REPOSITORY=localhost:5001/kagent
test -f "$output_dir/kagent-crds-v0.0.1-test.tgz"
render_images "$output_dir/kagent-v0.0.1-test.tgz"
jq -e --arg digest "$digest" '
  .release == "v0.0.1-test" and
  .kagent == "localhost:5001/kagent/golang-adk@" + $digest and
  .claude == "localhost:5001/kagent/claude-harness@" + $digest and
  .codex == "localhost:5001/kagent/codex-harness@" + $digest
' "$scratch/rendered.json" >/dev/null
cp -R "$output_dir" "$scratch/previous-release"

for target in helm-release helm-publish; do
  check="$target requires metadata"
  expect_failure 'RUNTIME_IMAGE_METADATA_DIR is required' "$target" RUNTIME_IMAGE_METADATA_DIR=
done

cp "$metadata_dir/codex-harness.json" "$scratch/codex-valid.json"
for invalid in '{}' '{"containerimage.digest":"sha256:bad"}' '{"containerimage.digest":null}' '{broken'; do
  check="invalid metadata: $invalid"
  printf '%s\n' "$invalid" > "$metadata_dir/codex-harness.json"
  expect_failure codex-harness helm-release
done
check="missing metadata file"
mv "$metadata_dir/codex-harness.json" "$scratch/codex-invalid.json"
expect_failure codex-harness helm-release
cp "$scratch/codex-valid.json" "$metadata_dir/codex-harness.json"

check="packaging failure preserves previous archives"
mv "$source_dir/kagent/Chart-template.yaml" "$scratch/Chart-template.yaml"
expect_failure kagent/Chart-template.yaml helm-release
mv "$scratch/Chart-template.yaml" "$source_dir/kagent/Chart-template.yaml"
diff -r "$scratch/source-before" "$source_dir"

# Run the real development Make targets with container-tool fixtures. Docker's
# final Buildx digest and Podman's pushed digest must both reach the installed
# source chart, including when the image names and tags are overridden.
mkdir -p "$scratch/bin"
cat > "$scratch/bin/container-fixture" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
runtime="${0##*/}"
echo "$runtime $*" >> "$CONTAINER_LOG"
command="$1"
shift
if [[ "$runtime" == docker ]]; then
  if [[ "$command" == buildx && "$1" != build ]]; then
    exit 0
  fi
  [[ "$command" == buildx && "$1" == build ]]
  shift
else
  [[ "$command" == build || "$command" == push ]]
fi
metadata=
digestfile=
for arg in "$@"; do
  if [[ "$runtime" == podman && ( "$arg" == --metadata-file || "$arg" == --push ) ]]; then
    echo "Podman received a Buildx-only flag: $arg" >&2
    exit 1
  fi
done
while (($#)); do
  case "$1" in
    --metadata-file) metadata="$2"; shift ;;
    --digestfile) digestfile="$2"; shift ;;
  esac
  shift
done
if [[ "$runtime" == docker ]]; then
  test -n "$metadata"
  jq -n '{"containerimage.digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", "containerimage.config.digest":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}' > "$metadata"
elif [[ "$command" == push ]]; then
  test -n "$digestfile"
  printf '%s\n' 'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc' > "$digestfile"
fi
EOF
chmod +x "$scratch/bin/container-fixture"
for runtime in docker podman; do
  ln -s container-fixture "$scratch/bin/$runtime"
  check="development chart defaults with $runtime"
  export CONTAINER_LOG="$scratch/container.log"
  PATH="$scratch/bin:$PATH" release build-golang-adk build-claude-harness build-codex-harness -o buildx-create BUILD_PROTO_GENERATE= \
    CONTAINER_RUNTIME="$runtime" DOCKER_REGISTRY=localhost:5001 DOCKER_REPO=dev/custom \
    CLAUDE_HARNESS_IMG=other.example/team/claude:dev CODEX_HARNESS_IMAGE_NAME=my-codex
  cp "$CONTAINER_LOG" "$scratch/container-before.log"
  PATH="$scratch/bin:$PATH" release helm-dev \
    CONTAINER_RUNTIME="$runtime" DOCKER_REGISTRY=localhost:5001 DOCKER_REPO=dev/custom \
    CLAUDE_HARNESS_IMG=other.example/team/claude:dev CODEX_HARNESS_IMAGE_NAME=my-codex
  diff "$scratch/container-before.log" "$CONTAINER_LOG"
  for chart in "$source_dir/kagent" "$output_dir/kagent-$version.tgz"; do
    render_images "$chart"
    jq -e --arg version "$version" \
      --arg digest 'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc' '
      .release == $version and
      .kagent == "localhost:5001/dev/custom/golang-adk@" + $digest and
      .claude == "other.example/team/claude@" + $digest and
      .codex == "localhost:5001/dev/custom/my-codex@" + $digest
    ' "$scratch/rendered.json" >/dev/null
  done
done

check="CircleCI packages the three published multi-architecture images"
cat > "$scratch/bin/oras" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
[[ "$1 $2 $3" == "manifest fetch --descriptor" ]]
case "$4" in
  "$FIXTURE_REPO/golang-adk:$FIXTURE_VERSION") char=a ;;
  "$FIXTURE_REPO/claude-harness:$FIXTURE_VERSION") char=b ;;
  "$FIXTURE_REPO/codex-harness:$FIXTURE_VERSION") char=c ;;
  *) exit 1 ;;
esac
jq -n --arg char "$char" --arg mediaType "${FIXTURE_MEDIA_TYPE:-application/vnd.oci.image.index.v1+json}" \
  '{mediaType: $mediaType, digest: ("sha256:" + ($char * 64))}'
EOF
chmod +x "$scratch/bin/oras"
repository=registry.example/team/kagent
if PATH="$scratch/bin:$PATH" FIXTURE_REPO="$repository" FIXTURE_VERSION="$version" \
  FIXTURE_MEDIA_TYPE=application/vnd.oci.image.manifest.v1+json \
  "$root/scripts/fork/runtime-image-metadata.sh" "$repository" "$version" "$metadata_dir"; then
  echo 'Expected single-platform runtime metadata to be rejected' >&2
  exit 1
fi
PATH="$scratch/bin:$PATH" FIXTURE_REPO="$repository" FIXTURE_VERSION="$version" \
  "$root/scripts/fork/runtime-image-metadata.sh" "$repository" "$version" "$metadata_dir"
release helm-release RUNTIME_IMAGE_REPOSITORY="$repository"
render_images "$archive"
jq -e --arg repo "$repository" --arg version "$version" '
  .release == $version and
  .kagent == ($repo + "/golang-adk@sha256:" + ("a" * 64)) and
  .claude == ($repo + "/claude-harness@sha256:" + ("b" * 64)) and
  .codex == ($repo + "/codex-harness@sha256:" + ("c" * 64))
' "$scratch/rendered.json" >/dev/null

check="dry-run chart install does not build images"
PATH="$scratch/bin:$PATH" release -n helm-test-install
[[ ! "$(< "$scratch/command.log")" =~ (docker|podman)\ (build|push) ]]

check="development chart preparation reports missing metadata"
if release helm-dev RUNTIME_IMAGE_METADATA_DIR="$scratch/missing"; then
  exit 1
fi
[[ "$(< "$scratch/command.log")" == *'Run make build'* ]]

echo 'Release and development chart packaging tests passed.'
