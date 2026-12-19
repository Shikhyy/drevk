# Implementation Status

## M0 — Repository and contracts ✅
- Architecture, threat model, schemas, AGENTS.md delivered
- Baseline project checks run
- Git repository established at `github.com/drevk/drevk`

## M1 — Deterministic lab ✅
- Docker Compose environment with event journal
- Scenario runner and oracle operational
- One scenario replays identically from a clean environment

## M2 — Scenarios ✅
- Agentic provenance (`s1-c1` through `s1-c4`) ✅
- Artifact provenance (`s2-c1` through `s2-c7`) ✅
- Network boundary (`s3-c1` through `s3-c4`) ✅
- Dependency outage/recovery (`s4-c1` through `s4-c6`) ✅
- Tool delegation (`s5-c1` through `s5-c3`) ✅
- All 24 scenario cases have explicit expected classification/decision metadata; the seven adverse cases also declare `expected_outcome: {contract_version: drevk.expected-outcome.v1, oracle_result: FAIL}` ✅

## M3 — Dataset pipeline ✅
- Deterministic simulator dataset generator implemented (`internal/dataset`)
- Versioned expected-outcome contract `drevk.expected-outcome.v1` in scenario metadata; explicit legacy contract `drevk.legacy-outcome.v1` that never authorizes FAIL
- Independent per-case diagnostic contract `drevk.diagnostic.v1` validates expected/observed outcome match, oracle consistency, classification/decision contracts and evidence support, evidence/graph references, recommendation safety, unauthorized execution/invalid recovery paths and diagnostic completion
- Rejected cases are retained in `manifest.rejected_cases` with exact reasons rather than forcing acceptance
- Strict validator covers schemas, evidence/graph/action references, labels, diagnostics, rejected-case manifest, secrets, duplicates, near-duplicates, family split isolation, sealed test invariants, leakage, manifest hashes and report distributions
- `drevk dataset generate|validate` CLI commands operational
- 24 rows accepted (18 train / 4 validation / 2 test), 0 rejected; 7 valid expected-FAIL adverse diagnostics accepted
- Original 17 pre-M4 record payloads are byte-identical; sealed `test.jsonl` is exactly the frozen two baseline rows, byte-identical (`sha256:3a65f961df3db49a9d8e6a18f517d5aa4efd09618f47b306e378aac3483df5ea`)
- Byte-identical reproducibility verified
- Test split sealed (must not be uploaded to training/adaptation)
- All `go test ./...` and `make check` pass

## M4 — Adaption experiment 🔄
- M4 dataset finalization complete locally; no new paid Adaption operations were launched
- Seed dataset (75 rows, instruction_dataset): Launched, status `succeeded`, 13 rows
- Train adaptation (13 rows, prompt/completion): Launched, status `succeeded`, 13 rows
- Total credits used: 9 / 70 (≈13%)
- Remaining budget: 61 credits
- Both existing runs completed successfully; no AutoScientist training run has completed yet

## S5 Scenario Family ✅ (integrated)
- Family: `s5-tool-delegation`
- Cases: `s5-c1-unauthorized-delegation`, `s5-c2-missing-mcp-permission`, `s5-c3-tool-identity-spoofing`
- All declare `expected_classification: IDENTITY_OR_DELEGATION_VIOLATION` and expected outcome `FAIL` under `drevk.expected-outcome.v1`
- Simulator runner is integrated through the shared recovery rehearsal plus a synthetic `tool.descriptor.evaluated` MCP delegation observation
- Deterministic oracle evaluates shared recovery postconditions plus `tool-delegation-authorized`, decision and classification assertions
- All three cases are valid accepted diagnostics in train; none is in validation/test
- Family adds MCP authorization boundary failures and forged tool-descriptor coverage distinct from S1–S4
- Earlier notes that S5 was pending integration or had RECOVERY_PATH_FAILURE/ARTIFACT_SIGNATURE_FAILURE labels are superseded

## Next Milestone
- Complete Adaption runbook stages 1-7 when Adaption runs succeed
- Evaluate base-model performance on frozen validation set
- Run AutoScientist training with Qwen 3.5 4B SFT/LoRA (only after explicit cost approval)
- Integrate and benchmark adapted model

## Recent Changes
- `docs/08-dataset-specification.md`: versioned expected-outcome and diagnostic contracts, 24-row split/distribution report, S4 classification reconciliation, corrected S5 status
- `docs/IMPLEMENTATION_STATUS.md`: milestone status, integrated S5 section
- `docs/EXPERIMENT_LOG.md`: M4 finalization evidence and corrected S5 results
- `docs/17-roadmap.md`: updated status (M1–M4 local, S1–S5, 24 rows)
- Dataset: 24 accepted rows (18 train / 4 validation / 2 test), 0 rejected, sealed test preserved byte-for-byte
- All tests and `make check` green
