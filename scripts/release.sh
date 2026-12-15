#!/usr/bin/env bash
# release.sh — package endy release archives and SHA256SUMS.txt
# Usage: ./scripts/release.sh [--publish]
set -euo pipefail

cd "$(dirname "$0")/.."

TOOL="endy"
VERSION="$(grep -m1 'var version =' cmd/endy/main.go | sed -E 's/.*"([^"]+)".*/\1/' | sed 's/-dev//')"
DIST="dist"
ARCHIVES_DIR="$DIST/archives"

# ── Build binaries ──
./scripts/build.sh

rm -rf "$ARCHIVES_DIR"
mkdir -p "$ARCHIVES_DIR"

# ── Package archives ──
for f in "$DIST"/$TOOL-$VERSION-*; do
  [ -f "$f" ] || continue
  base="$(basename "$f")"
  ext=""
  if [[ "$base" == *.exe ]]; then
    base="${base%.exe}"
    ext=".exe"
  fi
  stage="$DIST/stage-$base"
  rm -rf "$stage"
  mkdir -p "$stage"
  cp "$f" "$stage/$TOOL$ext"
  [ -f "README.md" ] && cp "README.md" "$stage/"
  [ -f "LICENSE" ] && cp "LICENSE" "$stage/"

  if [[ "$base" == *windows* ]]; then
    (cd "$stage" && zip -qr "$PWD/../../$ARCHIVES_DIR/$base.zip" .)
  else
    (cd "$stage" && tar -czf "$PWD/../../$ARCHIVES_DIR/$base.tar.gz" .)
  fi
  rm -rf "$stage"
  echo "Packaged $base"
done

# ── Checksums ──
(cd "$ARCHIVES_DIR" && (shasum -a 256 *.zip *.tar.gz > SHA256SUMS.txt 2>/dev/null || sha256sum *.zip *.tar.gz > SHA256SUMS.txt))
echo "── Checksums generated in $ARCHIVES_DIR/SHA256SUMS.txt ──"

# ── Optional GitHub release publish ──
if [ "${1:-}" = "--publish" ]; then
  tag="v$VERSION"
  echo "Publishing release $tag to GitHub..."
  gh release create "$tag" \
    "$ARCHIVES_DIR"/* \
    --title "endoTools $VERSION" \
    --notes "Release of endoTools $VERSION — the SMIT of the Daneyand toolbox.

*From the minds of IBM Bob & Daneyand*"
fi

echo "── Release packaging complete ──"
