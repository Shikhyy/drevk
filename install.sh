#!/bin/sh
# DREVK installer for macOS and Linux.
#
#   curl -fsSL https://raw.githubusercontent.com/Shikhyy/drevk/main/install.sh | sh
#
# Environment overrides:
#   DREVK_VERSION      Release tag to install (default: latest stable, e.g. v0.1.0)
#   DREVK_INSTALL_DIR  Install directory (default: $HOME/.local/bin)
#
# Installs the drevk and mcp-gateway binaries only. No sudo, no telemetry,
# no credentials, no PATH modification. Re-running upgrades in place.
set -eu

REPO="Shikhyy/drevk"
API="https://api.github.com/repos/${REPO}/releases"
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "$OS" in
  darwin) ;;
  linux)  ;;
  *) echo "drevk: unsupported operating system: $OS" >&2; exit 1 ;;
esac
case "$ARCH" in
  x86_64|amd64)  ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "drevk: unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

VERSION="${DREVK_VERSION:-}"
INSTALL_DIR="${DREVK_INSTALL_DIR:-$HOME/.local/bin}"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/drevk-install.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT INT TERM

json_get() {
  # Minimal JSON string extraction for flat "key": "value" fields.
  sed -n "s/.*\"$1\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\".*/\1/p" | head -n1
}

if [ -z "$VERSION" ]; then
  echo "drevk: resolving latest stable release..." >&2
  TAG="$(curl -fsSL "$API/latest" | json_get tag_name)"
  if [ -z "$TAG" ]; then
    echo "drevk: could not determine latest release; set DREVK_VERSION explicitly" >&2
    exit 1
  fi
  VERSION="$TAG"
else
  case "$VERSION" in v*) ;; *) VERSION="v$VERSION" ;; esac
fi

echo "drevk: installing ${VERSION} (${OS}/${ARCH})" >&2

TARBALL="drevk_${VERSION}_${OS}_${ARCH}.tar.gz"
BASE="https://github.com/${REPO}/releases/download/${VERSION}"

curl -fsSL -o "$WORK/$TARBALL" "$BASE/$TARBALL" || {
  echo "drevk: release asset not found: $TARBALL" >&2
  echo "       available assets: https://github.com/${REPO}/releases/tag/${VERSION}" >&2
  exit 1
}
curl -fsSL -o "$WORK/checksums.txt" "$BASE/checksums.txt" || {
  echo "drevk: checksums.txt not found for ${VERSION}" >&2
  exit 1
}

# Verify the archive checksum before touching its contents.
EXPECTED="$(awk -v f="$TARBALL" '$2 == f {print $1}' "$WORK/checksums.txt")"
if [ -z "$EXPECTED" ]; then
  echo "drevk: no checksum entry for $TARBALL in checksums.txt" >&2
  exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL="$(sha256sum "$WORK/$TARBALL" | awk '{print $1}')"
else
  ACTUAL="$(shasum -a 256 "$WORK/$TARBALL" | awk '{print $1}')"
fi
if [ "$EXPECTED" != "$ACTUAL" ]; then
  echo "drevk: checksum mismatch for $TARBALL" >&2
  echo "  expected: $EXPECTED" >&2
  echo "  actual:   $ACTUAL" >&2
  exit 1
fi
echo "drevk: checksum verified ($ACTUAL)" >&2

# Validate archive member paths before extraction: single top-level
# directory, no absolute paths, no parent traversal.
MEMBERS="$(tar -tzf "$WORK/$TARBALL")"
if printf '%s\n' "$MEMBERS" | grep -Eq '(^/|(^|/)\.\./)'; then
  echo "drevk: archive contains unsafe paths; refusing to extract" >&2
  exit 1
fi
PREFIX="$(printf '%s\n' "$MEMBERS" | head -n1 | cut -d/ -f1)"
if [ -z "$PREFIX" ] || printf '%s\n' "$MEMBERS" | grep -Ev "^${PREFIX}/" | grep -q .; then
  echo "drevk: archive layout unexpected; refusing to extract" >&2
  exit 1
fi

mkdir -p "$WORK/extract"
tar -xzf "$WORK/$TARBALL" -C "$WORK/extract"

for bin in drevk mcp-gateway; do
  SRC="$WORK/extract/$PREFIX/$bin"
  if [ ! -f "$SRC" ]; then
    echo "drevk: archive is missing $bin" >&2
    exit 1
  fi
  chmod 0755 "$SRC"
done

mkdir -p "$INSTALL_DIR"
for bin in drevk mcp-gateway; do
  # Atomic install: write to a temp file in the destination, then rename.
  TMPBIN="$INSTALL_DIR/.$bin.tmp.$$"
  cp "$WORK/extract/$PREFIX/$bin" "$TMPBIN"
  chmod 0755 "$TMPBIN"
  mv -f "$TMPBIN" "$INSTALL_DIR/$bin"
done

INSTALLED_VERSION="$("$INSTALL_DIR/drevk" version 2>/dev/null | awk '{print $2}')"
echo "drevk: installed ${INSTALLED_VERSION:-$VERSION} to $INSTALL_DIR" >&2

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    echo "drevk: note: $INSTALL_DIR is not on your PATH." >&2
    echo "       add it with: export PATH=\"$INSTALL_DIR:\$PATH\"" >&2
    ;;
esac

echo ""
echo "DREVK ${INSTALLED_VERSION:-$VERSION} installed."
echo "Try it:"
echo "  drevk version"
echo "  drevk list"
echo "  drevk init"
echo "  drevk rehearse --case s1-c1-benign"
echo ""
echo "Verify release integrity: see docs/INSTALL.md (checksums + cosign)."
