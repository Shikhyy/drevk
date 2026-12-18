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
```

Do not commit `train.jsonl`, `validation.jsonl` or `test.jsonl` until you have checked for secrets, licences and privacy. The final test set should be private/sealed during development.
