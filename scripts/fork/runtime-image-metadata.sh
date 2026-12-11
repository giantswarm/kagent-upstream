#!/usr/bin/env bash
set -euo pipefail

repository=${1:?image repository required}
version=${2:?release version required}
metadata_dir=${3:?metadata directory required}

mkdir -p "$metadata_dir"
for image in golang-adk claude-harness codex-harness; do
  oras manifest fetch --descriptor "$repository/$image:$version" |
    jq -e 'select(.mediaType == "application/vnd.oci.image.index.v1+json" or
                  .mediaType == "application/vnd.docker.distribution.manifest.list.v2+json")
      | {"containerimage.digest": (.digest | select(test("^sha256:[0-9a-f]{64}$")))}' > "$metadata_dir/$image.json"
done
