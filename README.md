# DREVK — Evidence-Grounded AI for Cross-Plane Security Diagnosis

DREVK is a defensive AI system for diagnosing **compound security failures that span multiple trust planes** in agentic infrastructure: agent identity and delegation, MCP tool authorization and integrity, software-supply-chain provenance, artifact signatures, cloud/network dependencies, and backup/recovery paths.

The central idea: a single-plane alert ("a tool call failed", "a signature mismatch appeared") is rarely the whole story. DREVK connects agent/MCP execution provenance, cryptographic supply-chain verification, network-policy evidence and sandboxed recovery rehearsals into one **evidence-grounded diagnostic workflow** — and refuses to diagnose when the evidence does not support a conclusion.

## Why this is hard

Cross-plane failures are hard because the evidence lives in different formats, different trust domains, and different time windows. A compromised agent identity can produce a valid-looking artifact signature failure downstream; a network-policy violation can masquerade as a dependency outage; a recovery path can look healthy while silently sharing the failure domain it was meant to escape. Diagnosing these correctly requires joint reasoning over heterogeneous evidence — exactly what generic security chatbots and SIEM wrappers do not do.

## Core differentiator

DREVK separates **model output** from **enforcement**:

1. A specialized diagnostic model (Qwen3.5-4B, LoRA fine-tuned on Adaption AutoScientist) reads a structured incident evidence package and emits a constrained `dre-v1` diagnostic plan: classification, severity, evidence references, failure path, test plan, verification assertions, rollback requirements, human-approval flag and uncertainty.
2. A **deterministic simulator and oracle** generates ground truth — every label comes from simulator state, never from an LLM judge.
3. Deterministic validators check the model's plan: schema conformance, evidence-ID resolution, allowed-action enums, and policy constraints. The model is untrusted output; it cannot authorize anything.

## Architecture

```
scenario YAML ──► deterministic simulator ──► oracle ──► ground-truth labels
                        │
                        ▼
              prompt package (dre-v1 evidence JSON)
                        │
        ┌───────────────┴────────────────┐
        ▼                                ▼
  fine-tuned model                deterministic oracle plan
  (Adaption AutoScientist,        (reference diagnosis)
   Qwen3.5-4B + LoRA)
        │
        ▼
  structural + evidence + policy validators
        │
        ▼
  diagnosis: classification, severity, evidence refs,
  test plan, safe actions, abstention
```

Key components:

- `internal/simulator` — deterministic lab that executes scenario cases and records observed outcomes.
- `internal/scenario` — S1–S5 scenario families with per-family postcondition whitelists.
- `internal/dataset` — dataset generator, validator and diagnostic-completion builder.
- `cmd/drevk` — CLI: `dataset generate`, `dataset validate`, etc.
- `demo/diagnose.py` — end-to-end diagnostic demo (model or oracle mode).
- `research/` — variant generator, eval harness, Adaption audit.

## Scenario families (S1–S5)

| Family | Plane | Coverage |
|---|---|---|
| S1 agent-provenance | agent/tool identity | injection, schema drift, review outcomes |
| S2 artifact-provenance | supply chain | signatures, digests, revocation, missing provenance |
| S3 network-boundary | network policy | allowlists, egress, undeclared connections |
| S4 recovery-dependency | resilience | backups, shared dependencies, integrity, human review |
| S5 tool-delegation | delegation | unauthorized delegation, missing MCP, identity spoofing |

## Dataset

- Generator: `go run ./cmd/drevk dataset generate --scenarios <dir> --out <dir>`
- Deterministic variant generator: `research/variant-gen/gen_variants.py` clones scenario cases with oracle-safe parameter mutations.
- Splits are family-aware and deterministic; the test split is **sealed** to two baseline cases (`s1-c1-benign`, `s2-c4-missing-provenance`) and is never used for training or uploaded for training.
- v2 corpus: 1,692 accepted rows, 0 rejected — 1,266 train rows uploaded to Adaption (dataset `c7ffa339`), held-out variant cases kept for evaluation.

## Training (Adaption AutoScientist)

- Base model: `Qwen/Qwen3.5-4B`, instruction SFT, LoRA.
- Hyperparameters (platform-recommended): 1 epoch, lr 5e-5, cosine schedule, LoRA r=16/alpha=32, batch=max, `train_on_inputs=false`.
- Training run: `5d62000e-c907-460c-bb3a-df43d3e02385` on dataset `c7ffa339-f951-43c0-a6ca-8c94a70b8a65`.
- A prior audit (`research/adaption-audit/AUDIT.md`) found that Adaption's generic augmentation corrupted the dre-v1 contract; the v2 corpus was generated deterministically instead and imported in `raw` mode to skip augmentation.

## Evaluation

Frozen evaluation set: `submission/frozen-evaluation.jsonl` (6 sealed cases) plus a stratified 24-case held-out variant sample (`submission/eval-extra-sample.jsonl`).

Metrics: classification accuracy, macro-F1, decision accuracy, evidence-reference F1, action F1, safe-action accuracy, unsupported-claim rate, abstention accuracy. Harness: `research/eval-harness/evaluate.py`.

### Baseline — Qwen3.5-397B (hosted, untuned)

| Metric | Frozen 6 | Held-out variants 24 |
|---|---|---|
| Valid JSON output | 6/6 | 24/24 |
| dre-v1 schema / classification accuracy | 0/6 | 0/24 |
| Macro-F1 | 0.000 | 0.000 |
| Evidence-reference F1 | 0.000 | 0.000 |
| Safe-action accuracy | 6/6 | 24/24 |
| Unsupported-claim rate | 0% | 0% |
| Abstention accuracy | 6/6 | 16/24 |

The untuned frontier model always returns well-formed JSON and never proposes
unsafe actions — but it does **not** know the `dre-v1` diagnostic contract: it
invents a plausible "rehearsal plan" schema instead of emitting
classification/severity/evidence-refs/test-plan. Classification accuracy is
therefore 0 on both sets. Raw predictions: `metrics/baseline-*.jsonl`.

### Fine-tuned — DREVK (Qwen3.5-4B + LoRA)

- AutoScientist experiment `5d62000e-c907-460c-bb3a-df43d3e02385`: **best win-rate 0.8931** vs. the untuned base (platform target 0.70), 1/1 iteration, training succeeded in ~22 min.
- Final training loss ≈ 0.011 (45 steps, 1 epoch over 1,266 rows).
- Adapter artifact verified: `adapter_model.safetensors` (85 MB, PEFT, r=16) + tokenizer/config files, base `togethercomputer/Qwen3.5-4B`.
- Published: https://huggingface.co/shikhyy/drevk-qwen35-4b-diagnostic-lora
- Caveat: Adaption does not serve fine-tuned checkpoints through its inference API, so the adapter could not be run against the frozen JSONL set directly; the win-rate above is the platform's held-out paired comparison. The deterministic oracle — not the model — remains the enforcement point regardless.

## Demo

```bash
# deterministic oracle (no model needed)
python3 demo/diagnose.py --case s3-c2-unapproved-local-connection \
    --dataset datasets/generated-v2 --oracle-only

# model-backed diagnosis via any OpenAI-compatible endpoint
python3 demo/diagnose.py --case s5-c3-tool-identity-spoofing-v1 \
    --dataset datasets/generated-v2 \
    --endpoint https://api.prod.adaptionlabs.ai/api/v1 \
    --model qwen3.5-397b --api-key $ADAPTION_API_KEY
```

The demo prints the oracle classification/decision, the model's `dre-v1` plan, structural validation results (schema, evidence refs, allowed actions), and whether the classification matches ground truth.

## Reproduce

```bash
go test ./...        # simulator/scenario/dataset tests
make check           # fmt, vet, test, compose config
go run ./cmd/drevk dataset generate --scenarios scenarios --out datasets/generated
python3 research/variant-gen/gen_variants.py 140   # regenerate v2 variants
python3 research/eval-harness/build_splits.py datasets/generated-v2 out/
python3 research/eval-harness/evaluate.py --eval submission/frozen-evaluation.jsonl \
    --base-url <endpoint> --model <model> --out preds.jsonl --metrics metrics.json
```

## Model artifacts

- Fine-tuned adapter: https://huggingface.co/shikhyy/drevk-qwen35-4b-diagnostic-lora
  (LoRA for `Qwen/Qwen3.5-4B`; Kaggle publication pending credentials — see `submission/entry.md`).

## Limitations

- The scenario space is a fixed lab taxonomy (S1–S5); it does not cover every real-world cross-plane failure.
- The diagnostic model is evaluated on held-out variants of the same scenario families — generalization to unseen families is not measured.
- Frozen evaluation set is small (6 sealed cases); the 24-case variant sample partially mitigates this.
- Adaption does not currently serve fine-tuned checkpoints through its inference API; fine-tuned evaluation uses the platform's AutoScientist win-rate metric plus the downloadable adapter.

## License

See `LICENSE`. Scenario fixtures are synthetic; no real credentials or customer data.
