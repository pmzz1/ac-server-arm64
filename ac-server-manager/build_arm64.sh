#!/usr/bin/env bash
set -euo pipefail

VERSION="v1.7.9"
TARGET_DIR="${1:-/opt/ac-server-manager}"
BUILD_DIR="$(mktemp -d /tmp/asm-build-XXXXXX)"
trap 'rm -rf "${BUILD_DIR}"' EXIT

echo "Cloning JustaPenguin/assetto-server-manager (${VERSION})..."
git clone --depth 1 --branch "${VERSION}" https://github.com/JustaPenguin/assetto-server-manager.git "${BUILD_DIR}/src"

echo "Step 1/2: Building frontend assets in node:14-bullseye (ARM64)..."
docker run --rm \
  -v "${BUILD_DIR}/src:/src" \
  -w /src/cmd/server-manager/typescript \
  node:14-bullseye \
  bash -c '
    apt-get update -qq && apt-get install -y -qq python2 build-essential >/dev/null
    npm config set python /usr/bin/python2
    npm install --unsafe-perm
    npm run build
  '

echo "Step 2/2: Embedding assets and compiling ARM64 Go binary in golang:1.24-bookworm..."
docker run --rm \
  -v "${BUILD_DIR}/src:/src" \
  -w /src \
  golang:1.24-bookworm \
  bash -c '
    set -e
    mkdir -p /tmp/esc-build && cd /tmp/esc-build
    go mod init escbuild
    go get github.com/mjibson/esc@v0.2.0 golang.org/x/tools@v0.1.12
    go build -o /usr/local/bin/esc github.com/mjibson/esc
    cd /src
    esc -o cmd/server-manager/static_embed.go -pkg main -prefix cmd/server-manager/static cmd/server-manager/static
    esc -o cmd/server-manager/views_embed.go -pkg main -prefix cmd/server-manager/views cmd/server-manager/views
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -buildvcs=false -tags release -ldflags "-X github.com/JustaPenguin/assetto-server-manager.BuildVersion='"${VERSION}"'-arm64" -o /src/server-manager ./cmd/server-manager
  '

mkdir -p "${TARGET_DIR}"
install -m 755 "${BUILD_DIR}/src/server-manager" "${TARGET_DIR}/server-manager"
echo "Done! Installed ARM64 binary to ${TARGET_DIR}/server-manager"
