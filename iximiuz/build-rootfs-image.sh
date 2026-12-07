#!/usr/bin/env bash
set -euo pipefail
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "${repo_root}/iximiuz/versions.sh"
image="${ROOTFS_IMAGE_REPO}:${IMAGE_TAG:-${ROOTFS_IMAGE_TAG}}"
context="$(mktemp -d)"
trap 'rm -rf "${context}"' EXIT
mkdir -p "${context}/victoria-guide"
tar -C "${repo_root}" --exclude=.git --exclude=node_modules --exclude=web/dist --exclude=.playwright-cli -cf - . | tar -C "${context}/victoria-guide" -xf -
docker compose -f "${context}/victoria-guide/compose.yaml" --project-directory "${context}/victoria-guide" build
docker pull "victoriametrics/victoria-metrics@${VM_DIGEST}"
docker pull "victoriametrics/vmagent@${VMAGENT_DIGEST}"
docker tag "victoriametrics/victoria-metrics@${VM_DIGEST}" victoriametrics/victoria-metrics:v1.157.0
docker tag "victoriametrics/vmagent@${VMAGENT_DIGEST}" victoriametrics/vmagent:v1.157.0
docker save -o "${context}/images.tar" victoria-guide-gateway:local victoria-guide-controller:local victoriametrics/victoria-metrics:v1.157.0 victoriametrics/vmagent:v1.157.0
cp "${repo_root}/iximiuz/Dockerfile" "${context}/Dockerfile"
docker build --build-arg ROOTFS_RELEASE="${IXIMIUZ_ROOTFS_RELEASE}" -t "${image}" "${context}"
echo "Built ${image}"
