#!/usr/bin/env bash
# Build, publish, pin, and sync a versioned rootfs with one command.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "${repo_root}/iximiuz/versions.sh"
manifest="${repo_root}/iximiuz/manifest.yaml"

usage() {
  cat <<'EOF'
Usage: bash iximiuz/publish-rootfs-image.sh [new-image-tag]
       bash iximiuz/publish-rootfs-image.sh --sync-remote

The first run publishes v1. Later runs increment the last published vN tag,
pin the manifest to the pushed digest, and create or update the playground.
Pass a tag to choose a specific new version. --sync-remote retries the sync.
EOF
}

manifest_source() {
  awk '$1 == "-" && $2 == "source:" { print $3; exit }' "${manifest}"
}

sync_remote() {
  local name created remote_manifest lookup_output anonymous_config source_ref
  name="$(awk '$1 == "name:" { print $2; exit }' "${manifest}")"
  [[ -n "${name}" ]] || { echo "error: playground name is missing." >&2; return 1; }
  source_ref="$(manifest_source)"
  [[ "${source_ref}" == "oci://${ROOTFS_IMAGE_REPO}@sha256:"* ]] || { echo "error: manifest has no pinned rootfs digest." >&2; return 1; }

  anonymous_config="$(mktemp -d)"
  if ! docker --config "${anonymous_config}" buildx imagetools inspect "${source_ref#oci://}" >/dev/null 2>&1; then
    rm -rf "${anonymous_config}"
    echo "error: the rootfs cannot be pulled anonymously. Make its GHCR package public before syncing." >&2
    return 1
  fi
  rm -rf "${anonymous_config}"

  if lookup_output="$(labctl playground manifest "${name}" 2>&1)"; then
    labctl playground update "${name}" --file "${manifest}"
  elif [[ "${lookup_output}" == *"not found"* ]]; then
    created="$(labctl playground create --base docker --file "${manifest}" --quiet "${name}")"
    [[ -n "${created}" ]] || { echo "error: labctl returned no playground name." >&2; return 1; }
    sed -i -E "s/^name: .*/name: ${created}/" "${manifest}"
    name="${created}"
    echo "Created ${name}"
  else
    echo "error: could not look up ${name}: ${lookup_output}" >&2
    return 1
  fi

  remote_manifest="$(labctl playground manifest "${name}")"
  if [[ "${remote_manifest}" != *"source: $(manifest_source)"* ]]; then
    echo "error: remote manifest does not have the expected rootfs source." >&2
    return 1
  fi
  echo "Synchronized ${name}"
}

if [[ "${1:-}" == "--help" || "${1:-}" == "-h" ]]; then
  usage
  exit 0
fi
if [[ "${1:-}" == "--sync-remote" && $# -eq 1 ]]; then
  sync_remote
  exit 0
fi
if [[ $# -gt 1 || "${1:-}" == -* ]]; then
  usage >&2
  exit 1
fi

current_source="$(manifest_source)"
if [[ $# -eq 1 ]]; then
  next_tag="$1"
elif [[ "${current_source}" == "oci://${ROOTFS_IMAGE_REPO}:${ROOTFS_IMAGE_TAG}" ]]; then
  # The checked-in v1 reference is a staging value until the first push.
  next_tag="${ROOTFS_IMAGE_TAG}"
elif [[ "${current_source}" == "oci://${ROOTFS_IMAGE_REPO}@sha256:"* ]]; then
  if [[ ! "${ROOTFS_IMAGE_TAG}" =~ ^v([0-9]+)$ ]]; then
    echo "error: cannot increment '${ROOTFS_IMAGE_TAG}'; pass a tag explicitly." >&2
    exit 1
  fi
  next_tag="v$((10#${BASH_REMATCH[1]} + 1))"
else
  echo "error: unexpected manifest rootfs source '${current_source}'." >&2
  exit 1
fi

if [[ ! "${next_tag}" =~ ^v[1-9][0-9]*$ ]]; then
  echo "error: expected a vN image tag, got '${next_tag}'." >&2
  exit 1
fi
if [[ "${current_source}" == "oci://${ROOTFS_IMAGE_REPO}@sha256:"* && "${next_tag}" == "${ROOTFS_IMAGE_TAG}" ]]; then
  echo "error: '${next_tag}' is already the published tag." >&2
  exit 1
fi

image="${ROOTFS_IMAGE_REPO}:${next_tag}"
if inspect_output="$(docker buildx imagetools inspect "${image}" 2>&1)"; then
  echo "error: ${image} already exists; choose a new tag." >&2
  exit 1
elif [[ ! "${inspect_output}" =~ (not[[:space:]]found|manifest[[:space:]]unknown|name[[:space:]]unknown) ]]; then
  echo "error: could not check whether ${image} exists: ${inspect_output}" >&2
  exit 1
fi

echo "Publishing ${image}..."
IMAGE_TAG="${next_tag}" bash "${repo_root}/iximiuz/build-rootfs-image.sh"
docker push "${image}"
digest="$(docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "${image}" | awk -v repo="${ROOTFS_IMAGE_REPO}@" 'index($0, repo) == 1 { print; exit }')"
[[ "${digest}" =~ ^${ROOTFS_IMAGE_REPO}@sha256:[0-9a-f]{64}$ ]] || { echo "error: pushed image digest not found." >&2; exit 1; }
docker buildx imagetools inspect "${digest}" >/dev/null
echo "Published ${digest}"

sed -i -E "s/^readonly ROOTFS_IMAGE_TAG=\"[^\"]*\"/readonly ROOTFS_IMAGE_TAG=\"${next_tag}\"/" "${repo_root}/iximiuz/versions.sh"
sed -i -E "s#^([[:space:]]*- source: )oci://[^[:space:]]+#\1oci://${digest}#" "${manifest}"
[[ "$(manifest_source)" == "oci://${digest}" ]] || { echo "error: manifest digest update failed." >&2; exit 1; }

if ! sync_remote; then
  echo "Image published; retry playground sync with: bash iximiuz/publish-rootfs-image.sh --sync-remote" >&2
  exit 1
fi
echo "Published ${image} and synchronized the playground."
