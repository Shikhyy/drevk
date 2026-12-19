# Adaption Training Runbook for DREVK

> **Status (2026-12-19):** stages through 8 are complete — dataset
> `c7ffa339-f951-43c0-a6ca-8c94a70b8a65` (1,266 rows, raw import; Adaptive
> Data rejected after audit), AutoScientist run
> `5d62000e-c907-460c-bb3a-df43d3e02385` (Qwen3.5-4B LoRA, succeeded,
> win-rate 0.8931), adapter published to HF/Kaggle. Stage 9 (independent
> base-vs-adapter evaluation) is outstanding — Adaption serves no
> fine-tuned checkpoints; see `MODEL_CARD.md` for the reproduction path.

## Preconditions

- Simulator produces reproducible scenarios.
- Ground-truth oracle is deterministic.
- Dataset validator passes.
- Train/validation/test split is frozen by scenario template/environment.
- Final test set is not uploaded to training/adaptation.
- Adaption live model catalogue has been checked.
- Current account credits and estimates have been inspected.

## Stage 1 — Seed dataset (optional)

Use Invent a Dataset for 50–100 seed examples to test prompt/completion shape and expose missing scenario families. Estimate first. Treat outputs as unverified seeds only; verify every row against simulator ground truth before adding to training.

Request examples covering the S1–S5 dre-v1 incident-to-rehearsal contract: each prompt is a structured evidence package, each completion a `dre-v1` diagnostic plan.

## Stage 2 — Upload training file

Upload `datasets/generated/train.jsonl` or use Adaption MCP `import_dataset`/SDK upload. Confirm imported row count and fields.

Required SFT columns:
- `prompt`
- `completion`

Keep metadata columns where platform supports them, but do not inadvertently expose target labels in the prompt.

## Stage 3 — Adaptive Data

- Map prompt/completion correctly.
- Preserve technical tokens, evidence IDs, hashes, timestamps, signer identities and numeric telemetry.
- Start with no rephrasing/localization.
- Deduplicate only true duplicates; preserve distinct scenarios with similar wording.
- Estimate cost before adaptation.
- Record source and adapted dataset IDs, recipe and evaluation.

## Stage 4 — Visualize

Inspect examples by scenario family. Ask for missing-evidence, benign, ambiguous, conflicting-label, unsupported-action and evidence-reference cases. Fix source data using the simulator/validator, then re-import a versioned dataset.

## Stage 5 — Base baseline

Before SFT, evaluate the original base model on a frozen validation set. Record exact model revision, prompt, decoding parameters, predictions and metrics. Use the final test set only after the evaluation protocol is frozen.

## Stage 6 — AutoScientist recommendation

Call `list_training_models` and choose a currently supported SFT model that fits the data and budget. A previous plan proposed Qwen 3.5 4B, but availability is account/time dependent; do not assume it is listed. Call `recommend_autoscientist_hyperparameters` and save the response.

## Stage 7 — Human approval

Before `create_autoscientist_run`, show the user:
- dataset ID and row count;
- model ID;
- SFT method and LoRA configuration;
- iteration count;
- augmentation settings;
- estimated/known credit considerations;
- expected artifacts.

The run-creation operation has no documented estimate mode. Do not launch without explicit approval.

## Stage 8 — Inspect result

Record run ID/status, best win rate, training/evaluation curves, best iteration, model metadata and export availability. A successful status alone is not proof of improvement.

## Stage 9 — Independent evaluation

Run adapted model and base model against identical frozen test cases. Report model metrics separately from deterministic system metrics. Include failure analysis and per-family results.

## Stage 10 — Export and release

Export best checkpoint. Identify whether it is a LoRA adapter or merged full weights. Record base model/revision, training dataset/version, run ID, license and evaluation. Do not misrepresent an adapter as a standalone base model.
