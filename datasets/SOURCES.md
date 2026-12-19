# Dataset Sources and Provenance Register

For every row family or source, record:

- Source name and URL.
- Retrieval date/version.
- Licence/terms and redistribution permission.
- Whether data is synthetic, public, or contributed.
- Transformation performed.
- Sensitive-data review.
- Whether it is used for train, validation or test.
- Ground-truth generation method.

Default MVP source: DREVK's own synthetic, simulator-generated events. Do not use real incident logs or customer telemetry without explicit permission and a documented lawful basis. A public incident postmortem may be used as inspiration for a scenario, but its text/data licence and accuracy must be checked before redistribution.

## DREVK-TrustTraces source register (current implementation)

| Source | Data | Licence | Used for | Ground-truth method |
|---|---|---|---|---|
| DREVK scenario manifests (`scenarios/s1`, `scenarios/s2`, `scenarios/s3`, `scenarios/s4`, `scenarios/s5`) | synthetic defensive scenario fixtures (task/tool/artifact/network/recovery/MCP-delegation descriptions) | Apache-2.0 (see LICENSE) | all splits (S5 train only) | deterministic simulator oracle (never LLM judge) |
| Simulator event journals (evidence.jsonl) | synthetic events with evidence IDs, hashes, sources | repo licence | all splits | hash-chained journal verification + deterministic oracle |
| Verifier outputs (DSSE/in-toto, offline Ed25519 fixtures) | synthetic artifact verification results | repo licence | all splits | offline deterministic verifier recomputation |
| Graph nodes/edges | synthetic dependency topology | repo licence | all splits | graph builder + graph validation |
| Prompt/completion pairs | model input/output derived from evidence package and deterministic plan templates | repo licence | train/validation/test (test = frozen public fixture) | schema/evidence/action validators + oracle label cross-check |

Notes:

- All data is synthetic; no real customer data, production telemetry, external targets or third-party incident logs are included.
- Adverse rows whose declared expected outcome is `FAIL` under `drevk.expected-outcome.v1` are accepted as valid diagnostic records only when the observed oracle result matches and independent diagnostic validation passes; unexpected FAIL or failed validation is recorded in the manifest `rejected_cases` with an exact reason. Current clean dataset: 24 accepted, 0 rejected, with 7 valid expected-FAIL rows.
- The final test split is frozen to the two pre-M4 baseline cases (`s1-c1-benign`, `s2-c4-missing-provenance`) and must not be uploaded to training/adaptation. All 17 pre-M4 record payloads remain byte-identical; the two test rows are byte-identical and in place.
- Source fixtures: Apache-2.0. Generated dataset rows: CC BY 4.0 (see LICENSE and datasets/release/MANIFEST.json).
