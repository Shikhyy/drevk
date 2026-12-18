# System Architecture

## 1. Architectural rule

DREVK is a pipeline of evidence collection, graph normalization, model-assisted planning, deterministic policy validation, sandbox execution and oracle-based verification.

The model is advisory. Deterministic components own security decisions.

## 2. Components

### 2.1 Collectors
- Compose and workflow parsers.
- SBOM and provenance ingestion.
- MCP event middleware.
- Network observation adapters.
- Runbook and scenario metadata ingestion.

Collectors must preserve source provenance and mark inferred data explicitly.

### 2.2 Normalizer
Converts source-specific records into canonical entities and relationships. Each normalized object retains original source IDs and source hashes.

### 2.3 Trust/dependency graph
Node types: service, workload, agent, tool, identity, credential reference, artifact, registry, policy, network endpoint, provider, backup, recovery procedure.

Edge types: calls, trusts, signs, built-by, deploys, reads-from, writes-to, communicates-with, authorized-by, depends-on, restores-from, delegated-to.

Every edge has `evidence_refs`, `observed_or_declared`, `confidence`, `valid_from`, `valid_to` and `collector_version`.

### 2.4 Evidence ledger
Append-only logical event journal. Local MVP may use SQLite. Hash chaining provides tamper evidence, not full non-repudiation. Production-grade external anchoring is future scope.

### 2.5 Model planner
Receives a bounded evidence package and task policy. Returns DREVK output schema. Model output is untrusted input and must be validated.

### 2.6 Policy validator
Checks:
- Schema validity.
- Referenced evidence exists.
- Assets belong to the graph.
- Actions belong to allowlist.
- Targets are inside declared sandbox.
- Human approval is present when required.
- No requested operation violates project safety policy.

OPA may express policy, but an allowlist in the runner remains a final boundary.

### 2.7 Scenario runner
Executes only predefined, versioned scenario actions. It does not accept arbitrary model-generated shell commands. Uses disposable containers and explicit network namespace/project labels.

### 2.8 Oracle and evaluator
Reads actual simulator state and compares it with scenario expectations. Produces deterministic results. Separately computes model metrics and system metrics.

### 2.9 Report generator
Produces human-readable and machine-readable reports that distinguish:
- Observed facts.
- Model hypotheses.
- Policy decisions.
- Executed tests.
- Oracle results.
- Unresolved uncertainty.

## 3. Runtime sequence

1. User selects a project and scenario.
2. Collectors ingest supported local evidence.
3. Normalizer creates canonical records.
4. Graph builder creates evidence-backed relationships.
5. Context builder creates a bounded model input.
6. Model proposes classification and test plan.
7. JSON schema validator checks syntax/shape.
8. Evidence validator checks IDs and graph references.
9. Policy validator checks scenario permissions.
10. Human approves when required.
11. Runner executes the registered scenario in a disposable environment.
12. Oracle checks expected conditions.
13. Report is sealed and exported.
14. Optional reviewed failure becomes a regression test.

## 4. Trust boundaries

- User/CLI to DREVK control plane.
- Collector to normalized evidence store.
- Model provider to plan validator.
- DREVK control plane to sandbox.
- Sandbox to host OS.
- Tool/agent to third-party or simulated service.
- Build artifact to registry/deployment verifier.

## 5. Deployment topology

MVP: one local process plus Docker Compose services and local SQLite. No cloud control-plane dependency required to run basic scenarios.

Future: remote worker, multi-user control plane, PostgreSQL, object storage, policy bundles and signed evidence exports.

## 6. Failure handling

- Model unavailable: do not bypass validation or execute unreviewed plans; use static checks only.
- Evidence store unavailable: fail closed for scenarios requiring audit records.
- Oracle unavailable: report `UNVERIFIED`, never `PASS`.
- Sandbox escape suspected: terminate and quarantine environment; do not continue.
- Incomplete evidence: model should abstain or request specific missing evidence.
