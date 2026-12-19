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

## M4 — Adaption experiment ✅
- Seed dataset (75 rows, instruction_dataset): Launched, status `succeeded`, 13 rows
- Train adaptation (13 rows, prompt/completion): Launched, status `succeeded`, 13 rows
- Total credits used: 9 / 70 (≈13%)
- Remaining budget: 61 credits
- Both existing runs completed successfully

## M5 — Variant corpus, AutoScientist training and evaluation ✅
- `research/variant-gen/gen_variants.py` generates oracle-safe parameter
  variants; `scenarios-v2` corpus regenerated deterministically.
- Dataset v2: 1,692 accepted rows, 0 rejected; family-aware splits;
  1,266-row training upload (`drevk-m4-train-v3`, Adaption dataset
  `c7ffa339-f951-43c0-a6ca-8c94a70b8a65`). Adaptive Data augmentation was
  audited and rejected (`research/adaption-audit/AUDIT.md`).
- AutoScientist run `5d62000e-c907-460c-bb3a-df43d3e02385`
  (Qwen/Qwen3.5-4B, LoRA r16/α32, 1 epoch, lr 5e-5 cosine): `succeeded`,
  best win-rate 0.8931 (platform target 0.70), download available.
- Adapter published: Hugging Face `shikhyy/drevk-qwen35-4b-diagnostic-lora`
  and Kaggle `adaption_drev-29cfcf28-722e-4b1c-8c1f-dffc640ce615`.
- Eval harness hardened (`research/eval-harness/evaluate.py` v2 + 19 unit
  tests): strict dre-v1 schema validation, per-class P/R/F1, honest
  safe-action/unsupported-claim accounting; baseline metrics rescored
  (`metrics/*-v2.json`).
- Outstanding: independent adapter evaluation through the harness
  (Adaption serves no fine-tuned checkpoints); class-coverage gaps
  (4 of 11 classes have zero training rows).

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
- Independent adapter evaluation (requires a served Qwen3.5-4B + adapter
  endpoint; see MODEL_CARD.md)
- Class-coverage improvement for under-represented classifications
- Release hardening: licensing, reproducibility manifests, CI security

## Recent Changes
- `docs/08-dataset-specification.md`: versioned expected-outcome and diagnostic contracts, 24-row split/distribution report, S4 classification reconciliation, corrected S5 status
- `docs/IMPLEMENTATION_STATUS.md`: milestone status, integrated S5 section, M5 training/eval status
- `docs/EXPERIMENT_LOG.md`: M4 finalization evidence and corrected S5 results
- `docs/17-roadmap.md`: updated status (M1–M4 local, S1–S5, 24 rows)
- Dataset: 24 accepted rows (18 train / 4 validation / 2 test), 0 rejected, sealed test preserved byte-for-byte
- All tests and `make check` green
