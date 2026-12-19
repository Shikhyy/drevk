# DREVK

**Evidence-Grounded AI for Cross-Plane Security Diagnosis**

DREVK diagnoses compound security failures that span agent identity, MCP tool
authorization, software-supply-chain provenance, network policy, and
backup/recovery — and grounds every conclusion in cited evidence. A
specialized model proposes a constrained `dre-v1` diagnostic plan; a
deterministic simulator, oracle and validator chain decides what is allowed.
The model is never the enforcement point.

[![GitHub](https://img.shields.io/badge/code-GitHub-5eead4?style=flat-square&logo=github)](https://github.com/Shikhyy/drevk)
[![HF model](https://img.shields.io/badge/model-HuggingFace-5eead4?style=flat-square&logo=huggingface)](https://huggingface.co/shikhyy/drevk-qwen35-4b-diagnostic-lora)
[![Kaggle model](https://img.shields.io/badge/model-Kaggle-29b5f6?style=flat-square&logo=kaggle)](https://www.kaggle.com/models/shikhyyy/adaption_drev-29cfcf28-722e-4b1c-8c1f-dffc640ce615)
[![Go](https://img.shields.io/badge/go-tested-00ADD8?style=flat-square&logo=go)](https://github.com/Shikhyy/drevk/actions)

---

## Why cross-plane diagnosis is hard

A compromised agent identity can produce a *valid-looking* artifact failure.
A network-policy breach can masquerade as a dependency outage. A recovery
path can look healthy while silently sharing the failure domain it was built
to escape. Single-plane tools see only their own slice, and generic security
LLMs hallucinate confident diagnoses from partial evidence.

DREVK reasons jointly over heterogeneous evidence — and abstains when the
evidence does not support a conclusion.

## Architecture

<p align="center"><img src="assets/architecture.png" alt="DREVK architecture" width="880"></p>

Model output is untrusted: deterministic validators decide whether a plan is
schema-conformant, evidence-grounded and action-safe — or it is rejected.

| Layer | Component | Role |
|---|---|---|
| Simulator | `internal/simulator` | Executes scenario cases, records observed outcomes |
| Scenarios | `internal/scenario` | S1–S5 families with per-family postcondition whitelists |
| Dataset | `internal/dataset` | Generator, validator, diagnostic-completion builder |
| Model | `demo/`, Adaption | LoRA adapter emitting `dre-v1` plans |
| Enforcement | `research/eval-harness` | Structural, evidence and policy validation |

## Scenario coverage

| Family | Plane | Coverage |
|---|---|---|
| S1 agent-provenance | agent/tool identity | injection, schema drift, review |
| S2 artifact-provenance | supply chain | signatures, digests, revocation |
| S3 network-boundary | network policy | allowlists, egress, undeclared connections |
| S4 recovery-dependency | resilience | backups, shared deps, integrity, human review |
| S5 tool-delegation | delegation | unauthorized delegation, missing MCP, spoofing |

## Dataset

<p align="center"><img src="assets/dataset_stats.png" alt="Dataset statistics" width="880"></p>

- **1,692 rows, 0 rejected** — deterministic generation plus oracle-safe
  parameter variants (`research/variant-gen/gen_variants.py`).
- **1,266 train rows** on Adaption (`c7ffa339`), raw import — Adaptive Data
  augmentation was audited and rejected: it corrupted the `dre-v1` contract
  on 98% of rows (`research/adaption-audit/AUDIT.md`).
- Family-aware deterministic splits; the 2-case test fixture is frozen and
  public (never trained on), not a secret blind test.
- Release artifacts: `datasets/release/drevk-v2-train.jsonl.gz`,
  `datasets/release/drevk-v2-eval-extra.jsonl.gz`.

## Training

One AutoScientist run — `5d62000e` — Qwen3.5-4B, LoRA r16/α32, 1 epoch,
lr 5e-5 cosine, batch=max. Succeeded in ~22 min.

<p align="center"><img src="assets/training.png" alt="Training curve and win rate" width="820"></p>

| Metric | Value |
|---|---|
| AutoScientist win-rate (platform-internal, vs untuned base on its held-out split) | **0.8931** (target 0.70) |
| Final train loss | ≈ 0.011 |
| Effective train rows | 1,266 |

The win-rate is Adaption's internal measure, not our harness's
schema-gated classification accuracy — the two are reported separately and never mixed.

## Evaluation

Frozen eval: a 6-case frozen set (4 S3 frozen-validation cases + 2 frozen
public test fixtures — public, not a blind test) plus a 24-case held-out
variant sample. Baseline is the hosted **Qwen3.5-397B** — a stronger model
than the 4B we fine-tuned. Metrics regenerated with the corrected harness
(`metrics/*-v2.json`); earlier `*-v1` metrics are superseded.

<p align="center"><img src="assets/eval_results.png" alt="Baseline evaluation results" width="880"></p>

| Metric | Frozen (n=6) | Held-out (n=24) |
|---|---|---|
| JSON parse rate | 6/6 | 23/24 |
| dre-v1 schema-valid rate | 0/6 | 0/24 |
| Contract-valid rate | 0/6 | 0/24 |
| Schema-gated classification accuracy | 0/6 | 0/24 |
| Macro-F1 | 0.000 | 0.000 |
| Evidence / action F1 | 0.000 | 0.000 |
| Safe-action accuracy | 0/6 | 0/24 |
| Unsupported-evidence-ref rate (of parsed) | 0% (0/6) | 0% (0/23) |
| Abstention accuracy | 0/6 | 0/24 |

Evidence refs actually examined: 22 (frozen) / 132 (held-out) via
recursive extraction across `steps`, `rehearsal_*`, `actions` and nested
structures; `graph_refs` are never counted. Unparseable outputs are
excluded from the unsupported-ref denominator, never scored as zero.

The untuned frontier model produces fluent JSON but does not emit the
`dre-v1` contract — it invents a plausible "rehearsal plan" schema
instead. Because every diagnostic metric is gated on schema validity,
these zeros measure contract non-compliance, **not** reasoning quality;
the model may well diagnose correctly in prose. What the benchmark shows
is that `dre-v1` adherence is a *learned output contract*, not generic
fluency. Raw predictions and metrics: `metrics/` (each metrics file
carries a `scoring_note` explaining the gating).

The fine-tuned adapter's quality is currently reported only via the
AutoScientist platform win-rate (0.8931 vs. its untuned base on the
platform's held-out split). Adaption does not serve fine-tuned checkpoints,
and this machine cannot host a 4B model, so an independent adapter run
through this harness is outstanding — see `MODEL_CARD.md` and the paper's
limitations.

## Model artifacts

- **Hugging Face**: [shikhyy/drevk-qwen35-4b-diagnostic-lora](https://huggingface.co/shikhyy/drevk-qwen35-4b-diagnostic-lora) — PEFT LoRA adapter + tokenizer + model card.
- **Kaggle**: [adaption_drev-29cfcf28](https://www.kaggle.com/models/shikhyyy/adaption_drev-29cfcf28-722e-4b1c-8c1f-dffc640ce615)
- Base model required: `Qwen/Qwen3.5-4B`

```python
from peft import PeftModel
from transformers import AutoModelForCausalLM

base = AutoModelForCausalLM.from_pretrained("Qwen/Qwen3.5-4B")
model = PeftModel.from_pretrained(base, "shikhyy/drevk-qwen35-4b-diagnostic-lora")
```

## Demo

`datasets/generated-v2` is generated locally (gitignored). Bootstrap once:

```bash
go build -o bin/drevk ./cmd/drevk
python3 research/variant-gen/gen_variants.py 140
./bin/drevk dataset generate --scenarios scenarios-v2 --out datasets/generated-v2
./bin/drevk dataset validate --dir datasets/generated-v2
```

Then:

```bash
# deterministic oracle — clearly labeled, no model needed
python3 demo/diagnose.py --case s5-c1-unauthorized-delegation-v1 \
    --dataset datasets/generated-v2 --oracle-only

# model-backed diagnosis via any OpenAI-compatible endpoint
python3 demo/diagnose.py --case s3-c2-unapproved-local-connection \
    --dataset datasets/generated-v2 \
    --endpoint https://api.prod.adaptionlabs.ai/api/v1 \
    --model qwen3.5-397b   # reads $DREVK_API_KEY/$ADAPTION_API_KEY/$OPENAI_API_KEY
```

To demo the published adapter, serve `Qwen/Qwen3.5-4B` + the LoRA adapter
with vLLM (`--enable-lora`) or any OpenAI-compatible PEFT server, then
point `--endpoint` at it — the demo labels oracle vs. model output
separately and runs structural validation on the model's plan.

Covers all five required demonstrations — transcript in
`demo/transcript/oracle-demo.txt`.

## Research paper

Full draft: [`papers/drevk-paper.md`](papers/drevk-paper.md) — problem
formalization, `dre-v1` contract, dataset construction, training
methodology, evaluation protocol, results, limitations.

## Reproduce

```bash
git clone https://github.com/Shikhyy/drevk && cd drevk

go build -o bin/drevk ./cmd/drevk

python3 -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt

# 1. scenario variants (safe-field mutations only)
python3 research/variant-gen/gen_variants.py 140

# 2. deterministic dataset from scenarios-v2
./bin/drevk dataset generate --scenarios scenarios-v2 --out datasets/generated-v2
./bin/drevk dataset validate --dir datasets/generated-v2

# 3. train/eval splits for the Adaption upload
python3 research/eval-harness/build_splits.py datasets/generated-v2 out/

# 4. evaluate any OpenAI-compatible endpoint on the frozen set
python3 research/eval-harness/evaluate.py \
    --eval submission/frozen-evaluation.jsonl \
    --base-url https://api.prod.adaptionlabs.ai/api/v1 \
    --model qwen3.5-397b \
    --out preds.jsonl --metrics metrics.json

# 5. Go checks
go test ./... && make check
```

Dataset provenance and hashes: `datasets/release/MANIFEST.json` and
`datasets/release/SHA256SUMS`. Python unit tests:
`python3 research/eval-harness/test_evaluate.py`.

## Limitations

- Fixed S1–S5 lab taxonomy; unseen-family generalization unmeasured.
- Small eval sets (6 frozen + 24 held-out); raw predictions disclosed.
- Adaption can't serve fine-tuned checkpoints; adapter frozen-set accuracy
  is reported via the platform win-rate, not re-run through our harness.
- Model output is always untrusted — deterministic validators decide.

---

<sub>Adaptive Intelligence Challenge submission · all fixtures synthetic · no real credentials or customer data</sub>
