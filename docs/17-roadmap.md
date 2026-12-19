# Roadmap

Status (December 2026): M1–M5 complete. Local lab (simulator, scenarios S1–S5, dataset generator/validator) plus the variant corpus (1,692 rows), a completed AutoScientist training run (`5d62000e`, Qwen3.5-4B LoRA, win-rate 0.8931), published HF/Kaggle adapter artifacts, and a hardened evaluation harness with rescored baseline metrics. Outstanding: independent adapter evaluation, class-coverage gaps, release hardening (licensing, manifests, CI security).

## MVP — local single-node lab
- Docker Compose environment.
- Canonical scenarios S1–S4 plus integrated S5 tool-delegation family.
- Evidence journal and dependency graph.
- Cosign/provenance validation.
- Restricted MCP trace capture.
- Versioned expected-outcome contract (`drevk.expected-outcome.v1`), explicit legacy handling and independent diagnostic validation (`drevk.diagnostic.v1`).
- Dataset generator and CLI (`drevk dataset generate|validate`) emitting 24 accepted rows (18 train, 4 validation, 2 sealed test) with a frozen byte-identical sealed test split.
- Adaption runs: 2 early runs (9/70 credits) plus dataset `c7ffa339` and AutoScientist run `5d62000e` (succeeded).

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
