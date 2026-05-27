#!/usr/bin/env bash
# kai — internal installer.
#
# Quick install (latest):
#   curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/install.sh | bash
#
# Pin a version:
#   curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/install.sh | KAI_VERSION=v0.3.1 bash
#
# Pick install dir:
#   curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/install.sh | KAI_INSTALL_DIR=$HOME/bin bash

set -euo pipefail

CDN_BASE="${KAI_CDN_BASE:-https://test-cdn-frontend.ksher.cn/tools/kai}"
VERSION="${KAI_VERSION:-}"
INSTALL_DIR="${KAI_INSTALL_DIR:-}"

err() { echo "kai: $*" >&2; exit 1; }

case "$(uname -s)" in
  Darwin) OS=darwin ;;
  Linux)  OS=linux ;;
  *) err "unsupported OS $(uname -s)" ;;
esac

case "$(uname -m)" in
  x86_64|amd64)  ARCH=amd64 ;;
  arm64|aarch64) ARCH=arm64 ;;
  *) err "unsupported arch $(uname -m)" ;;
esac

if [[ -z "$VERSION" ]]; then
  VERSION=$(curl -fsSL "$CDN_BASE/latest/VERSION" | tr -d '[:space:]') \
    || err "could not read $CDN_BASE/latest/VERSION"
  [[ -n "$VERSION" ]] || err "VERSION file is empty"
fi
[[ "$VERSION" == v* ]] || VERSION="v$VERSION"

if [[ -z "$INSTALL_DIR" ]]; then
  if [[ -w /usr/local/bin ]]; then
    INSTALL_DIR=/usr/local/bin
  else
    INSTALL_DIR="$HOME/.local/bin"
    mkdir -p "$INSTALL_DIR"
  fi
fi

TARBALL="kai_${OS}_${ARCH}.tar.gz"
URL="$CDN_BASE/$VERSION/$TARBALL"
CHECKSUM_URL="$CDN_BASE/$VERSION/checksums.txt"

echo "kai: installing $VERSION ($OS/$ARCH) -> $INSTALL_DIR"

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

curl -fsSL "$URL"          -o "$TMP/$TARBALL"      || err "download failed: $URL"
curl -fsSL "$CHECKSUM_URL" -o "$TMP/checksums.txt" || err "download failed: $CHECKSUM_URL"

EXPECTED=$(awk -v f="$TARBALL" '$2==f {print $1}' "$TMP/checksums.txt")
[[ -n "$EXPECTED" ]] || err "$TARBALL not listed in checksums.txt"

if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL=$(sha256sum "$TMP/$TARBALL" | awk '{print $1}')
else
  ACTUAL=$(shasum -a 256 "$TMP/$TARBALL" | awk '{print $1}')
fi
[[ "$EXPECTED" == "$ACTUAL" ]] || err "checksum mismatch (expected $EXPECTED, got $ACTUAL)"

tar -xzf "$TMP/$TARBALL" -C "$TMP"
install -m 0755 "$TMP/kai" "$INSTALL_DIR/kai"

if [[ "$OS" == "darwin" ]]; then
  xattr -d com.apple.quarantine "$INSTALL_DIR/kai" 2>/dev/null || true
fi

echo "kai: installed -> $INSTALL_DIR/kai"
"$INSTALL_DIR/kai" version 2>/dev/null || true

case ":$PATH:" in
  *:"$INSTALL_DIR":*) ;;
  *)
    echo
    echo "kai: $INSTALL_DIR is not on your PATH."
    echo "     Add to your shell rc:  export PATH=\"$INSTALL_DIR:\$PATH\""
    ;;
esac
