#!/usr/bin/env bash
set -euo pipefail

VERSION="v0.0.55-pre49"
TARGET_DIR="${1:-/opt/ac-server}"
URL="https://github.com/compujuckel/AssettoServer/releases/download/${VERSION}/assetto-server-linux-arm64.tar.gz"

echo "Downloading AssettoServer ${VERSION} (linux-arm64) into ${TARGET_DIR}..."
mkdir -p "${TARGET_DIR}" "${TARGET_DIR}/cfg" "${TARGET_DIR}/results" "${TARGET_DIR}/logs/session" "${TARGET_DIR}/logs/error"

TMP_TGZ="$(mktemp /tmp/assettoserver-XXXXXX.tar.gz)"
trap 'rm -f "${TMP_TGZ}"' EXIT

curl -fL "${URL}" -o "${TMP_TGZ}"
tar -xzf "${TMP_TGZ}" -C "${TARGET_DIR}"
chmod +x "${TARGET_DIR}/AssettoServer"

echo "Done. Installed AssettoServer ${VERSION} to ${TARGET_DIR}."
echo "Next: copy your AC content/ and system/ folders and configure cfg/server_cfg.ini."
