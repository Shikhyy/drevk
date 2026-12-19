# DREVK-4B — dre-v1 Diagnostic Adapter

LoRA adapter for **Qwen/Qwen3.5-4B** that turns structured cross-plane security
incident evidence packages into constrained `dre-v1` diagnostic plans.

## What it does

Input: a `dre-v1` incident evidence package (agent provenance, MCP/tool
evidence, artifact/crypto provenance, network observations, recovery evidence,
policy view and allowed actions).

Output: a single JSON object — the `dre-v1` diagnostic plan — containing
`classification`, `severity`, `affected_assets`, `evidence_refs`,
`failure_path`, `test_plan`, `verification_assertions`,
`rollback_requirements`, `human_approval_required` and `uncertainty`.

Classifications cover agent input manipulation, tool integrity mismatch,
identity/delegation violations, artifact signature and build-provenance
failures, network-policy violations, dependency and recovery-path failures,
compound incidents, benign operations and insufficient-evidence abstention.

## Training

- Method: instruction SFT, LoRA (r=16, alpha=32, dropout=0, all-linear),
  1 epoch, lr 5e-5, cosine schedule, batch=max, `train_on_inputs=false`.
- Platform: Adaption AutoScientist, experiment
  `5d62000e-c907-460c-bb3a-df43d3e02385`.
- Dataset: `drevk-v2-train` — 1,266 prompt/completion rows generated
  deterministically by the DREVK simulator/oracle (Adaption dataset
  `c7ffa339-f951-43c0-a6ca-8c94a70b8a65`), raw import (no augmentation).
- Ground truth: deterministic simulator oracles only; no LLM-judged labels.

## Evaluation

- Frozen evaluation fixture: 6 cases (`submission/frozen-evaluation.jsonl`)
  — 4 S3 frozen-validation cases plus 2 frozen public test fixtures. The
  fixture is public in this repository; it is a fixed regression set, not a
  secret blind test.
- Held-out variant sample: 24 cases across three held-out scenario cases
  (`submission/eval-extra-sample.jsonl`).
- Harness: `research/eval-harness/evaluate.py` (35 evaluator unit tests in
  `test_evaluate.py`; 4 variant-generator tests in `test_gen_variants.py`;
  strict `dre-v1` JSON-schema validation).
- Base-model baseline (hosted Qwen3.5-397B, rescored with the corrected
  harness): `metrics/*-v2.json` — JSON parse ≈1.0 but dre-v1 schema-valid
  rate 0.0, schema-gated classification accuracy 0.0 on both sets
(22/132 evidence refs examined via recursive extraction; none unsupported).
- Fine-tuned adapter: **not yet independently evaluated through this
  harness.** Adaption does not serve fine-tuned checkpoints and no hosted
  Qwen3.5-4B endpoint is available, so the only measured quality signal is
  the AutoScientist platform win-rate (0.8931 vs. its untuned base on the
  platform's held-out split, experiment `5d62000e`). This is a
  platform-internal metric and is not comparable to harness accuracy.
- To evaluate the adapter independently: serve `Qwen/Qwen3.5-4B` + this
  adapter via vLLM/PEFT (`--enable-lora`) or an OpenAI-compatible endpoint,
  then run `evaluate.py` with identical prompts and decoding (temperature 0,
  `max_tokens` ≥ 16384 for reasoning models).

## Usage

This card describes the **model artifact only**. Installing the `drevk`
CLI (`install.sh`, `install.ps1`, or `go install`) does not download or
require this adapter or its base model — the deterministic rehearsal
experience is fully self-contained. Running the adapter requires
separately obtaining `Qwen/Qwen3.5-4B` plus this LoRA adapter.

Requires the base model `Qwen/Qwen3.5-4B`. Load as a PEFT adapter:

```python
from peft import PeftModel
from transformers import AutoModelForCausalLM, AutoTokenizer

base = AutoModelForCausalLM.from_pretrained("Qwen/Qwen3.5-4B")
model = PeftModel.from_pretrained(base, "<this-repo>")
```

Prompt format: the raw `dre-v1` JSON package exactly as emitted by
`drevk dataset generate` (the `prompt` field). Decode with temperature 0 and
parse the first JSON object from the completion.

## Safety and limitations

- **The model is untrusted output.** Its plans must pass the DREVK
  deterministic validators (schema, evidence-ID resolution, allowed-action
  enum, policy constraints) before any action is considered. The model cannot
  authorize, execute or mutate anything.
- Trained and evaluated only on the synthetic S1–S5 scenario taxonomy;
  generalization to unseen scenario families is unmeasured.
- Evaluation sample sizes are small; see the repo for exact numbers.

## License

Adapter weights: same terms as the base model plus repo license. See
`LICENSE` in the DREVK repository.
