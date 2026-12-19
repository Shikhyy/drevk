# Installing DREVK

DREVK ships as a single static binary (`drevk`) plus the `mcp-gateway`
companion. The scenario fixtures are embedded in the binary — installation
requires no repository clone, no Docker, no Python and no API keys.

> **Release status:** the release pipeline is configured (`.goreleaser.yaml`
> + `release.yml`) but no `v*` tag has been published yet. Until the first
> tagged release exists, use the Go install path or build from source.

## One-command install (macOS / Linux)

```bash
curl -fsSL https://raw.githubusercontent.com/Shikhyy/drevk/main/install.sh | sh
```

Options via environment:

| Variable | Purpose |
|---|---|
| `DREVK_VERSION` | Pin a release (`v0.1.0` or `0.1.0`); default resolves the latest stable release via the GitHub Releases API |
| `DREVK_INSTALL_DIR` | Install directory (default `~/.local/bin`) |

The installer detects OS/arch, downloads the matching archive and
`checksums.txt`, verifies the SHA-256 checksum **before** extracting,
validates archive member paths (rejecting links, devices, absolute paths
and `..` traversal), stages **both** binaries before replacing either,
and cleans up on both success and failure. It never executes downloaded
content, never uses sudo, and never modifies your PATH — it prints the
export line if needed. Re-running upgrades in place. No telemetry, no
credentials.

**Atomicity note:** each binary is installed via write-temp-then-rename,
so a single replacement is atomic. The `drevk`/`mcp-gateway` pair is not
transactional: if the process is killed between the two renames you can
be left with mismatched versions — re-run the installer to repair.

Supported: macOS arm64/amd64, Linux x86_64/arm64. Anything else exits with
an explicit unsupported-platform error.

## Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/Shikhyy/drevk/main/install.ps1 | iex
```

Same guarantees; installs to `%LOCALAPPDATA%\drevk\bin`. Supports
`$env:DREVK_VERSION` and `$env:DREVK_INSTALL_DIR`.

## From source

```bash
go install github.com/Shikhyy/drevk/cmd/drevk@latest
```

Requires Go 1.24+. Builds `drevk` with dev version metadata
(`0.1.0-dev`); release binaries get version/commit/date injected by
GoReleaser ldflags instead.

Or build the checkout directly:

```bash
git clone https://github.com/Shikhyy/drevk && cd drevk
go build -o bin/drevk ./cmd/drevk
```

## First run

```bash
drevk version --json
drevk init
drevk list
drevk rehearse --case s1-c1-benign --out run
drevk verify --journal run/evidence.jsonl
```

All work from any directory. `drevk rehearse --lab=docker` is the only
mode needing extra infrastructure (Docker + the mcp-gateway from
`lab/compose.yaml`); everything else is self-contained.

## Web app and local API

`drevk serve` starts a loopback-only server (default `127.0.0.1:8642`)
that exposes the versioned REST API under `/api/v1` and serves the web
frontend when a build is present (`web/` → `npm run build`, output in
`internal/server/dist`, or pass `--static <dir>`). Rehearsals created
through the API always run in the deterministic embedded lab — the API
does not expose docker labs, gateways or arbitrary parameters.

```bash
cd web && npm install && npm run build   # once
cd .. && drevk serve                      # http://127.0.0.1:8642
```

For frontend development without Go, `cd web && npm run dev` proxies
`/api` to `127.0.0.1:8642`.

## Verifying a release download

Releases publish per-archive `checksums.txt` (SHA-256), SPDX SBOMs, a
cosign signature bundle for the checksum file, and GitHub artifact
attestations.

**Integrity (checksum):**

```bash
grep 'drevk_<version>_<os>_<arch>.tar.gz' checksums.txt | shasum -a 256 -c -
```

**Provenance (cosign, keyless):**

The installers verify the bundle against the exact release-workflow
identity when cosign is present. Manually:

```bash
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity "https://github.com/Shikhyy/drevk/.github/workflows/release.yml@refs/tags/<TAG>" \
  --certificate-oidc-issuer "https://token.actions.githubusercontent.com" \
  checksums.txt
```

Replace `<TAG>` with the release tag (e.g. `v0.1.0`). This resolves the
Fulcio certificate and Rekor entry inside the bundle — binding the
checksums to this repository's release workflow at that exact tag, under
the GitHub Actions OIDC issuer. A valid signature from any other identity
is rejected. No public key is distributed; trust roots come from
Sigstore's TUF-rooted CA.

**Attestation:**

```bash
gh attestation verify drevk_<version>_<os>_<arch>.tar.gz --repo Shikhyy/drevk
```

**Integrity vs. provenance:** a matching checksum proves your file is
byte-identical to what CI produced — it does *not* prove who produced it.
Checksums are not authentication. The cosign bundle and GitHub
attestation supply publisher provenance through Sigstore's public
transparency log; verify at least one of them for anything beyond casual
use.

## Upgrading / uninstalling

Re-run the installer to upgrade. To remove: delete `drevk` and
`mcp-gateway` from the install directory and any `.drevk/` workspace
directories you created. Nothing else is written outside the install dir
and your chosen `--out` directories.
