# DREVK-4B Model Specification

## Model name

`DREVK-4B` is a provisional release name. Actual base model and parameter count must match the checkpoint trained and exported. Do not assume the final model name/size before Adaption exposes the supported training models and the run completes.

## Task

Evidence-grounded incident-to-rehearsal planning for defensive cloud and agentic infrastructure.

## Inputs

A bounded JSON evidence package containing:
- Incident narrative/type.
- Normalized dependency graph slice.
- Agent/MCP execution trace.
- Network observations.
- Cryptographic verification outputs.
- Security policy and recovery requirements.
- List of allowed actions.

## Outputs

The model proposes:
- Classification.
- Affected node IDs.
- Supported failure/attack path.
- Evidence references.
- Safe test-plan actions from a fixed enum.
- Expected assertions.
- Rollback requirements.
- Human approval flag.
- Uncertainty/abstention details.

## Out of scope for model

- Cryptographic signature verification.
- Authorization decisions.
- Arbitrary command generation/execution.
- Production remediation.
- Network scanning beyond registered sandbox targets.
- Claiming recovery without oracle evidence.

## Output enum

`classification` initial values:
- `AGENT_INPUT_MANIPULATION`
- `TOOL_INTEGRITY_MISMATCH`
- `IDENTITY_OR_DELEGATION_VIOLATION`
- `ARTIFACT_SIGNATURE_FAILURE`
- `BUILD_PROVENANCE_FAILURE`
- `NETWORK_POLICY_VIOLATION`
- `DEPENDENCY_UNAVAILABLE`
- `RECOVERY_PATH_FAILURE`
- `COMPOUND_INCIDENT`
- `BENIGN`
- `INSUFFICIENT_EVIDENCE`

Allowed test actions:
- `VERIFY_SIGNATURE`
- `VERIFY_PROVENANCE`
- `CHECK_TOOL_SCHEMA_FINGERPRINT`
- `INSPECT_ARGUMENT_PROVENANCE`
- `CHECK_AUTHORIZATION_POLICY`
- `INSPECT_DEPENDENCY_GRAPH`
- `CHECK_EGRESS_POLICY`
- `SIMULATE_LOCAL_DEPENDENCY_FAILURE`
- `VERIFY_BACKUP_RESTORE`
- `VERIFY_RECOVERY_PATH`
- `REQUEST_HUMAN_APPROVAL`
- `ABSTAIN`

## Model selection policy

Start with the lowest-cost supported model that can plausibly handle structured planning. Check Adaption's live model list immediately before training. A prior plan proposed Qwen 3.5 4B SFT/LoRA, but this is not a guarantee that the model remains available or that the account's credit balance covers training. If unavailable, compare current supported models and document the change.

## Serving

Expose a provider-neutral interface. The local product should work in deterministic-only mode if the model provider is unavailable. Model output must be schema-validated and policy-checked.
