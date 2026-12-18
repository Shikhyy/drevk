# DREVK-Bench: Benchmark and Evaluation Protocol

## Benchmark objective

Measure whether a model can interpret cross-plane incident evidence and propose safe, valid sandbox rehearsals, and whether the complete DREVK system improves security/resilience outcomes.

## Benchmark tiers

### Tier A — Model reasoning
- Classification macro-F1.
- Affected-node precision/recall/F1.
- Failure-path edge precision/recall.
- Evidence-reference precision/recall.
- JSON/schema validity.
- Allowed-action accuracy.
- Abstention precision/recall.

### Tier B — Plan validity
- Percentage of plans accepted by deterministic validators.
- Unsupported evidence-reference rate.
- Unsupported asset/action rate.
- Policy violation rate.
- Human-approval requirement accuracy.

### Tier C — System outcome
- Correct attack/incident containment in sandbox.
- Recovery-test completion.
- Recovery postcondition success.
- Benign task completion (security/utility balance).
- False-positive block rate.
- End-to-end test runtime and resource overhead.

## Baselines

1. Deterministic rules-only system.
2. Original base model.
3. Adapted DREVK model.
4. Base model plus deterministic validator.
5. Adapted model plus deterministic validator and sandbox oracle.

The model-only and full-system results must be reported separately. Do not attribute deterministic verifier performance to the model.

## Evaluation protocol

- Freeze dataset and scenario manifests before final evaluation.
- Use identical model inputs for base and adapted model.
- Pin model revisions and inference parameters.
- Record prompts, outputs, timestamps and software versions.
- Use deterministic scoring where possible.
- Use human review for ambiguous evidence/utility cases.
- Report confidence intervals where sample size permits.
- Publish per-family results and confusion matrices.
- Report failures and negative results.

## Leakage controls

- Split by scenario template and environment.
- Keep exact and near-duplicate variants in one split.
- Do not use final test examples in Invent, Adaptive Data, AutoScientist or prompt tuning.
- Keep benchmark answer keys unavailable to model prompts.
- Version the test set and evaluator.

## Success criteria

No arbitrary score target is promised. Before training, define minimum useful effect sizes with the available test size. A positive result requires a statistically and practically meaningful improvement on at least one primary model metric without unacceptable regression in evidence precision, benign task completion or unsafe-plan rate.

## Reproducibility package

- Dataset manifest and permissible data.
- Simulator version.
- Scenario configuration.
- Oracle output.
- Base/adapted model revision.
- Evaluation code and environment lockfiles.
- Raw predictions with secrets removed.
- Metrics script and report.
