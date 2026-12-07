#!/usr/bin/env bash
set -euo pipefail
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "${repo_root}/iximiuz/versions.sh"
bash "${repo_root}/iximiuz/build-rootfs-image.sh"
image="${ROOTFS_IMAGE_REPO}:${ROOTFS_IMAGE_TAG}"
docker push "${image}"
digest="$(docker image inspect --format '{{index .RepoDigests 0}}' "${image}")"
test -n "${digest}"
echo "Published ${digest}"
echo "Update iximiuz/manifest.yaml source to oci://${digest}, then sync the playground."
