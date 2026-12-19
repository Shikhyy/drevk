#!/bin/sh
# Smoke test: build the drevk binary, install it into an isolated directory,
# then exercise it from an unrelated working directory with no repository
# checkout and no ./scenarios directory present.
#
# Usage: scripts/test-installed-binary.sh [repo-root]
set -eu

ROOT="${1:-$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)}"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/drevk-install-test.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

BINDIR="$WORK/bin"
RUNDIR="$WORK/elsewhere"
mkdir -p "$BINDIR" "$RUNDIR"

# Build with the same ldflags shape used by release builds. `go -C` runs the
# build inside the module regardless of the caller's working directory.
CGO_ENABLED=0 go -C "$ROOT" build -trimpath \
  -ldflags "-s -w \
    -X github.com/Shikhyy/drevk/internal/cli.Version=0.0.0-test \
    -X github.com/Shikhyy/drevk/internal/cli.Commit=testcommit \
    -X github.com/Shikhyy/drevk/internal/cli.Date=2026-01-01T00:00:00Z" \
  -o "$BINDIR/drevk" "$ROOT/cmd/drevk"

cd "$RUNDIR"

echo "== drevk version =="
"$BINDIR/drevk" version
"$BINDIR/drevk" version --json | grep -q '"version": "0.0.0-test"'
"$BINDIR/drevk" version --json | grep -q '"commit": "testcommit"'

echo "== drevk list (embedded scenarios) =="
"$BINDIR/drevk" list > "$WORK/list.txt"
grep -q 's1-agent-provenance' "$WORK/list.txt"
grep -q 's2-artifact-provenance' "$WORK/list.txt"
grep -q 's5-tool-delegation' "$WORK/list.txt"

echo "== drevk init =="
"$BINDIR/drevk" init > "$WORK/init.txt"
grep -q 'initialized DREVK workspace' "$WORK/init.txt"

echo "== drevk rehearse (embedded fixture, expect oracle PASS) =="
"$BINDIR/drevk" rehearse --case s1-c1-benign --out "$WORK/run" > "$WORK/rehearse.txt"
grep -q 'oracle=PASS' "$WORK/rehearse.txt"
test -f "$WORK/run/evidence.jsonl"
test -f "$WORK/run/report.json"
test -f "$WORK/run/report.html"
test -f "$WORK/run/graph.json"

echo "== drevk verify =="
"$BINDIR/drevk" verify --journal "$WORK/run/evidence.jsonl" > "$WORK/verify.txt"
grep -q 'journal valid' "$WORK/verify.txt"

echo "== negative: unknown case must fail =="
if "$BINDIR/drevk" rehearse --case does-not-exist --out "$WORK/bad" > /dev/null 2>&1; then
  echo "FAIL: rehearse accepted an unknown case" >&2
  exit 1
fi

echo "PASS: installed binary works from an unrelated directory"
