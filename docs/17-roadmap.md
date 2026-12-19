# Roadmap

Status (December 2026): M1–M4 are implemented locally (simulator, scenarios, dataset generator/validator with 17 rows, sealed test split, `drevk dataset generate|validate`). M4 (Adaption experiment) runs have completed (2 runs launched, 9/70 credits consumed, both succeeded). No Adaption training run has completed yet, but the seed and adaptation runs both succeeded.

## MVP — local single-node lab
- Docker Compose environment.
- Four canonical scenarios (S1–S4).
- Evidence journal and dependency graph.
- Cosign/provenance validation.
- Restricted MCP trace capture.
- Dataset generator and CLI (`drevk dataset generate|validate`).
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
