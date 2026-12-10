#!/bin/sh
# aidx installer — downloads the latest release binary for your OS/arch.
#
#   curl -fsSL https://aidx.erk.im/install.sh | sh
#
# Env overrides:
#   AIDX_INSTALL_DIR   install location (default: $HOME/.local/bin)
#   AIDX_VERSION       specific version tag, e.g. v0.1.0 (default: latest)
# POSIX sh only: the documented one-liner pipes this into `sh` (dash on Debian/Ubuntu).
set -eu

REPO="eureka-corp/aidx-cli"
INSTALL_DIR="${AIDX_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${AIDX_VERSION:-latest}"

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in
  x86_64 | amd64) ARCH="amd64" ;;
  aarch64 | arm64) ARCH="arm64" ;;
  *) echo "Error: unsupported architecture: $ARCH" >&2; exit 1 ;;
esac
case "$OS" in
  darwin | linux) ;;
  *) echo "Error: unsupported OS: $OS (use the Windows zip from Releases)" >&2; exit 1 ;;
esac

for dep in curl tar; do
  command -v "$dep" >/dev/null 2>&1 || { echo "Error: '$dep' is required." >&2; exit 1; }
done

# Resolve the release tag.
if [ "$VERSION" = "latest" ]; then
  # sed reads the whole response; an early-exit grep makes curl print error 23.
  TAG=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
    | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n 1)
  [ -n "$TAG" ] || { echo "Error: could not resolve latest release." >&2; exit 1; }
else
  TAG="$VERSION"
fi

# goreleaser archive name: aidx_<version-without-v>_<os>_<arch>.tar.gz
ASSET="aidx_${TAG#v}_${OS}_${ARCH}.tar.gz"
URL="https://github.com/${REPO}/releases/download/${TAG}/${ASSET}"

echo "Downloading aidx ${TAG} for ${OS}/${ARCH}..."
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

curl -fsSL "$URL" -o "$TMP/$ASSET" || { echo "Error: download failed: $URL" >&2; exit 1; }
tar xzf "$TMP/$ASSET" -C "$TMP"

mkdir -p "$INSTALL_DIR"
mv "$TMP/aidx" "$INSTALL_DIR/aidx"
chmod +x "$INSTALL_DIR/aidx"

if "$INSTALL_DIR/aidx" version >/dev/null 2>&1; then
  echo "✔ aidx installed to $INSTALL_DIR/aidx"
  "$INSTALL_DIR/aidx" version
else
  echo "Warning: binary installed but 'aidx version' failed" >&2
fi

if ! echo "$PATH" | tr ':' '\n' | grep -q "^${INSTALL_DIR}$"; then
  echo ""
  echo "Add to your shell RC:  export PATH=\"$INSTALL_DIR:\$PATH\""
fi
