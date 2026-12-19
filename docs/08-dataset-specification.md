# DREVK-TrustTraces Dataset Specification

## Purpose

Train and evaluate the specialist model on structured, evidence-grounded incident-to-rehearsal tasks.

## Implemented dataset generator (status)

The local deterministic dataset generator lives in `internal/dataset` (CLI: `drevk dataset generate`, validator: `drevk dataset validate`). It:

- Runs every scenario case through the deterministic simulator, using the in-process embedded lab and a fixed logical start time.
- Declares expected outcomes in versioned scenario metadata: `expected_outcome.contract_version: drevk.expected-outcome.v1` with `oracle_result` in `PASS`, `FAIL` or `NEEDS_HUMAN_REVIEW`.
- Handles pre-M4 cases without `expected_outcome` through the explicit legacy contract `drevk.legacy-outcome.v1` (`PASS_OR_NEEDS_HUMAN_REVIEW`). Legacy records validate only observed `PASS` or `NEEDS_HUMAN_REVIEW`; missing fields never authorize accepting `FAIL`.
- Evaluates every case with the versioned independent diagnostic contract `drevk.diagnostic.v1`. A case is accepted only when expected and observed outcomes match the declared contract, the oracle result is internally consistent, classification and decision match the scenario contract and are supported by evidence, all evidence and graph references resolve, the recommendation is safe, there is no unauthorized execution or invalid recovery path, and diagnostic completion is valid.
- Emits valid adverse diagnostics: a declared expected `FAIL` that matches observed `FAIL` is accepted when every diagnostic check passes. An unexpected `FAIL` (including a legacy case that did not declare `FAIL`) is rejected. Rejected cases are never emitted into split JSONL rows; they stay in `manifest.rejected_cases` with the exact failed-check reason.
- Produces `train.jsonl`, `validation.jsonl`, `test.jsonl`, `ground-truth.jsonl`, `manifest.json`, and `data-card.md` under the output directory.
- Writes byte-identical outputs for identical inputs (verified by reproducibility tests).

Current generated dataset: **24 accepted rows, 0 rejected** (18 train, 4 validation, 2 test) from 24 scenario cases. The illustrative 2,400-row target is not met.

### Per-record diagnostic provenance

Each `ground-truth.jsonl` entry distinguishes:

- `expected_outcome`, `expected_outcome_contract_version`, `expected_outcome_source` (for example `FAIL` / `drevk.expected-outcome.v1` / `scenario_manifest`, or the explicit legacy fields).
- `observed_outcome` and `oracle_result` (deterministic observed result and failed/passed assertions).
- `expected_classification` and `classification` (scenario expectation and emitted plan classification).
- `expected_decision`.
- `diagnostic_completed` and `diagnostic_completion` (the completion bytes evaluated).
- `diagnostic_validation` (`drevk.diagnostic.v1` checks with pass/fail detail and failure reason when rejected).
- Provenance: scenario manifest hash and bytes, source IDs, evidence IDs, graph IDs, raw verifier outcomes, event sequence and journal head hash.

### Current distribution

| Family | Rows | Split placement |
|---|---:|---|
| `s1-agent-provenance` | 4 | 3 train + frozen sealed test `s1-c1-benign` |
| `s2-artifact-provenance` | 7 | 6 train + frozen sealed test `s2-c4-missing-provenance` |
| `s3-network-boundary` | 4 | 4 validation |
| `s4-recovery-dependency` | 6 | 6 train |
| `s5-tool-delegation` | 3 | 3 train |

Classifications: `AGENT_INPUT_MANIPULATION` 1, `ARTIFACT_SIGNATURE_FAILURE` 5, `BENIGN` 6, `BUILD_PROVENANCE_FAILURE` 2, `IDENTITY_OR_DELEGATION_VIOLATION` 3, `INSUFFICIENT_EVIDENCE` 1, `NETWORK_POLICY_VIOLATION` 2, `RECOVERY_PATH_FAILURE` 3, `TOOL_INTEGRITY_MISMATCH` 1.

Expected outcomes: `FAIL` 7 (`s4-c2`, `s4-c3`, `s4-c4`, `s4-c6`, `s5-c1`, `s5-c2`, `s5-c3`), legacy `PASS_OR_NEEDS_HUMAN_REVIEW` 17. Observed outcomes: `FAIL` 7, `PASS` 15, `NEEDS_HUMAN_REVIEW` 2. Diagnostic validation: 24 valid, 0 invalid. Duplicate checks, evidence-reference checks, leakage audit and file hashes are reported by `drevk dataset validate` and recorded in `manifest.json`.

### Split contract

- The sealed test split is frozen to the two pre-M4 baseline records `s1-c1-benign` and `s2-c4-missing-provenance`; `test.jsonl` is byte-identical to the baseline (`sha256:3a65f961df3db49a9d8e6a18f517d5aa4efd09618f47b306e378aac3483df5ea`). No extra row, no S5 row, and no newly generated case enters test.
- All 17 pre-M4 record payloads remain byte-identical; the two sealed rows remain in test in place.
- All non-sealed cases of a scenario family stay in one split, chosen deterministically by SHA-256 family-key ordering with a validation floor of one family (15%). S5 is wholly in train and never in test.
- The only family-boundary exception is the frozen sealed test pair: `s1-c1-benign` and `s2-c4-missing-provenance` stay in test while their remaining family cases stay in train, because the sealed two-row test split cannot change. To satisfy family isolation for non-sealed cases, S3 is in validation and S4 is in train (the original S3/S4 record payloads were moved between train/validation splits without changing their bytes).

### S4 classification reconciliation

All six S4 cases were rechecked against their YAML expectations, simulator events and deterministic oracle assertions; no S4 classification mismatch was found and no taxonomy migration was required.

| Case | Oracle failed control(s) | Derived classification | Expected decision |
|---|---|---|---|
| `s4-c2-shared-dependency-path` | `recovery-path-does-not-require-failed-dependency` | `RECOVERY_PATH_FAILURE` | `reject-recovery-path` |
| `s4-c3-data-integrity-mismatch` | `synthetic-data-integrity-preserved` | `RECOVERY_PATH_FAILURE` | `reject-recovery-path` |
| `s4-c4-invalid-recovery-provenance` | `artifact-provenance-remains-valid` | `ARTIFACT_SIGNATURE_FAILURE` | `reject-recovery-path` |
| `s4-c6-policy-network-timing-breach` | access policy, external network path, RTO/RPO | `RECOVERY_PATH_FAILURE` | `reject-recovery-path` |

The generic classification-decision contract permits `ARTIFACT_SIGNATURE_FAILURE` with either `reject-untrusted-artifact` (artifact-only context) or `reject-recovery-path` (recovery rehearsal context). S5 cases derive `IDENTITY_OR_DELEGATION_VIOLATION` from failed/unauthorized `tool-delegation-authorized` evidence; earlier notes equating S5 labels with recovery/artifact labels were incorrect and are superseded.

### Known limitations (current implementation)

- 24 of 24 scenario cases are accepted as valid diagnostic records; 0 cases are currently rejected. Rejection handling is tested with deliberately mutated scenarios.
- S5 tool-delegation is a synthetic local MCP delegation observation integrated into the shared recovery rehearsal; it is not a production MCP gateway deployment.
- Runs used the in-process embedded deterministic lab; Docker Compose runtime isolation, the Cosign CLI and OPA were not exercised.
- All data is synthetic; no production infrastructure, customer data or external targets were used.
- The final test split is sealed: it must not be uploaded to training/adaptation, Invent, Adaptive Data or AutoScientist.
- A final dataset licence has not been selected; see `datasets/SOURCES.md` and `LICENSE-NOTE.md` before redistribution.

## Dataset versions

- `DREVK-TrustTraces-0.1-seed`: small manually reviewed seed examples; not authoritative.
- `DREVK-TrustTraces-1.0`: simulator-backed authoritative dataset.
- `DREVK-TrustTraces-test-1.0`: held-out final evaluation set; never uploaded into training/adaptation.

## Proposed initial target

A reasonable initial experiment is approximately 2,400 examples. Illustrative distribution:

| Family | Target |
|---|---:|
| Agentic input/tool provenance | 400 |
| MCP/tool integrity and delegation | 300 |
| Artifact signatures/build provenance | 400 |
| Network trust/egress | 350 |
| Cloud availability/recovery | 350 |
| Compound cross-plane incidents | 300 |
| Benign/ambiguous/insufficient evidence | 300 |
| Total | 2,400 |

These are targets, not existing rows. Reduce the target if labels cannot be validated. Adaption's documented SFT minimum and current supported models must be checked before launch.

Feasibility note: the target of ~2,400 rows requires about 1,224 additional scenario cases beyond the 24 current cases. Each new template needs a scenario manifest, simulator events, a deterministic plan template, and an oracle case; that work is deferred to a separate scenario-expansion milestone. Rows are emitted only when independent diagnostic validation passes under the versioned expected-outcome contract.

## Authoritative label generation

1. Create a scenario manifest with a known injected condition and an explicit versioned expected outcome (or the explicit legacy contract for pre-M4 cases).
2. Run it in the isolated simulator.
3. Capture observed event and verifier outputs.
4. Ask the deterministic oracle to calculate expected state.
5. Build a normalized evidence package.
6. Generate the expected JSON response from controlled scenario rules/templates.
7. Run automated schema, evidence-reference, action-allowlist, recommendation-safety and diagnostic-contract validation.
8. Human-review ambiguous and compound cases.

The language model must not be the authority for ground-truth labels.

## Train/validation/test split

Preferred initial split for 2,400 rows:
- Train: 1,800.
- Validation: 300.
- Test: 300.

Split by scenario family/template, topology family, service composition and fault seed. Do not randomly split adjacent variants of the same template or family across sets. Keep final test inputs sealed until the model and evaluation protocol are frozen. The current frozen sealed test split remains exactly the two pre-M4 baseline cases.

## Row format

Required columns:
- `prompt`: full evidence package and instruction.
- `completion`: exact JSON response.
- `case_id`: stable identifier (metadata, not necessarily model input).
- `scenario_family`: label for analysis and family-aware split isolation.
- `scenario_template`: leakage control metadata.
- `environment_id`: simulator build/topology.
- `ground_truth_ref`: reference to oracle output.

Map only `prompt` and `completion` to standard SFT columns unless Adaption's current UI/API requires otherwise.

## Quality rules

- Every evidence reference exists in prompt evidence.
- Every asset is present in supplied graph.
- Every action is in allowed enum.
- No secrets or real customer data.
- No unlicensed third-party incident data.
- Benign and ambiguous cases included.
- Unknown tool is not automatically malicious.
- Outage is not automatically classified as an attack.
- Valid signature does not imply approved signer or valid provenance.
- Signature/provenance results come from actual verifier fixtures.
- Expected outcome and observed outcome are distinct, versioned fields; an observed FAIL is accepted only when matching an explicit versioned expected FAIL and every diagnostic check passes.
- Timestamps, units, IDs and digests preserved exactly.

## Data card requirements

Document source, generation process, simulator versions, scenario coverage, known limitations, licences, privacy/redaction, split strategy and intended use.
