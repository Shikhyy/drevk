#!/bin/sh
# Installer regression tests for install.sh.
#
# Spins up a local HTTP fixture that mimics the GitHub Releases API and
# download endpoints (via DREVK_API_BASE / DREVK_DOWNLOAD_BASE overrides),
# then exercises install.sh happy-path and failure-injection cases:
#
#   1. clean install of a valid release
#   2. checksum mismatch -> abort, existing install preserved
#   3. archive missing a binary -> abort, existing install preserved
#   4. archive containing a symlink -> abort before extraction
#   5. path-traversal member -> abort before extraction
#   6. invalid DREVK_VERSION -> rejected before any download
#   7. missing signature bundle -> warning, install proceeds (integrity only)
#
# Requires: curl, tar, python3 (fixture server), shasum/sha256sum.
set -u

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/drevk-installer-test.XXXXXX")"
trap 'kill $SERVER_PID 2>/dev/null; rm -rf "$WORK"' EXIT INT TERM

PASS=0; FAIL=0
ok()   { PASS=$((PASS+1)); echo "ok   - $1"; }
bad()  { FAIL=$((FAIL+1)); echo "FAIL - $1"; }
check(){ if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (want [$3] got [$2])"; fi; }

# ---------- fixture release ----------
RELVER="v9_9_9"   # underscores keep the fixture distinct; tag regex allows them? no -> use semver
RELVER="v9.9.9"
ASSETVER="9.9.9"
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in x86_64|amd64) ARCH="amd64";; arm64|aarch64) ARCH="arm64";; *) ARCH="$ARCH";; esac
TARBALL="drevk_${ASSETVER}_${OS}_${ARCH}.tar.gz"

FIX="$WORK/site"
mkdir -p "$FIX/api" "$FIX/dl/$RELVER"

make_binary() { # $1=dest-dir $2=name
  mkdir -p "$1"
  printf '#!/bin/sh\necho "drevk fixture binary"\n' > "$1/$2"
  chmod 0755 "$1/$2"
}

make_archive() { # $1=output.tar.gz $2=variant(normal|nobin|symlink|traversal)
  local stage="$WORK/stage-$2"; rm -rf "$stage"; mkdir -p "$stage/drevk_${ASSETVER}_${OS}_${ARCH}"
  D="$stage/drevk_${ASSETVER}_${OS}_${ARCH}"
  case "$2" in
    normal|nobin) make_binary "$D" drevk ;;
  esac
  [ "$2" != "nobin" ] && make_binary "$D" mcp-gateway
  [ "$2" = "normal" ] && printf 'MIT\n' > "$D/LICENSE"
  if [ "$2" = "symlink" ]; then ln -s /etc/passwd "$D/evil-link"; fi
  if [ "$2" = "traversal" ]; then printf 'x\n' > "$D/../escape.txt" 2>/dev/null || \
    tar -czf "$1" -C "$stage" --transform 's|^|../|' "drevk_${ASSETVER}_${OS}_${ARCH}" 2>/dev/null; fi
  if [ "$2" != "traversal" ]; then tar -czf "$1" -C "$stage" "drevk_${ASSETVER}_${OS}_${ARCH}"; fi
}

checksums_for() { # $1=tarball path $2=output checksums.txt
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$(dirname "$1")" && sha256sum "$(basename "$1")") > "$2"
  else
    (cd "$(dirname "$1")" && shasum -a 256 "$(basename "$1")") > "$2"
  fi
}

# normal release
make_archive "$FIX/dl/$RELVER/$TARBALL" normal
checksums_for "$FIX/dl/$RELVER/$TARBALL" "$FIX/dl/$RELVER/checksums.txt"
# tampered variant: valid tarball but checksums.txt lists a wrong hash
RELVER_BAD="v9.9.8"; mkdir -p "$FIX/dl/$RELVER_BAD"
TBAD="drevk_9.9.8_${OS}_${ARCH}.tar.gz"
make_archive "$FIX/dl/$RELVER_BAD/$TBAD" normal
printf 'deadbeef  %s\n' "$TBAD" > "$FIX/dl/$RELVER_BAD/checksums.txt"
# missing-binary release
RELVER_NOBIN="v9.9.7"; mkdir -p "$FIX/dl/$RELVER_NOBIN"
TNOBIN="drevk_9.9.7_${OS}_${ARCH}.tar.gz"
make_archive "$FIX/dl/$RELVER_NOBIN/$TNOBIN" nobin
checksums_for "$FIX/dl/$RELVER_NOBIN/$TNOBIN" "$FIX/dl/$RELVER_NOBIN/checksums.txt"
# symlink release
RELVER_SL="v9.9.6"; mkdir -p "$FIX/dl/$RELVER_SL"
TSL="drevk_9.9.6_${OS}_${ARCH}.tar.gz"
make_archive "$FIX/dl/$RELVER_SL/$TSL" symlink
checksums_for "$FIX/dl/$RELVER_SL/$TSL" "$FIX/dl/$RELVER_SL/checksums.txt"
# traversal release: python tarfile can store a ../ member that bsdtar
# cannot easily produce. Member stays under the archive prefix so only the
# traversal check can reject it.
RELVER_TR="v9.9.5"; mkdir -p "$FIX/dl/$RELVER_TR"
TTR="drevk_9.9.5_${OS}_${ARCH}.tar.gz"
PTR="drevk_9.9.5_${OS}_${ARCH}"
python3 - "$FIX/dl/$RELVER_TR/$TTR" "$PTR" <<'PYEOF'
import io, sys, tarfile
out, prefix = sys.argv[1], sys.argv[2]
files = {
    f"{prefix}/drevk": b"#!/bin/sh\necho fixture\n",
    f"{prefix}/mcp-gateway": b"#!/bin/sh\necho fixture\n",
    f"{prefix}/../evil.txt": b"pwned\n",
}
with tarfile.open(out, "w:gz") as t:
    for name, data in files.items():
        ti = tarfile.TarInfo(name)
        ti.size = len(data)
        t.addfile(ti, io.BytesIO(data))
PYEOF
checksums_for "$FIX/dl/$RELVER_TR/$TTR" "$FIX/dl/$RELVER_TR/checksums.txt"
# unreadable-second-binary release: mcp-gateway extracts mode 000 so the
# staging copy fails AFTER drevk was staged — existing install must survive.
RELVER_UNREAD="v9.9.2"; mkdir -p "$FIX/dl/$RELVER_UNREAD"
TUN="drevk_9.9.2_${OS}_${ARCH}.tar.gz"
PUN="drevk_9.9.2_${OS}_${ARCH}"
rm -rf "$WORK/stage-unread"; mkdir -p "$WORK/stage-unread/$PUN"
make_binary "$WORK/stage-unread/$PUN" drevk
make_binary "$WORK/stage-unread/$PUN" mcp-gateway
chmod 000 "$WORK/stage-unread/$PUN/mcp-gateway"
tar -czf "$FIX/dl/$RELVER_UNREAD/$TUN" -C "$WORK/stage-unread" "$PUN"
chmod 755 "$WORK/stage-unread/$PUN/mcp-gateway"
checksums_for "$FIX/dl/$RELVER_UNREAD/$TUN" "$FIX/dl/$RELVER_UNREAD/checksums.txt"
# signature-accept release: valid archive + dummy bundle file. Only usable
# with the MOCKED fake cosign (see below) — a real verifier must reject it.
RELVER_SIGOK="v9.9.1"; mkdir -p "$FIX/dl/$RELVER_SIGOK"
TSO="drevk_9.9.1_${OS}_${ARCH}.tar.gz"
make_archive "$FIX/dl/$RELVER_SIGOK/$TSO" normal
checksums_for "$FIX/dl/$RELVER_SIGOK/$TSO" "$FIX/dl/$RELVER_SIGOK/checksums.txt"
printf '{"mocked":true}' > "$FIX/dl/$RELVER_SIGOK/checksums.txt.sigstore.json"
# invalid-signature-bundle release: valid archive+checksums, garbage bundle.
# cosign verify-blob must fail and the installer must abort (fail closed).
RELVER_BADSIG="v9.9.3"; mkdir -p "$FIX/dl/$RELVER_BADSIG"
TBS="drevk_9.9.3_${OS}_${ARCH}.tar.gz"
make_archive "$FIX/dl/$RELVER_BADSIG/$TBS" normal
checksums_for "$FIX/dl/$RELVER_BADSIG/$TBS" "$FIX/dl/$RELVER_BADSIG/checksums.txt"
printf '{"not":"a valid sigstore bundle"}' > "$FIX/dl/$RELVER_BADSIG/checksums.txt.sigstore.json"
# missing-signature-bundle release (normal archive, no .sigstore.json)
RELVER_NOSIG="v9.9.4"; mkdir -p "$FIX/dl/$RELVER_NOSIG"
TNS="drevk_9.9.4_${OS}_${ARCH}.tar.gz"
make_archive "$FIX/dl/$RELVER_NOSIG/$TNS" normal
checksums_for "$FIX/dl/$RELVER_NOSIG/$TNS" "$FIX/dl/$RELVER_NOSIG/checksums.txt"

printf '{"tag_name":"%s"}' "$RELVER" > "$FIX/api/latest"

# ---------- fixture server ----------
if [ -n "${DREVK_TEST_PORT:-}" ]; then
  PORT="$DREVK_TEST_PORT"
else
  PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
fi
( cd "$FIX" && python3 -m http.server "$PORT" >/dev/null 2>&1 ) &
SERVER_PID=$!
trap 'kill $SERVER_PID 2>/dev/null; rm -rf "$WORK"' EXIT INT TERM
sleep 1
export DREVK_API_BASE="http://127.0.0.1:$PORT/api"
export DREVK_DOWNLOAD_BASE="http://127.0.0.1:$PORT/dl"

run_install() { # $1=version $2=installdir -> rc in $RC, output in $OUT
  OUT="$(DREVK_VERSION="$1" DREVK_INSTALL_DIR="$2" sh "$ROOT/install.sh" 2>&1)"
  RC=$?
}

seed_install() { # $1=dir — plant known old binaries, record their hashes
  mkdir -p "$1"
  printf 'OLD-DREVK-BINARY' > "$1/drevk";    chmod 0755 "$1/drevk"
  printf 'OLD-MCP-GATEWAY' > "$1/mcp-gateway"; chmod 0755 "$1/mcp-gateway"
  DREVK_OLD="$(shasum_file "$1/drevk")"
  MCP_OLD="$(shasum_file "$1/mcp-gateway")"
}
shasum_file() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | awk '{print $1}';
  else shasum -a 256 "$1" | awk '{print $1}'; fi
}
assert_preserved() { # $1=dir $2=label
  local d="$1" label="$2"
  check "$label: drevk byte-identical" "$(shasum_file "$d/drevk" 2>/dev/null)" "$DREVK_OLD"
  check "$label: mcp-gateway byte-identical" "$(shasum_file "$d/mcp-gateway" 2>/dev/null)" "$MCP_OLD"
  # no stray temp/partial files may remain in the install dir
  local stray; stray="$(find "$d" -name '*.tmp*' -o -name '.*.tmp.*' 2>/dev/null | head -1)"
  [ -z "$stray" ] && ok "$label: no stray temp files" || bad "$label: stray temp file $stray"
}

# ---------- tests ----------
# 1. happy path
I1="$WORK/i1"; run_install "$RELVER" "$I1"
check "clean install exits 0" "$RC" "0"
[ -x "$I1/drevk" ] && [ -x "$I1/mcp-gateway" ] && ok "both binaries installed" || bad "both binaries installed"

# 2. checksum mismatch: aborts, BOTH existing binaries preserved byte-for-byte
I2="$WORK/i2"; seed_install "$I2"
run_install "$RELVER_BAD" "$I2"
check "checksum mismatch exits nonzero" "$([ $RC -ne 0 ] && echo yes || echo no)" "yes"
assert_preserved "$I2" "checksum failure"

# 3. archive missing mcp-gateway: staging aborts, install preserved
I3="$WORK/i3"; seed_install "$I3"
run_install "$RELVER_NOBIN" "$I3"
check "missing-binary archive exits nonzero" "$([ $RC -ne 0 ] && echo yes || echo no)" "yes"
assert_preserved "$I3" "missing-binary staging failure"

# 3b. second binary fails DURING staging (mode 000): install preserved
I3B="$WORK/i3b"; seed_install "$I3B"
run_install "$RELVER_UNREAD" "$I3B"
check "unreadable second binary exits nonzero" "$([ $RC -ne 0 ] && echo yes || echo no)" "yes"
assert_preserved "$I3B" "mid-staging failure"

# 4. symlink member rejected
I4="$WORK/i4"; run_install "$RELVER_SL" "$I4"
check "symlink archive exits nonzero" "$([ $RC -ne 0 ] && echo yes || echo no)" "yes"

# 5. traversal member rejected
I5="$WORK/i5"; run_install "$RELVER_TR" "$I5"
check "traversal archive exits nonzero" "$([ $RC -ne 0 ] && echo yes || echo no)" "yes"
[ -e "$WORK/evil.txt" ] && bad "traversal file escaped" || ok "traversal file did not escape"

# 6. invalid version rejected before download
I6="$WORK/i6"
DREVK_VERSION='v1.0;touch /tmp/pwned' DREVK_INSTALL_DIR="$I6" sh "$ROOT/install.sh" >/dev/null 2>&1
check "invalid DREVK_VERSION exits nonzero" "$([ $? -ne 0 ] && echo yes || echo no)" "yes"
[ -e /tmp/pwned ] && bad "command injection via version" || ok "no command injection via version"

# ---------- MOCKED cosign tests (fake verifier; NOT cryptographic proof) ----------
FAKEBIN="$WORK/fakebin"; mkdir -p "$FAKEBIN"
cat > "$FAKEBIN/cosign" <<'EOF'
#!/bin/sh
# MOCK verifier: records arguments space-joined on one line, exit code
# controlled by COSIGN_RC. NOT a cryptographic verifier.
echo "$*" > "$COSIGN_ARGS_FILE"
exit "${COSIGN_RC:-0}"
EOF
chmod +x "$FAKEBIN/cosign"

# 7a. [MOCKED] verify-blob receives exact pinned identity and issuer args
I7A="$WORK/i7a"
COSIGN_ARGS_FILE="$WORK/args.txt" COSIGN_RC=0 \
  env PATH="$FAKEBIN:$PATH" DREVK_VERSION="$RELVER_SIGOK" DREVK_INSTALL_DIR="$I7A" \
  sh "$ROOT/install.sh" >/dev/null 2>&1
RC=$?
check "[mock] install with fake verifier succeeds" "$RC" "0"
ARGS="$(cat "$WORK/args.txt" 2>/dev/null)"
check "[mock] --certificate-identity arg exact" \
  "$(printf '%s' "$ARGS" | grep -c -- '--certificate-identity https://github.com/Shikhyy/drevk/.github/workflows/release.yml@refs/tags/v9.9.1')" "1"
check "[mock] --certificate-oidc-issuer arg exact" \
  "$(printf '%s' "$ARGS" | grep -c -- '--certificate-oidc-issuer https://token.actions.githubusercontent.com')" "1"
check "[mock] verify-blob subcommand used" \
  "$(printf '%s' "$ARGS" | grep -c 'verify-blob')" "1"

# 7b. [MOCKED] verifier non-zero exit -> abort, both binaries preserved
I7B="$WORK/i7b"; seed_install "$I7B"
COSIGN_ARGS_FILE="$WORK/args2.txt" COSIGN_RC=1 \
  env PATH="$FAKEBIN:$PATH" DREVK_VERSION="$RELVER_BADSIG" DREVK_INSTALL_DIR="$I7B" \
  sh "$ROOT/install.sh" >/dev/null 2>&1
check "[mock] verifier failure exits nonzero" "$([ $? -ne 0 ] && echo yes || echo no)" "yes"
assert_preserved "$I7B" "[mock] verifier failure"

# 7c. [REAL cosign] invalid bundle -> fail closed, install preserved
I7C="$WORK/i7c"; seed_install "$I7C"
if command -v cosign >/dev/null 2>&1; then
  run_install "$RELVER_BADSIG" "$I7C"
  check "[real] invalid signature bundle exits nonzero (fail closed)" "$([ $RC -ne 0 ] && echo yes || echo no)" "yes"
  assert_preserved "$I7C" "[real] invalid bundle"
else
  echo "skip - [real] invalid signature bundle test (cosign not installed)"
fi

# 8. missing signature bundle -> proceeds ONLY with integrity-only warning
I7="$WORK/i7"
run_install "$RELVER_NOSIG" "$I7"
check "missing bundle install exits 0" "$RC" "0"
case "$OUT" in
  *"integrity only"*|*"not publisher auth"*) ok "missing bundle prints integrity-only warning" ;;
  *) bad "missing bundle prints integrity-only warning (got: $(printf '%s' "$OUT" | tail -2))" ;;
esac

echo ""
echo "installer tests: $PASS passed, $FAIL failed (mocked cosign cases labelled [mock])"
[ "$FAIL" -eq 0 ]
