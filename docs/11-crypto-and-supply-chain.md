# Cryptographic and Software-Supply-Chain Specification

## Purpose

Verify established trust material and test the consequences of invalid or withdrawn trust. DREVK does not invent a new signature, key exchange or provenance protocol.

## Initial capabilities

### Artifact signatures
Use Cosign/Sigstore tooling to verify signatures and expected signer identity against explicit policy. Record subject digest, certificate identity, issuer, verification result and verifier version.

### Build provenance
Parse and verify in-toto/SLSA provenance attestations. Evaluate source revision, builder identity, build type and subject digest against policy.

### SBOM
Parse CycloneDX JSON first; add SPDX JSON where feasible. Treat SBOM as an inventory claim, not proof that all runtime dependencies are present or benign.

### Update metadata
TUF is a future integration for update metadata and rollback/freeze protections. Do not implement TUF from scratch.

### Evidence integrity
Use SHA-256 for evidence content digests and a chained event journal. Sign exported manifests using a managed test key. Explain that a local hash chain alone does not prevent an attacker with full storage/key control from rewriting history.

## Required test cases

1. Correct signer and valid provenance.
2. Valid signature but unexpected signer.
3. Expected signer but invalid subject digest.
4. Valid signature but missing provenance.
5. Valid signature with provenance from unapproved builder.
6. Expired/revoked trust material where tooling can verify it.
7. SBOM mismatch against generated test image.

## Security rules

- Test keys only; keep private keys outside repo.
- No real signing secrets in test fixtures.
- Verify digest binding.
- Pin verifier tool versions.
- Preserve raw verifier output and normalized result.
- Fail closed when verification is required but unavailable.
