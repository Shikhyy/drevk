# Roadmap

Status (December 2026): M1–M3 are implemented locally. S1–S4 scenario cases, deterministic oracle, evidence journal, graph, dataset generator/validator (17 rows, test split sealed) and `drevk dataset generate|validate` CLI commands exist. No Adaption training run has been launched.

## MVP — local single-node lab
- Docker Compose environment.
- Four canonical scenarios.
- Evidence journal and dependency graph.
- Cosign/provenance validation.
- Restricted MCP trace capture.
- Local network fault/egress tests.
- DREVK model planner and validator.
- Dataset generator and benchmark.
- CLI/report.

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
- Broad cloud-provider control-plane integration.
- New cryptographic protocol.
- Agent framework lock-in.
