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
| DREVK scenario manifests (`scenarios/s1`, `scenarios/s2`, `scenarios/s3`, `scenarios/s4`) | synthetic defensive scenario fixtures (task/tool/artifact/network/recovery descriptions) | repo licence (see LICENSE-NOTE.md) | all splits | deterministic simulator oracle (never LLM judge) |
| Simulator event journals (evidence.jsonl) | synthetic events with evidence IDs, hashes, sources | repo licence | all splits | hash-chained journal verification + deterministic oracle |
| Verifier outputs (DSSE/in-toto, offline Ed25519 fixtures) | synthetic artifact verification results | repo licence | all splits | offline deterministic verifier recomputation |
| Graph nodes/edges | synthetic dependency topology | repo licence | all splits | graph builder + graph validation |
| Prompt/completion pairs | model input/output derived from evidence package and deterministic plan templates | repo licence | train/validation/test (test sealed) | schema/evidence/action validators + oracle label cross-check |

Notes:

- All data is synthetic; no real customer data, production telemetry, external targets or third-party incident logs are included.
- Rows whose oracle result is `FAIL` are skipped and recorded in the manifest `skipped_cases`.
- The final test split is sealed and must not be uploaded to training/adaptation.
- A final dataset licence has not been selected; see LICENSE-NOTE.md before redistribution.
