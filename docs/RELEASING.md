# Releasing DREVK

Releases are produced exclusively by GoReleaser from annotated semver
tags (`v*`). Feature branches can produce snapshot builds in CI but can
never publish.

## Pipeline

`.goreleaser.yaml` (GoReleaser v2) builds:

- `drevk` and `mcp-gateway` binaries — `CGO_ENABLED=0`, `-trimpath`,
  `-s -w`, version/commit/date injected via `-ldflags -X` into
  `internal/cli.Version|Commit|Date`.
- Six platform archives: darwin/linux/windows × amd64/arm64
  (`tar.gz`; `zip` on Windows), each containing both binaries plus
  LICENSE and README.
- `checksums.txt` — SHA-256 over every artifact.
- Per-archive SPDX SBOMs via syft.
- Source archive and changelog from conventional commits.

`.github/workflows/release.yml` runs on `v*` tag push:

1. `goreleaser release --clean` creates the GitHub release and uploads
   archives, checksums and SBOMs.
2. `cosign sign-blob` keylessly signs `checksums.txt`; the Sigstore
   bundle (`checksums.txt.sigstore.json`) is uploaded as a release asset.
3. `actions/attest-build-provenance` attests every archive, the
   checksums file and every SBOM (OIDC → Sigstore, recorded in the
   repo's attestation log).

## Cutting a release

1. Ensure `main` is green (CI: Go, package snapshot, site, Python,
   secrets).
2. Tag an annotated release: `git tag -a v0.1.0 -m "drevk v0.1.0"` on the
   commit to release, push the tag.
3. The Release workflow publishes assets, signs checksums and stores
   attestations. Verify with the commands in `docs/INSTALL.md`.

Do not move or re-create tags; release assets are immutable once
published. Yank a bad release by marking it pre-release/draft rather than
deleting assets.

## Supply-chain notes

- All third-party GitHub Actions are pinned to commit SHAs.
- The release job holds `contents: write`, `id-token: write` and
  `attestations: write` — scoped to the tag-triggered workflow only.
- `install.sh`/`install.ps1` verify SHA-256 before extraction and
  validate archive paths; they never execute downloaded content.
- GoReleaser itself is installed from a pinned version
  (`v2.20.6`); syft is pinned (`v1.58.0`).
- Checksums provide integrity only; cosign + attestations provide
  publisher provenance. Both are documented for users in
  `docs/INSTALL.md`.

## Local validation

```bash
goreleaser check
goreleaser release --snapshot --clean --skip=publish   # needs syft on PATH
./scripts/test-installed-binary.sh                     # installed-binary smoke test
```

CI runs the same snapshot build on every push/PR (`package` job) and
verifies artifact counts, checksum presence and `drevk version --json`
inside a produced archive.
