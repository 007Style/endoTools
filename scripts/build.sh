#!/usr/bin/env bash
# build.sh — cross-compile endy for macOS / Linux / Windows
# Usage: ./scripts/build.sh [--local]
set -euo pipefail

cd "$(dirname "$0")/.."

TOOL="endy"
VERSION="$(grep -m1 'var version =' cmd/endy/main.go | sed -E 's/.*"([^"]+)".*/\1/' | sed 's/-dev//')"
DIST="dist"

# ── Targets ──
TARGETS="darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64"
if [ "${1:-}" = "--local" ]; then
  TARGETS="$(go env GOOS)/$(go env GOARCH)"
fi

rm -rf "$DIST"
mkdir -p "$DIST"

# ── Build ──
for t in $TARGETS; do
  os="${t%/*}"
  arch="${t#*/}"
  ext=""
  [ "$os" = windows ] && ext=".exe"
  name="$TOOL-$VERSION-$os-$arch"
  out="$DIST/$name$ext"
  echo "Building $name..."
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$out" ./cmd/endy
done

echo "── Done: $DIST ──"
