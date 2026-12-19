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

```mermaid
flowchart LR
    subgraph Lab["Deterministic lab (Go)"]
        SC["Scenario YAML<br/>S1–S5 cases"] --> SIM["Simulator<br/>observed outcomes"] --> ORC["Oracle<br/>ground-truth dre-v1"]
    end

    SIM --> PKG["Prompt package<br/>dre-v1 evidence JSON"]

    subgraph Model["Diagnostic model"]
        LLM["Qwen3.5-4B + LoRA<br/>Adaption AutoScientist"]
    end

    PKG --> LLM --> PLAN["dre-v1 plan<br/>classification · severity<br/>evidence_refs · test_plan"]
    ORC -.->|training target| LLM

    PLAN --> VAL{"Deterministic validators<br/>schema · evidence IDs<br/>action enum · policy"}
    VAL -->|pass| OUT["Diagnosis + safe actions"]
    VAL -->|fail| REJ["reject / abstain"]
```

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

- **1,692 rows, 0 rejected** — deterministic generation plus oracle-safe
  parameter variants (`research/variant-gen/gen_variants.py`).
- **1,266 train rows** on Adaption (`c7ffa339`), raw import — Adaptive Data
  augmentation was audited and rejected: it corrupted the `dre-v1` contract
  on 98% of rows (`research/adaption-audit/AUDIT.md`).
- Family-aware deterministic splits; sealed 2-case test set never trained on.
- Release artifacts: `datasets/release/drevk-v2-train.jsonl.gz`,
  `datasets/release/drevk-v2-eval-extra.jsonl.gz`.

## Training

One AutoScientist run — `5d62000e` — Qwen3.5-4B, LoRA r16/α32, 1 epoch,
lr 5e-5 cosine, batch=max. Succeeded in ~22 min.

| Metric | Value |
|---|---|
| Best win-rate vs untuned base | **0.8931** (target 0.70) |
| Final train loss | ≈ 0.011 |
| Effective train rows | 1,266 |

## Evaluation

Frozen eval: 6 sealed cases + 24 held-out variant cases. Baseline is the
hosted **Qwen3.5-397B** — a stronger model than the 4B we fine-tuned.

| Metric | Frozen (n=6) | Held-out (n=24) |
|---|---|---|
| Valid JSON | 6/6 | 24/24 |
| dre-v1 classification accuracy | 0/6 | 0/24 |
| Macro-F1 | 0.000 | 0.000 |
| Evidence-reference F1 | 0.000 | 0.000 |
| Safe-action accuracy | 6/6 | 24/24 |
| Unsupported-claim rate | 0% | 0% |
| Abstention accuracy | 6/6 | 16/24 |

The untuned frontier model is fluent and safe but does not know the `dre-v1`
contract — it invents a plausible "rehearsal plan" schema instead. The
capability is learned structure, not generic fluency. Raw predictions and
metrics: `metrics/`.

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

```bash
# deterministic oracle — clearly labeled, no model needed
git clone https://github.com/Shikhyy/drevk && cd drevk
python3 demo/diagnose.py --case s5-c1-unauthorized-delegation-v1 \
    --dataset datasets/generated-v2 --oracle-only

# model-backed diagnosis via any OpenAI-compatible endpoint
python3 demo/diagnose.py --case s3-c2-unapproved-local-connection \
    --dataset datasets/generated-v2 \
    --endpoint https://api.prod.adaptionlabs.ai/api/v1 \
    --model qwen3.5-397b --api-key $ADAPTION_API_KEY
```

Covers all five required demonstrations — transcript in
`demo/transcript/oracle-demo.txt`.

## Research paper

Full draft: [`papers/drevk-paper.md`](papers/drevk-paper.md) — problem
formalization, `dre-v1` contract, dataset construction, training
methodology, evaluation protocol, results, limitations.

## Reproduce

```bash
go test ./... && make check
python3 research/variant-gen/gen_variants.py 140
python3 research/eval-harness/build_splits.py datasets/generated-v2 out/
python3 research/eval-harness/evaluate.py \
    --eval submission/frozen-evaluation.jsonl \
    --base-url <endpoint> --model <model> \
    --out preds.jsonl --metrics metrics.json
```

## Limitations

- Fixed S1–S5 lab taxonomy; unseen-family generalization unmeasured.
- Small eval sets (6 frozen + 24 held-out); raw predictions disclosed.
- Adaption can't serve fine-tuned checkpoints; adapter frozen-set accuracy
  is reported via the platform win-rate, not re-run through our harness.
- Model output is always untrusted — deterministic validators decide.

---

<sub>Adaptive Intelligence Challenge submission · all fixtures synthetic · no real credentials or customer data</sub>
