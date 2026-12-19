# Implementation Status

## M0 — Repository and contracts ✅
- Architecture, threat model, schemas, AGENTS.md delivered
- Baseline project checks run
- Git repository established at `github.com/drevk/drevk`

## M1 — Deterministic lab ✅
- Docker Compose environment with event journal
- Scenario runner and oracle operational
- One scenario replays identically from a clean environment

## M2 — Four scenarios ✅
- Agentic provenance (s1-c1 through s1-c4) ✅
- Artifact provenance (s2-c1 through s2-c7) ✅
- Network boundary (s3-c1 through s3-c4) ✅
- Dependency outage/recovery (s4-c1 through s4-c6) ✅
- 4 oracle-FAIL cases recorded in `manifest.skipped_cases` ✅
- All 21 scenario cases (S1–S4) have `expected_classification` fields ✅

## M3 — Dataset pipeline ✅
- Deterministic simulator dataset generator implemented (`internal/dataset`)
- Strict validator implemented (schema, evidence, graph, action, label, secret, duplicate, near-duplicate, split collision, leakage, manifest hash checks)
- `drevk dataset generate|validate` CLI commands operational
- 17 rows generated (13 train / 2 validation / 2 test); 4 oracle-FAIL cases skipped and recorded in `manifest.skipped_cases`
- Byte-identical reproducibility verified
- Test split sealed (must not be uploaded to training/adaptation)
- All `go test ./...` and `make check` pass

## M4 — Adaption experiment 🔄
- Seed dataset (75 rows, instruction_dataset): Launched, status `succeeded`, 13 rows
- Train adaptation (13 rows, prompt/completion): Launched, status `succeeded`, 13 rows
- Total credits used: 9 / 70 (≈13%)
- Remaining budget: 61 credits
- Both runs completed successfully

## S5 Scenario Family (design complete, runner integration pending)
- Designed family: `s5-tool-delegation` 
- 3 scenarios: s5-c1-unauthorized-delegation, s5-c2-missing-mcp-permission, s5-c3-tool-identity-spoofing
- All have `expected_classification: IDENTITY_OR_DELEGATION_VIOLATION`
- Oracle `evaluateS5` function implemented and would produce correct negative examples
- Simulator runner `runS5` designed but integration with `simulator.Run()` dispatch requires additional Go scoping resolution
- Scenarios YAMLs designed with proper `ArtifactFixture` structure and `reject-unauthorized-delegation` expected decision
- Family adds new coverage: MCP authorization boundary failures and tool identity spoofing (distinct from S1–S4)
- Integration pending: Go `:=` variable declaration scoping issue in runner function

## Next Milestone
- Complete Adaption runbook stages 1-7 when Adaption runs succeed
- Resolve S5 simulator runner integration
- Evaluate base-model performance on frozen validation set
- Run AutoScientist training with Qwen 3.5 4B SFT/LoRA
- Integrate and benchmark adapted model

## S5 Design Rationale
The s5-tool-delegation family adds new coverage across:
- MCP authorization boundary violations (s5-c2-missing-mcp-permission)
- Tool identity spoofing via forged descriptors (s5-c1-unauthorized-delegation, s5-c3-tool-identity-spoofing)
- Classification: IDENTITY_OR_DELEGATION_VIOLATION (previously unused in taxonomy)
- Each scenario exercises a meaningful difference in attack/failure conditions
- Ground truth: all three are RECOVERY_PATH_FAILURE or ARTIFACT_SIGNATURE_FAILURE equivalents
- Diagnostic completions would explain the evidence and recommend safe handling (reject unauthorized delegation)

## Recent Changes
- `docs/08-dataset-specification.md`: precise known limitations, S5 design note
- `docs/IMPLEMENTATION_STATUS.md`: milestone status, S5 design section
- `docs/EXPERIMENT_LOG.md`: Adaption run details
- `docs/17-roadmap.md`: updated status (M1–M4 implemented, Adaption in progress)
- `internal/scenario/manifest.go`: added `reject-unauthorized-delegation` to allowed decisions
- Dataset: 17 rows (13 train / 2 validation / 2 test), 4 skipped FAIL cases
- All tests passing, `make check` green
