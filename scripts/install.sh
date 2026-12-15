#!/usr/bin/env bash
# install.sh — installer for endoTools (endy)
# Usage: curl -fsSL https://raw.githubusercontent.com/007Style/endoTools/main/scripts/install.sh | bash
set -euo pipefail

REPO="007Style/endoTools"
VERSION="1.0.0"
INSTALL_DIR="${ENDOTOOLS_HOME:-$HOME/.endotools}/bin"

# ── Platform Detection ──
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$OS" in
  darwin) OS="darwin" ;;
  linux) OS="linux" ;;
  *)
    echo "endoTools installer: unsupported operating system '$OS'" >&2
    exit 1
    ;;
esac

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *)
    echo "endoTools installer: unsupported architecture '$ARCH'" >&2
    exit 1
    ;;
esac

TARGET="endy-$VERSION-$OS-$ARCH"
TARBALL="$TARGET.tar.gz"
URL="https://github.com/$REPO/releases/download/v$VERSION/$TARBALL"
CHECKSUMS_URL="https://github.com/$REPO/releases/download/v$VERSION/SHA256SUMS.txt"

echo "── Installing endoTools ($VERSION) for $OS/$ARCH ──"

# ── Temp directory ──
TMP_DIR="$(mktemp -d 2>/dev/null || mktemp -d -t 'endotools')"
trap 'rm -rf "$TMP_DIR"' EXIT

# ── Download ──
echo "Downloading $TARBALL..."
if ! curl -fsSL -o "$TMP_DIR/$TARBALL" "$URL"; then
  echo "Failed to download $TARBALL from $URL" >&2
  exit 1
fi

if curl -fsSL -o "$TMP_DIR/SHA256SUMS.txt" "$CHECKSUMS_URL" 2>/dev/null; then
  echo "Verifying checksum..."
  (cd "$TMP_DIR" && grep "$TARBALL" SHA256SUMS.txt | (shasum -a 256 -c 2>/dev/null || sha256sum -c 2>/dev/null)) || {
    echo "Checksum verification failed!" >&2
    exit 1
  }
fi

# ── Extract and Install ──
mkdir -p "$INSTALL_DIR"
tar -xzf "$TMP_DIR/$TARBALL" -C "$TMP_DIR"
cp "$TMP_DIR/endy" "$INSTALL_DIR/endy"
chmod 755 "$INSTALL_DIR/endy"

echo "✔ endy installed to $INSTALL_DIR/endy"

# ── PATH Check ──
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    echo ""
    echo "To add endy to your PATH, add this line to your shell configuration file (~/.zshrc or ~/.bashrc):"
    echo "  export PATH=\"\$PATH:$INSTALL_DIR\""
    ;;
esac

echo ""
echo "Run 'endy' to open the terminal menu, or 'endy --help' for command-line usage."
echo ""
echo "From the minds of IBM Bob & Daneyand"
