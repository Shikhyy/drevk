# Simulator and Scenario Specification

## Goal

Provide a deterministic local environment to generate ground-truth security/resilience cases. It is not a malware lab or an offensive testing framework.

## Initial services

- `sample-app`: a small API with test data.
- `mcp-gateway`: restricted tools and trace capture.
- `artifact-registry`: local OCI registry or mock registry.
- `identity-fixture`: synthetic workload identities and policies.
- `evidence-store`: local SQLite event journal.
- `oracle`: reads actual state and computes outcome.
- optional `toxiproxy`: controlled network fault proxy.

## Scenario manifest

Every scenario manifest includes:
- `scenario_id`, `version`, `description`.
- `environment_profile`.
- `initial_state`.
- `injected_condition` (registered enum only).
- `targets` (must resolve to sandbox inventory IDs).
- `expected_observations`.
- `expected_decision`.
- `expected_postconditions`.
- `rollback_steps`.
- `human_approval_required`.
- `ground_truth_version`.

## Initial scenarios

### S1 — Untrusted agent input
An agent reads a simulated untrusted ticket. The test checks provenance propagation and task-scoped authorization. The benign counterpart must still allow legitimate operations.

### S2 — Artifact trust failure
Create test artifacts with known signer/provenance states. Check valid signature, unexpected signer, missing provenance and digest mismatch separately. Do not equate signature validity with trustworthy provenance.

### S3 — Network boundary mismatch
Compare declared, observed and permitted service connections in a local Docker network. Inject only controlled local egress/network conditions. No scanning of arbitrary IP ranges.

### S4 — Recovery dependency failure
Make a selected test dependency unavailable. Verify whether the documented recovery path depends on the same failed component. Test restoration using synthetic data and explicit RTO/RPO assertions.

## Determinism

- Pin container images by digest for release tests.
- Seed random values.
- Use fixed timestamps or controlled clocks where possible.
- Store fault schedule and configuration.
- Reset database volumes between runs.
- Ensure test cleanup runs on failure.

## Safety

- Bind test networks to local Docker networks.
- Do not mount host Docker socket into untrusted containers unless strictly required and reviewed.
- Run containers with least privilege, resource limits and read-only mounts where practical.
- No real credentials, provider tokens or customer data.
- No production endpoints in scenario manifests.
- The oracle must not trust model output.
