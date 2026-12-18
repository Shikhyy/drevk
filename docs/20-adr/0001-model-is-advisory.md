# ADR 0001 — Model is Advisory; Enforcement is Deterministic

- Status: Accepted for MVP
- Date: 2026-12-18

## Context
A language model can hallucinate evidence, misunderstand a policy or propose an unsafe action. Cryptographic and authorization correctness require deterministic verification.

## Decision
The model proposes incident classifications and rehearsal plans. JSON schema, evidence-reference checks, graph checks, OPA policy and sandbox action allowlists decide whether a plan is accepted. Cosign/in-toto/SLSA tools verify cryptographic claims. Oracle decides scenario outcomes.

## Consequences
- More engineering work than a chatbot.
- Easier to audit and evaluate.
- Model improvements can be measured independently.
- Product can run deterministic-only mode when model inference is unavailable.
