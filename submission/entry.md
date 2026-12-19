# Competition entry — draft

**Title:** DREVK — Evidence-Grounded AI for Cross-Plane Security Diagnosis

## Description

Cross-plane security failures — where a compromised agent identity produces a
plausible artifact failure, or a network-policy breach masquerades as a
dependency outage — are poorly served by single-plane tools and generic
security chatbots. DREVK is a defensive diagnostic system that reasons jointly
over agent/MCP provenance, supply-chain signatures, network policy and
recovery dependencies, and grounds every conclusion in cited evidence IDs.

DREVK combines:

- **A specialized diagnostic model**: Qwen3.5-4B fine-tuned with a LoRA adapter
  on the Adaption platform (AutoScientist, instruction SFT), trained on 1,266
  oracle-verified dre-v1 diagnostic records.
- **A deterministic simulator and oracle** (Go): S1–S5 scenario families
  generate incidents and ground-truth labels from simulator state — never
  from an LLM judge.
- **A reproducible dataset**: 1,692 validated rows with family-aware,
  leakage-controlled splits and a frozen two-case public test fixture.
- **A benchmark harness** measuring schema-gated classification accuracy, macro-F1,
  decision accuracy, evidence-reference F1, safe-action and abstention
  correctness, and unsupported-evidence-ref rate.
- **A working demo** (`demo/diagnose.py`) that runs a frozen incident package
  through the model (or the deterministic oracle) and validates the structured
  plan against the dre-v1 contract.

A key design property: the model is untrusted output. Deterministic
validators enforce schema conformance, evidence-ID resolution, allowed-action
enums and policy constraints; the model cannot authorize actions.

## Links

- GitHub: https://github.com/Shikhyy/drevk
- Hugging Face: https://huggingface.co/shikhyy/drevk-qwen35-4b-diagnostic-lora
- Kaggle: https://www.kaggle.com/models/shikhyyy/adaption_drev-29cfcf28-722e-4b1c-8c1f-dffc640ce615
- Demo: `python3 demo/diagnose.py --case <case> --dataset datasets/generated-v2 --oracle-only` (see README)

## Results

- Training corpus: 1,266 oracle-verified dre-v1 rows (Adaption dataset
  `c7ffa339`), generated deterministically by the Go simulator; 0 rejected
  rows; frozen two-case public test fixture never used for training.
- AutoScientist run `5d62000e` (Qwen3.5-4B, LoRA r16/alpha32, 1 epoch):
  succeeded, **platform win-rate 0.8931** vs its untuned base (target
  0.70), final loss ≈ 0.011. This is Adaption's internal metric; an
  independent adapter run through our harness is outstanding.
- Untuned baseline (Qwen3.5-397B hosted, corrected harness): 0% dre-v1
  schema-valid rate and 0% schema-gated classification accuracy on 6
  frozen + 24 held-out cases — the base model does not emit the diagnostic
  contract (zeros measure contract non-compliance, not reasoning quality).
  (Superseded harness versions reported inflated safe-action scores;
  corrected metrics in `metrics/*-v2.json`.)
- Fine-tuned adapter published on Hugging Face and Kaggle (both verified
  public).
