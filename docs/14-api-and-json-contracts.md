# API and JSON Contracts

## Model request

```json
{
  "schema_version": "dre-v1",
  "task": "incident_to_rehearsal_plan",
  "incident": {},
  "graph_slice": {},
  "agent_evidence": [],
  "network_evidence": [],
  "crypto_evidence": [],
  "policy": {},
  "allowed_actions": []
}
```

## Model response

See `schemas/drevk-plan.schema.json` for the initial JSON Schema.

## Evidence reference rule

Every `evidence_refs` value must match an evidence ID in the request. The validator rejects invented IDs.

## Node reference rule

Every affected asset must exist in the supplied graph slice.

## Action rule

Every action must belong to the versioned allowlist. The runner maps each action enum to a fixed implementation. Never pass model-generated shell commands through to a shell.

## Status vocabulary

Classification is distinct from execution status. Use:
- `classification`: model assessment.
- `plan_validation`: deterministic validation result.
- `execution_status`: sandbox execution state.
- `oracle_result`: ground-truth test outcome.

Allowed oracle result: `PASS`, `FAIL`, `UNKNOWN`, `NEEDS_HUMAN_REVIEW`.

## Dataset CLI

The dataset generator and validator are CLI commands (see `internal/dataset` and the dataset spec, `docs/08-dataset-specification.md`):

```bash
drevk dataset generate --out datasets/generated
drevk dataset validate --dir datasets/generated --plan-schema schemas/drevk-plan.schema.json --record-schema schemas/training-record.schema.json
```

Generated dataset files: `train.jsonl`, `validation.jsonl`, `test.jsonl`, `ground-truth.jsonl`, `manifest.json`, `data-card.md`. Record and plan JSON are validated against `schemas/training-record.schema.json` and `schemas/drevk-plan.schema.json`. Ground-truth diagnostic metadata distinguishes expected outcome/contract/source, observed outcome, expected classification, expected decision, diagnostic completion and `drevk.diagnostic.v1` validation; rejected cases stay in `manifest.rejected_cases` with exact reasons, never in split rows. `drevk dataset validate` prints row/split/rejection counts, family/classification/outcome distributions, diagnostic validation counts, duplicate and evidence-reference checks, leakage audit and file hashes.
