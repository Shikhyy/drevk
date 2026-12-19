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
#
# Security notes:
#   - DREVK_VERSION is validated as a strict semver tag before it is used
#     in any URL.
#   - The archive checksum is verified BEFORE extraction; a mismatch aborts.
#   - Archive members are rejected if they contain absolute paths, parent
#     traversal, or non-regular entries (symlinks, hardlinks, devices).
#   - Both binaries are staged and validated before either replaces an
#     existing installation, so a failed install preserves the old version.
#   - checksums.txt proves byte-integrity only. If cosign is installed, the
#     published Sigstore bundle is also verified for publisher provenance;
#     otherwise verification instructions are printed. Checksum match alone
#     does NOT authenticate the publisher.
set -eu

REPO="Shikhyy/drevk"
# DREVK_API_BASE / DREVK_DOWNLOAD_BASE exist for installer testing against a
# local fixture server; production use leaves them unset.
API="${DREVK_API_BASE:-https://api.github.com/repos/${REPO}/releases}"
DOWNLOAD_BASE="${DREVK_DOWNLOAD_BASE:-https://github.com/${REPO}/releases/download}"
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

# Strict release-tag validation: optional v prefix, semver core, optional
# prerelease/build suffix of safe characters only. Anything else is refused
# before it can reach a URL.
valid_tag() {
  printf '%s' "$1" | grep -Eq '^v?[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$'
}

if [ -z "$VERSION" ]; then
  echo "drevk: resolving latest stable release..." >&2
  TAG="$(curl -fsSL "$API/latest" | json_get tag_name)"
  if [ -z "$TAG" ] || ! valid_tag "$TAG"; then
    echo "drevk: could not determine a valid latest release tag; set DREVK_VERSION explicitly" >&2
    exit 1
  fi
  VERSION="$TAG"
else
  case "$VERSION" in v*) ;; *) VERSION="v$VERSION" ;; esac
  if ! valid_tag "$VERSION"; then
    echo "drevk: invalid DREVK_VERSION: refusing to use it in download URLs" >&2
    exit 1
  fi
fi

echo "drevk: installing ${VERSION} (${OS}/${ARCH})" >&2

# GoReleaser strips the leading "v" from tag names in artifact filenames:
# tag v0.1.0 produces drevk_0.1.0_<os>_<arch>.tar.gz.
ASSET_VERSION="${VERSION#v}"
TARBALL="drevk_${ASSET_VERSION}_${OS}_${ARCH}.tar.gz"
BASE="${DOWNLOAD_BASE}/${VERSION}"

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
  echo "drevk: refusing to install. checksums.txt proves byte-integrity;" >&2
  echo "       a mismatch means the download is not what the release produced." >&2
  exit 1
fi
echo "drevk: checksum verified ($ACTUAL)" >&2

# Publisher-provenance check. checksums.txt alone authenticates integrity,
# NOT the publisher. When cosign is available we verify the published
# Sigstore bundle against the EXACT expected keyless identity — the release
# workflow ref at this tag — and the GitHub Actions OIDC issuer. A valid
# signature from any other identity is rejected; a verification failure
# aborts the install. Only a missing bundle degrades to a warning.
EXPECTED_IDENTITY="https://github.com/${REPO}/.github/workflows/release.yml@refs/tags/${VERSION}"
EXPECTED_ISSUER="https://token.actions.githubusercontent.com"
if command -v cosign >/dev/null 2>&1; then
  if curl -fsSL -o "$WORK/checksums.txt.sigstore.json" "$BASE/checksums.txt.sigstore.json" 2>/dev/null; then
    if cosign verify-blob \
        --bundle "$WORK/checksums.txt.sigstore.json" \
        --certificate-identity "$EXPECTED_IDENTITY" \
        --certificate-oidc-issuer "$EXPECTED_ISSUER" \
        "$WORK/checksums.txt" >/dev/null 2>&1; then
      echo "drevk: cosign provenance verified for checksums.txt" >&2
      echo "       identity: $EXPECTED_IDENTITY" >&2
    else
      echo "drevk: cosign verification FAILED for checksums.txt" >&2
      echo "       (signature, identity or issuer mismatch)" >&2
      echo "       refusing to install without verified provenance" >&2
      exit 1
    fi
  else
    echo "drevk: warning: signature bundle not published for ${VERSION};" >&2
    echo "       install proceeds on checksum integrity only (not publisher auth)" >&2
  fi
else
  echo "drevk: note: cosign not found — checksum verified (integrity only)." >&2
  echo "       To verify publisher provenance after install:" >&2
  echo "         cosign verify-blob --bundle checksums.txt.sigstore.json \\" >&2
  echo "           --certificate-identity \"$EXPECTED_IDENTITY\" \\" >&2
  echo "           --certificate-oidc-issuer \"$EXPECTED_ISSUER\" checksums.txt" >&2
fi

# Validate archive member types and paths before extraction. Rejects
# absolute paths, parent traversal, and any non-regular entry (symlinks,
# hardlinks, devices, fifos).
TYPES="$(tar -tvzf "$WORK/$TARBALL" | awk '{print substr($1,1,1)}')"
if printf '%s\n' "$TYPES" | grep -Ev '^[-d]$' | grep -q .; then
  echo "drevk: archive contains non-regular entries (links/devices); refusing to extract" >&2
  exit 1
fi
MEMBERS="$(tar -tzf "$WORK/$TARBALL")"
if printf '%s\n' "$MEMBERS" | grep -Eq '(^/|(^|/)\.\./)'; then
  echo "drevk: archive contains unsafe paths; refusing to extract" >&2
  exit 1
fi
PREFIX="$(printf '%s\n' "$MEMBERS" | head -n1 | cut -d/ -f1)"
if [ -z "$PREFIX" ] || printf '%s\n' "$MEMBERS" | grep -Ev "^${PREFIX}(/|$)" | grep -q .; then
  echo "drevk: archive layout unexpected; refusing to extract" >&2
  exit 1
fi

mkdir -p "$WORK/extract"
tar -xzf "$WORK/$TARBALL" -C "$WORK/extract"

# Stage BOTH binaries before touching the install directory, so a partial
# failure preserves the previous installation.
STAGE="$WORK/stage"
mkdir -p "$STAGE"
for bin in drevk mcp-gateway; do
  SRC="$WORK/extract/$PREFIX/$bin"
  if [ ! -f "$SRC" ]; then
    echo "drevk: archive is missing $bin" >&2
    exit 1
  fi
  cp "$SRC" "$STAGE/$bin"
  chmod 0755 "$STAGE/$bin"
done

mkdir -p "$INSTALL_DIR"
for bin in drevk mcp-gateway; do
  # Atomic install per binary: write temp file in destination, then rename.
  TMPBIN="$INSTALL_DIR/.$bin.tmp.$$"
  cp "$STAGE/$bin" "$TMPBIN"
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
echo "Release integrity is checksum-verified; publisher provenance is verified"
echo "via cosign/attestations when available — see docs/INSTALL.md."
