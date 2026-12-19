# Datasets

This folder is for versioned manifests and documentation, not for committing sensitive raw traces.

Expected local layout (generated files may be gitignored):

```text
datasets/
  README.md
  SOURCES.md
  manifests/
    drevk-trusttraces-1.0.json
  generated/
    train.jsonl
    validation.jsonl
    test.jsonl
    ground-truth.jsonl
    manifest.json
    data-card.md
```

Generate with:

```bash
drevk dataset generate --out datasets/generated
```

Validate with:

```bash
drevk dataset validate --dir datasets/generated --plan-schema schemas/drevk-plan.schema.json --record-schema schemas/training-record.schema.json
```

The `test` split is sealed: keep it out of training, prompt tuning, Invent, Adaptive Data and AutoScientist.

Do not commit `train.jsonl`, `validation.jsonl` or `test.jsonl` until you have checked for secrets, licences and privacy. The final test set should be private/sealed during development.

## Adaption integration status

The full Adaption workflow is documented in `setup/ADAPTION-TRAINING-RUNBOOK.md`.
Completed: dataset `c7ffa339-f951-43c0-a6ca-8c94a70b8a65` (1,266 rows,
raw import) and AutoScientist run `5d62000e-c907-460c-bb3a-df43d3e02385`
(Qwen3.5-4B LoRA, succeeded, win-rate 0.8931). Adaptive Data augmentation
was audited and rejected — see `research/adaption-audit/AUDIT.md`. Any
further credit-consuming step still requires explicit user approval with
cost estimates first. Release manifests: `datasets/release/`.
