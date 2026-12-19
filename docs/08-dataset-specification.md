# DREVK-TrustTraces Dataset Specification

## Purpose

Train and evaluate the specialist model on structured, evidence-grounded incident-to-rehearsal tasks.

## Implemented dataset generator (status)

The local deterministic dataset generator lives in `internal/dataset` (CLI: `drevk dataset generate`, validator: `drevk dataset validate`). It:

- Runs every scenario case through the deterministic simulator, using the in-process embedded lab and a fixed logical start time.
- Keeps only cases whose oracle result is `PASS` or `NEEDS_HUMAN_REVIEW` with all assertions passed. Cases whose oracle returns `FAIL` are skipped and recorded in the manifest (`skipped_cases`).
- Produces `train.jsonl`, `validation.jsonl`, `test.jsonl`, `ground-truth.jsonl`, `manifest.json`, and `data-card.md` under the output directory.
- Splits by near-duplicate scenario template key (deterministic hash ordering, 70/15/15). The test split is sealed and must not be uploaded to training/adaptation.
- Writes byte-identical outputs for identical inputs (verified by reproducibility test).

Current row count: 17 (13 train, 2 validation, 2 test). The illustrative 2,400-row target is not met.

### Known limitations (current implementation)

- 4 of 21 scenario cases are excluded because their deterministic oracle result is FAIL (s4-c2-shared-dependency-path, s4-c3-data-integrity-mismatch, s4-c4-invalid-recovery-provenance, s4-c6-policy-network-timing-breach); they are recorded in `manifest.skipped_cases` as valid negative security/recovery outcomes with well-defined ground truth classifications.
- S5 scenario family (MCP authorization boundary violations and tool identity spoofing) is designed and ready for simulator integration; 3 scenarios with `expected_classification: IDENTITY_OR_DELEGATION_VIOLATION` are prepared but the simulator runner `runS5` requires additional integration work. The oracle `evaluateS5` function is implemented and would produce `FAIL` oracle results for these cases, consistent with their ground truth.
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

Feasibility note: the target of ~2,400 rows requires about 1,223 additional scenario templates beyond the 21 current cases. Each new template needs a scenario manifest, simulator events, a deterministic plan template, and an oracle case; that work is deferred to a separate scenario-expansion milestone. Rows are only emitted for cases whose oracle result is PASS or NEEDS_HUMAN_REVIEW with all assertions passed.

## Authoritative label generation

1. Create a scenario manifest with a known injected condition.
2. Run it in the isolated simulator.
3. Capture observed event and verifier outputs.
4. Ask the deterministic oracle to calculate expected state.
5. Build a normalized evidence package.
6. Generate the expected JSON response from controlled scenario rules/templates.
7. Run automated schema, evidence-reference and action-allowlist validation.
8. Human-review ambiguous and compound cases.

The language model must not be the authority for ground-truth labels.

## Train/validation/test split

Preferred initial split for 2,400 rows:
- Train: 1,800.
- Validation: 300.
- Test: 300.

Split by scenario template, topology family, service composition and fault seed. Do not randomly split adjacent variants of the same template across sets. Keep final test inputs sealed until the model and evaluation protocol are frozen.

## Row format

Required columns:
- `prompt`: full evidence package and instruction.
- `completion`: exact JSON response.
- `case_id`: stable identifier (metadata, not necessarily model input).
- `scenario_family`: label for analysis.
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
- Timestamps, units, IDs and digests preserved exactly.

## Data card requirements

Document source, generation process, simulator versions, scenario coverage, known limitations, licences, privacy/redaction, split strategy and intended use.
