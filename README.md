# DREVK — Build Kit

**Cross-plane security and resilience verification for agentic infrastructure.**

DREVK is an open-source defensive platform that combines agent/tool provenance, cryptographic software-supply-chain verification, network dependency analysis, and sandboxed resilience rehearsals. Its specialist model converts structured incident evidence into a constrained, evidence-grounded test plan. Deterministic controls—not the model—decide whether a plan is permitted and whether a verification actually passed.

> **Status:** Local deterministic simulator, scenario, evidence, network, recovery and dataset generator/validator are implemented for S1–S5. Two Adaption runs (seed dataset generation and train adaptation) completed with 9/70 credits consumed; no AutoScientist training run has been launched. The generated dataset is small (24 accepted rows, including 7 valid adverse diagnostics) and not yet uploaded.

## Start here

1. Read [`START_HERE.md`](START_HERE.md).
2. Review [`docs/01-product-requirements.md`](docs/01-product-requirements.md) and [`docs/02-scope-and-milestones.md`](docs/02-scope-and-milestones.md).
3. Create a GitHub repository named `drevk` (name subject to availability and legal clearance).
4. Copy this kit into the repository root.
5. Connect Adaption to OpenCode using [`setup/ADAPTION-OPENCODE.md`](setup/ADAPTION-OPENCODE.md).
6. Give OpenCode prompt `prompts/00-repo-audit-and-plan.md`.
7. Implement the simulator and deterministic oracle before creating a large training set or spending Adaption credits.

## What's included

- Product brief, PRD, MVP scope, functional/non-functional requirements and acceptance criteria.
- Architecture, threat model, trust graph, evidence model, model specification and output schema.
- Simulator, scenario, cryptographic, network, agentic-security and recovery specifications.
- Dataset construction, leakage controls, benchmark and evaluation protocols.
- Adaption workflow and OpenCode setup.
- Project-level `AGENTS.md`, OpenCode MCP config template and specialised reviewer agents.
- A staged prompt sequence for OpenCode covering the full build lifecycle, including periodic Conventional Commits.
- Research and standards reading list.

## Non-negotiable engineering principles

1. **Evidence before inference.** Every model conclusion must reference supplied evidence IDs.
2. **Model is not the enforcement point.** Deterministic policy, signature verification and sandbox controls make security decisions.
3. **No production attacks.** All fault injection and adversarial scenarios run only in an isolated, explicitly authorised lab.
4. **Unknown is a valid state.** Missing evidence must produce abstention or human review, not invented certainty.
5. **Reproducible ground truth.** Labels come from simulator state and deterministic oracles, not an LLM judge.
6. **Measure the model separately from the system.** Report model metrics and end-to-end control outcomes independently.
7. **Spend credits deliberately.** Estimate dataset operations, inspect the proposed training recipe, and require explicit approval before any paid operation.

## Competition timing note

The official Adaptive Intelligence Challenge announcement states that submissions close December 17, 2026. The current date is December 18, 2026. Ask HackCulture whether late submissions or updates to existing submissions are accepted before assuming eligibility. The project remains useful as an independent open-source and research project.

## Source of truth

Adaption and OpenCode capabilities change. The URLs in `docs/research-and-references.md` and `setup/ADAPTION-OPENCODE.md` were checked on December 18, 2026. Re-check the live dashboard, supported-model catalogue, and credit estimate before launching jobs.
