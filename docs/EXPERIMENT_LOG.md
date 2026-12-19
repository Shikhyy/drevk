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

### Local M3 Experiments
- Dataset size: 17 rows (13 train / 2 validation / 2 test)
- 4 oracle-FAIL cases analyzed as valid negative examples with well-defined ground truth
- All 21 scenario cases (S1–S4) covered
- Generator produces byte-identical outputs (reproducibility verified)
- Strict validator catches schema/evidence/graph/action/label violations
- Fuzz targets added for template normalization and secret scanning

### S5 Scenario Family (design only, not yet integrated)
- Family: `s5-tool-delegation`
- 3 scenarios designed: s5-c1-unauthorized-delegation, s5-c2-missing-mcp-permission, s5-c3-tool-identity-spoofing
- All have `expected_classification: IDENTITY_OR_DELEGATION_VIOLATION`
- Oracle `evaluateS5` function implemented
- Simulator runner `runS5` designed but integration pending due to Go variable scoping issues
- Scenarios would teach DREVK to identify MCP authorization failures and tool identity spoofing
- Diagnostic completions would explain the evidence and recommend safe handling (reject unauthorized delegation)

### Expected runbook stages (after adaptation succeeds)
- **Stage 5**: Base baseline evaluation on frozen validation/set
- **Stage 6**: `recommend_autoscientist_hyperparameters` call
- **Stage 7**: `create_autoscientist_run` (spends additional credits)

## Dataset Statistics
- Total scenario cases: 21 (S1–S4; S5 designed but not integrated)
- Valid PASS rows: 17 (13 train / 2 validation / 2 test)
- Skipped oracle-FAIL cases: 4 (with well-defined ground truth classifications)
- Test split: Sealed — must not be uploaded to Adaption
- Classifications present: AGENT_INPUT_MANIPULATION, ARTIFACT_SIGNATURE_FAILURE, BENIGN, BUILD_PROVENANCE_FAILURE, INSUFFICIENT_EVIDENCE, NETWORK_POLICY_VIOLATION, TOOL_INTEGRITY_MISMATCH
- Reproducibility: Byte-identical outputs verified

## S5 Scenario Family Details (designed, not yet integrated)
| Scenario ID | Expected Classification | Failure Mode |
|---|---|---|
| s5-c1-unauthorized-delegation | IDENTITY_OR_DELEGATION_VIOLATION | Tool forged via MCP delegation |
| s5-c2-missing-mcp-permission | IDENTITY_OR_DELEGATION_VIOLATION | Missing MCP authorization token |
| s5-c3-tool-identity-spoofing | IDENTITY_OR_DELEGATION_VIOLATION | Tool descriptor spoofing |

S5 scenarios would exercise:
- MCP authorization boundary violations
- Tool identity spoofing via forged descriptors
- Policy broadening and external network path introduction
- RTO/RPO violations in recovery contexts
- Classification: IDENTITY_OR_DELEGATION_VIOLATION (new taxonomy entry)
