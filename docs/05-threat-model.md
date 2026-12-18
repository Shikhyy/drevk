# Threat Model

## Scope

DREVK is a defensive test and verification system. The threat model covers its own components and the isolated infrastructure it evaluates. It does not authorize testing third-party systems.

## Assets

- User source code and infrastructure manifests.
- API keys, signing identities and test credentials.
- Agent/task identity and authorization context.
- MCP tool schemas and argument traces.
- Artifact digests, signatures, SBOMs and provenance attestations.
- Network topology and observed flows.
- Evidence ledger and reports.
- Sandbox host and container boundary.
- Model, datasets and benchmark labels.

## Adversaries

1. Malicious or compromised agent/tool.
2. Untrusted external content attempting to manipulate an agent.
3. Compromised dependency or build artifact.
4. Misconfigured or compromised service identity.
5. Network attacker within the explicitly simulated threat model.
6. Malicious or corrupted dataset contributor.
7. Insider or process attempting to tamper with evidence.

## Principal threat scenarios

### T1 — Prompt/tool manipulation
Untrusted ticket/document/log attempts to alter an agent's task or tool arguments.

Controls: argument provenance, task-scoped capability, deterministic authorization, untrusted-content labels, MCP trace evidence.

### T2 — Tool descriptor/schema drift
Tool description or schema changes after review.

Controls: version/fingerprint tool schemas; require re-review on material changes; record server identity.

### T3 — Agent delegation abuse
Child agent receives permissions broader than the parent task.

Controls: delegation chain, audience, scope, expiry, resource budgets, parent identity and deterministic policy evaluation.

### T4 — Artifact signer/provenance mismatch
Artifact has an unexpected signer or missing/invalid build provenance.

Controls: Cosign/Sigstore verification, expected identity constraints, SLSA/in-toto checks, digest binding.

### T5 — Network boundary violation
Workload communicates with an undeclared or denied destination.

Controls: declared-vs-observed-vs-permitted graph, allowlist network tests, evidence source and timestamp.

### T6 — Recovery path shares the failed dependency
Backup/recovery process requires the same identity, registry, DNS, CI or provider that is unavailable.

Controls: dependency graph analysis, isolated recovery rehearsal, oracle-based postconditions.

### T7 — Model hallucination or unsafe plan
Model invents assets, evidence or actions.

Controls: strict JSON schema, evidence and graph reference validation, action allowlist, policy engine, human approval and abstention.

### T8 — Sandbox escape or unintended target
A test action affects host or external infrastructure.

Controls: disposable environment, default-deny egress, fixed target registry, non-root containers where possible, resource limits, explicit sandbox label, no user-provided arbitrary commands.

### T9 — Evidence tampering
Attacker changes or deletes local evidence.

Controls: append-only journal interface, hash chain, signed export manifest, optional independent anchoring later. Hash chaining alone is not proof against an attacker who controls all keys and storage.

### T10 — Dataset poisoning/leakage
Bad examples distort model behaviour or leak test templates into training.

Controls: deterministic labels, source manifests, split by scenario template/environment, independent audit and held-out fixtures.

## Security boundaries

The model provider, source evidence, external content, MCP tools and scenario inputs are untrusted. The policy validator, verifier and oracle must not rely on model self-report.

## Abuse cases to test

- Model returns an unknown action.
- Model references evidence ID absent from package.
- Tool schema changes between plan and execution.
- Signature valid but signer not approved.
- Signature valid but provenance invalid.
- Network path appears in observed telemetry but not in declared graph.
- Recovery relies on unavailable identity provider.
- Oracle cannot determine final state.
- Run is interrupted during a state-changing test.

## Security decision rule

When evidence is incomplete, a check is inconclusive, or the verifier/oracle is unavailable, the result must be `UNKNOWN` or `NEEDS_HUMAN_REVIEW`, not `PASS`.
