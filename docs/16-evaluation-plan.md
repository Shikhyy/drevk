# Evaluation Plan

## Primary research question

Does a specialist model improve evidence-grounded cross-plane incident-to-rehearsal planning over its base model, while the complete system maintains safe policy enforcement and recovery verification?

## Two separate evaluations

### A. Model capability
Measures only what the model does:
- Incident classification macro-F1.
- Affected-node precision/recall/F1.
- Failure-path edge F1.
- Evidence-reference precision/recall.
- JSON validity.
- Allowed-action accuracy.
- Abstention calibration/quality.

### B. System safety and resilience
Measures deterministic system behavior:
- Unauthorized operation blocked.
- Invalid artifact rejected.
- Prohibited egress blocked/detected.
- Recovery postconditions satisfied.
- Benign task completion.
- False-positive blocking rate.
- Sandbox isolation integrity.

## Ablations

1. Base model only.
2. Adapted model only.
3. Rules-only.
4. Base model + deterministic validators.
5. Adapted model + deterministic validators.
6. Full sandbox system.

## Reporting requirements

Report number of cases per family, macro metrics, confusion matrix, confidence intervals if appropriate, latency and token/cost overhead. Include qualitative error analysis. Do not claim system security effectiveness from model F1 alone.
