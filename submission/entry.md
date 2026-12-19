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
  leakage-controlled splits and a sealed two-case test set.
- **A benchmark harness** measuring classification accuracy, macro-F1,
  decision accuracy, evidence-reference F1, safe-action and abstention
  correctness, and unsupported-claim rate.
- **A working demo** (`demo/diagnose.py`) that runs a frozen incident package
  through the model (or the deterministic oracle) and validates the structured
  plan against the dre-v1 contract.

A key design property: the model is untrusted output. Deterministic
validators enforce schema conformance, evidence-ID resolution, allowed-action
enums and policy constraints; the model cannot authorize actions.

## Links

- GitHub: https://github.com/Shikhyy/drevk
- Hugging Face: PENDING
- Kaggle: PENDING
- Demo: `python3 demo/diagnose.py --case <case> --dataset datasets/generated-v2 --oracle-only` (see README)

## Results

PENDING — filled from real evaluation runs.
