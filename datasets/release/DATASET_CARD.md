# DREVK-TrustTraces v2 — Dataset Card

## Summary

Oracle-labeled prompt/completion corpus for training a model to emit
`dre-v1` cross-plane security diagnostic plans. Every label comes from
the deterministic DREVK simulator oracle — no LLM judge, no human
annotation, no real incident data.

## Contents

| Artifact | Rows | Description |
|---|---|---|
| `drevk-v2-train.jsonl.gz` | 1,266 | Training split (prompt, completion, case_id) |
| `drevk-v2-eval-extra.jsonl.gz` | 420 | Held-out variant rows, never trained on |

Columns: `prompt` (dre-v1 evidence package JSON), `completion` (dre-v1
diagnostic plan JSON), `case_id` (scenario variant ID).

Companion fixtures in the repository: `submission/frozen-evaluation.jsonl`
(6 cases: 4 S3 frozen-validation + 2 frozen public test fixtures) and
`submission/eval-extra-sample.jsonl` (24 held-out cases).

## Provenance

- Scenario sources: `scenarios/` — 24 canonical cases across families
  S1–S5, all synthetic.
- Variants: `research/variant-gen/gen_variants.py` — oracle-safe parameter
  mutations only; structural identifiers held stable.
- Generation: `drevk dataset generate --scenarios scenarios-v2`;
  validation: `drevk dataset validate`.
- Splits: `research/eval-harness/build_splits.py` — family-aware,
  leakage-controlled.
- Exact commit, commands and artifact hashes: `MANIFEST.json` and
  `SHA256SUMS`.

## Known limitations

- **Class coverage is incomplete**: 4 of 11 advertised classifications
  have zero training rows; BUILD_PROVENANCE_FAILURE has 1. See
  `MANIFEST.json → training_class_coverage`.
- Variants mutate parameters, not scenario structure.
- The two test-fixture rows are public in the repository.

## License

CC BY 4.0 — see `../LICENSE.md`. Scenario sources: Apache-2.0.
