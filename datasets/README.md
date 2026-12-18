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
