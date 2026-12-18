# Acceptance Criteria and Definition of Done

## Product-level acceptance

- [ ] Fresh clone can be installed using documented steps.
- [ ] `drevk init` creates a project configuration without secrets.
- [ ] `drevk scan` reads supported local manifests and labels inferred edges.
- [ ] `drevk plan` produces schema-valid output or an explicit abstention.
- [ ] Invalid evidence references are rejected.
- [ ] Unknown action names are rejected.
- [ ] Sandbox runner only executes registered actions.
- [ ] No scenario can target external infrastructure by default.
- [ ] Oracle outcome is distinguishable from model assessment.
- [ ] HTML/JSON report identifies sources and evidence IDs.
- [ ] One scenario can be replayed from a clean environment.

## Model acceptance

- [ ] Base model is evaluated before training.
- [ ] Same held-out inputs are used for base and adapted model.
- [ ] Dataset split is by scenario template/environment, not random rows alone.
- [ ] JSON validity is measured.
- [ ] Classification macro-F1 is measured.
- [ ] Evidence precision/recall is measured.
- [ ] Test-plan validity is measured by deterministic validator.
- [ ] Abstention quality is measured.
- [ ] Policy-violation rate is measured.
- [ ] All failed/ambiguous cases are retained for analysis.
- [ ] Performance statements in README/model card link to reproducible results.

## Security acceptance

- [ ] Secrets are absent from source, fixtures and published data.
- [ ] Model cannot directly execute arbitrary commands.
- [ ] Network tests run inside controlled local test networks.
- [ ] Signed artifact test includes valid and invalid cases.
- [ ] Provenance is checked independently of signature.
- [ ] Agent/task identity is not inferred from an untrusted prompt.
- [ ] Evidence records have integrity checks.
- [ ] Production endpoints are not scanned or mutated.
- [ ] Destructive or state-changing tests require explicit human approval.

## Release acceptance

- [ ] Licence is selected and third-party notices included.
- [ ] Model base-model and adapter licence compatibility checked.
- [ ] Dataset provenance/licence documented.
- [ ] Model card complete.
- [ ] Hugging Face artifact loads in a clean environment.
- [ ] Kaggle notebook executes from top to bottom or explains required inputs.
- [ ] GitHub Action uses least privilege and pinned action revisions.
- [ ] Security review findings are resolved or documented.
- [ ] No fake claims, fabricated metrics or unverified badges.
