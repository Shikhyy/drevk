# Roadmap

Status (December 2026): M1–M4 are implemented locally (simulator, scenarios S1–S5, dataset generator/validator with 24 accepted rows including 7 valid adverse diagnostics, frozen 2-row sealed test split, `drevk dataset generate|validate`). M4 has 2 completed Adaption runs (seed dataset generation and train adaptation, 9/70 credits consumed); no AutoScientist training run has completed yet.

## MVP — local single-node lab
- Docker Compose environment.
- Canonical scenarios S1–S4 plus integrated S5 tool-delegation family.
- Evidence journal and dependency graph.
- Cosign/provenance validation.
- Restricted MCP trace capture.
- Versioned expected-outcome contract (`drevk.expected-outcome.v1`), explicit legacy handling and independent diagnostic validation (`drevk.diagnostic.v1`).
- Dataset generator and CLI (`drevk dataset generate|validate`) emitting 24 accepted rows (18 train, 4 validation, 2 sealed test) with a frozen byte-identical sealed test split.
- Adaption runs: 2 launched, both succeeded, 9/70 credits consumed, 61 remaining.

## v0.2 — developer workflow
- GitHub Action.
- Compose/Actions/Terraform parsers.
- CycloneDX and SPDX.
- Regression scenario recorder.
- More compound scenarios.
- Local inference adapter.

## v0.3 — cloud-native depth
- Kind/K3s lab.
- Kubernetes object and policy parsing.
- Cilium/Hubble integration.
- SPIFFE/SPIRE workload identity testbed.
- TUF update metadata scenarios.

## v1 — team product
- Shared scenario library.
- Team policy bundles.
- Scheduled rehearsals.
- Signed evidence exports.
- Multi-environment inventory.
- Optional hosted coordination/reporting.

## Not planned until validated
- Automated production remediation.
- Full SOC/SIEM replacement.
- Broad cloud-p
