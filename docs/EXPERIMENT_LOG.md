# Experiment Log

## Adaption Runs (completed)
### Run 1: Seed dataset generation
- **Run ID**: `900155b6-3873-4647-affe-2c6dbee37796`
- **Type**: `generate_dataset`, instruction_dataset
- **Parameters**: 75 rows, domains `technology.cybersecurity` + `technology.cloud_computing`
- **Status**: `succeeded`
- **Rows generated**: 13
- **Credits consumed**: 8

### Run 2: Train adaptation
- **Run ID**: `b018a1ec-67e5-46d2-bbe0-05634470a2ca`
- **Type**: `run_dataset_adaptation`
- **Parameters**: 13 rows (train.jsonl), prompt/completion column mapping, no translation/localization
- **Status**: `succeeded`
- **Rows adapted**: 13
- **Credits consumed**: 1

### Credit tracking
- **Authorized maximum**: 70 credits
- **Cumulative actual**: 9 credits (as of 2026-12-19)
- **Remaining**: 61 credits
- **Threshold for notification**: 55-60 credits consumed

### Local M3 baseline (pre-M4 finalization)
- Dataset size: 17 rows (13 train / 2 validation / 2 test)
- 4 S4 oracle-FAIL cases were skipped and recorded in `manifest.skipped_cases`
- S5 design was not yet integrated
- Generator produced byte-identical outputs (reproducibility verified)
- Strict validator caught schema/evidence/graph/action/label violations
- Fuzz targets added for template normalization and secret scanning

### Local M4 finalization (2026-12-19)
- Dataset size: 24 accepted rows, 0 rejected (18 train / 4 validation / 2 test)
- All 24 scenario cases (S1–S5) are accepted; the 7 previously skipped S4/S5 adverse cases are now valid diagnostics with expected FAIL and observed FAIL
- All 17 pre-M4 record payloads remain byte-identical (individual record hashes checked)
- Sealed `test.jsonl` remains exactly `s1-c1-benign` and `s2-c4-missing-provenance`, byte-identical to baseline (`sha256:3a65f961df3db49a9d8e6a18f517d5aa4efd09618f47b306e378aac3483df5ea`)
- Versioned expected-outcome contract `drevk.expected-outcome.v1` stored in scenario metadata; legacy `drevk.legacy-outcome.v1` handles pre-M4 records and never authorizes FAIL
- Independent diagnostic validation `drevk.diagnostic.v1`: 24 valid, 0 invalid
- Family distribution: s1 4, s2 7, s3 4, s4 6, s5 3
- Family-aware split isolation: S3 validation, S4 train, S5 train (all 3 together, none in test); only frozen sealed baseline s1/s2 cases remain in test across family boundary
- Classification distribution: AGENT_INPUT_MANIPULATION 1, ARTIFACT_SIGNATURE_FAILURE 5, BENIGN 6, BUILD_PROVENANCE_FAILURE 2, IDENTITY_OR_DELEGATION_VIOLATION 3, INSUFFICIENT_EVIDENCE 1, NETWORK_POLICY_VIOLATION 2, RECOVERY_PATH_FAILURE 3, TOOL_INTEGRITY_MISMATCH 1
- Expected outcomes: FAIL 7, PASS_OR_NEEDS_HUMAN_REVIEW 17; observed outcomes: FAIL 7, PASS 15, NEEDS_HUMAN_REVIEW 2
- Rejection-path tests only mutate synthetic fixtures offline; generator records rejected cases in `manifest.rejected_cases` with exact reasons. No rejected cases exist in the current clean dataset
- S4 reconciliation: no YAML/oracle/evidence classification mismatch and no taxonomy migration required. s4-c2/c3/c6 derive RECOVERY_PATH_FAILURE; s4-c4 derives ARTIFACT_SIGNATURE_FAILURE with decision reject-recovery-path.
- No paid Adaption operations were launched during this milestone (credits unchanged at 9/70).

## Dataset Statistics
- Total scenario cases: 24 (S1 4, S2 7, S3 4, S4 6, S5 3)
- Accepted rows: 24 (18 train / 4 validation / 2 sealed test)
- Rejected cases: 0
- Valid adverse diagnostics (expected FAIL): 7
- Test split: Sealed, frozen baseline two cases only — must not be uploaded to Adaption
- Manifest file hashes (generated with default logical clock): see final `drevk dataset validate` output; `test.jsonl` is `sha256:3a65f961df3db49a9d8e6a18f517d5aa4efd09618f47b306e378aac3483df5ea`
- Reproducibility: Byte-identical outputs verified across two independent generation runs

## S5 Scenario Family Details (integrated)
| Case ID | Expected Classification | Injected Condition | Observed Outcome |
|---|---|---|---|
| s5-c1-unauthorized-delegation | IDENTITY_OR_DELEGATION_VIOLATION | forged tool descriptor / unauthorized delegation | FAIL (diagnostic valid) |
| s5-c2-missing-mcp-permission | IDENTITY_OR_DELEGATION_VIOLATION | missing MCP authorization token | FAIL (diagnostic valid) |
| s5-c3-tool-identity-spoofing | IDENTITY_OR_DELEGATION_VIOLATION | tool identity spoofing | FAIL (diagnostic valid) |

S5 exercises:
- MCP authorization boundary violations
- Tool identity spoofing via forged descriptors
- Shared recovery controls alongside a synthetic delegation observation
- Classification: IDENTITY_OR_DELEGATION_VIOLATION (derived from failed `tool-delegation-authorized` evidence)

### Expected runbook stages (after explicit approval)
- **Stage 5**: Base baseline evaluation on frozen validation set — done (hosted Qwen3.5-397B, `metrics/*-v2.json`)
- **Stage 6**: `recommend_autoscientist_hyperparameters` call — superseded by direct run config
- **Stage 7**: `create_autoscientist_run` — done

## M5 — Variant corpus, AutoScientist training, evaluation (2026-12-19)

### Dataset v2
- `research/variant-gen/gen_variants.py` produces oracle-safe parameter
  variants into `scenarios-v2` (s1/s2/s4/s5 families; s3 stays canonical —
  it overlaps the frozen evaluation set).
- `drevk dataset generate --scenarios scenarios-v2` → 1,692 accepted
  rows, 0 rejected; `build_splits.py` → 1,266 train / 4 val / 420
  eval-extra / 2 frozen test.
- Adaptive Data augmentation audited and rejected: 98% of augmented rows
  violated the `dre-v1` contract (`research/adaption-audit/AUDIT.md`);
  corpus imported raw.

### Training
- Dataset `c7ffa339-f951-43c0-a6ca-8c94a70b8a65` ("drevk-m4-train-v3",
  1,266 rows, prompt/completion).
- AutoScientist run `5d62000e-c907-460c-bb3a-df43d3e02385`:
  Qwen/Qwen3.5-4B, LoRA r16/α32/dropout 0, 1 epoch, lr 5e-5 cosine,
  warmup 0.03, batch=max, train_on_inputs=false. Status `succeeded`
  (~22 min), best win-rate **0.8931** (target 0.70), final loss ≈ 0.011.
  Adapter published to HF + Kaggle.

### Evaluation (corrected harness)
- Baseline: hosted Qwen3.5-397B via Adaption inference API; frozen-6 +
  held-out-24 predictions saved under `metrics/`; 4 truncated rows
  re-fetched with `--max-tokens 16384`.
- Harness v2 fixes: predicted-class distribution counting, vacuous
  `all([])` safe-action pass, alternate evidence field names,
  JSON-parse vs dre-v1-schema validity separation, per-class P/R/F1,
  decision-proxy labeling. 19 unit tests.
- Rescored metrics (`metrics/*-v2.json`): baseline JSON parse ≈1.0 but
  dre-v1 schema-valid 0.0, classification 0.0 on both sets — the untuned
  model does not emit the contract.
- Known limitation: no served endpoint for the fine-tuned adapter or an
  untuned 4B, so no controlled base-vs-adapter comparison exists; the
  platform win-rate is reported separately and never mixed with harness
  metrics.

### Dataset v3 regeneration (class-coverage improvement, not yet trained)

- `gen_variants.py` gained an oracle-safe `mutate_s2` (approved-signer/
  builder pools + reference-artifact tag; digests, signatures and the
  in-toto payload are never touched).
- First mutator revision produced 376 exact-duplicate prompts (mutation
  space smaller than variant count); pools widened to 10 identities and
  the reference tag varied — validator now passes clean.
- `drevk dataset generate --scenarios scenarios-v2` → **2,526 rows,
  0 rejected**; `dataset validate` → valid, 0 duplicate issues, sealed
  test hash unchanged (`sha256:3a65f961…`).
- `build_splits.py` → 2,100 train / 420 eval-extra / 4 val / 2 test.
- Train class coverage improves sharply: ARTIFACT_SIGNATURE_FAILURE 700,
  BUILD_PROVENANCE_FAILURE 140, INSUFFICIENT_EVIDENCE ~140 (was 0–1);
  NETWORK_POLICY_VIOLATION, DEPENDENCY_UNAVAILABLE and
  COMPOUND_INCIDENT remain uncovered.
- **v3 is not the released corpus**: the published adapter was trained on
  the v2 splits (`datasets/release/`), so v3 awaits a future approved
  training run before any release-manifest update.
