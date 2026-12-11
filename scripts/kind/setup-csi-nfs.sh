#!/usr/bin/env bash

# Install read-write-many storage for Agent Substrate's existing volumes into an
# existing Kind cluster that runs Substrate: an in-cluster NFS server, the NFS
# CSI driver nfs.csi.k8s.io with its node plugin propagating mounts into
# Substrate's /var/lib/ate, the StorageClass csi-nfs-sc, and the driver's
# CSIDriverConfig. It runs the Kind setup of the Substrate module go.mod pins,
# so the driver is wired the way that Substrate expects. The workspace fixture
# of the e2e suite claims its shared volume from csi-nfs-sc. The host kernel
# must provide nfsd and nfs (on a GitHub runner: sudo modprobe nfs nfsd).
set -o errexit -o nounset -o pipefail

KIND_CLUSTER_NAME=${KIND_CLUSTER_NAME:-kagent}
export KUBECTL_CONTEXT="kind-${KIND_CLUSTER_NAME}"
kubectl() { command kubectl --context "$KUBECTL_CONTEXT" "$@"; }
export -f kubectl

root=$(git rev-parse --show-toplevel)
module=$(cd "$root/go" && go mod download -json go.ate.dev/substrate | jq -r .Dir)

# The setup finds its manifests from its git work tree; the module cache is
# read-only and is not one.
checkout=$(mktemp -d "${TMPDIR:-/var/tmp}/kagent-nfs.XXXXXX")
trap 'rm -rf "$checkout"' EXIT
cp -R "$module" "$checkout/substrate"
chmod -R u+w "$checkout/substrate"
git -C "$checkout/substrate" init --quiet
(cd "$checkout/substrate" && bash hack/setup-csi-nfs-kind.sh)
