# Scope, Non-Goals and Milestones

## MVP scope

The first MVP must prove one coherent end-to-end story, not implement every technology in the architecture diagram.

### Required vertical slice

- A Docker Compose lab with one sample service, one MCP server, one simulated artifact registry and an evidence journal.
- One agentic provenance scenario.
- One artifact signature/provenance scenario.
- One network-policy/fault scenario.
- One dependency outage/recovery scenario.
- A deterministic scenario oracle.
- A JSONL dataset generator and validator.
- A base-vs-adapted model evaluation harness.
- A CLI that runs and reports these scenarios.

### First release format support

- Docker Compose service declarations.
- GitHub Actions workflow YAML.
- CycloneDX JSON SBOM.
- SPDX JSON where practical.
- DREVK normalized MCP event JSON.
- DREVK scenario YAML/JSON.

## Explicit non-goals for MVP

- Production Kubernetes mutation.
- Autonomous cloud remediation.
- Live exploitation or scanning of external infrastructure.
- Full SIEM functionality.
- Endpoint detection and response.
- Building a new cryptographic protocol.
- Blockchain-based logging.
- Training a multimodal model.
- Training an RL policy.
- Multi-cloud enterprise dashboard.
- Guaranteed detection of all attacks.

## Milestones

### M0 — Repository and contracts
Deliver: architecture, threat model, schemas, AGENTS.md, CI skeleton.
Exit: schemas reviewed and baseline project checks run.

### M1 — Deterministic lab
Deliver: Docker Compose environment, event journal, scenario runner and oracle.
Exit: one scenario replays identically from a clean environment.

### M2 — Four scenarios
Deliver: agent provenance, artifact provenance, network boundary, dependency outage/recovery.
Exit: each scenario has expected preconditions, injected condition, observations and assertions.

### M3 — Dataset pipeline
Deliver: generator, validators, train/validation/test split and dataset card.
Exit: zero invalid schema/evidence references; scenario-template leakage checks pass.

### M4 — Adaption experiment
Deliver: baseline, Adaptive Data result, AutoScientist run, checkpoint and post-training evaluation.
Exit: honest measured result; no claim of improvement if absent.

### M5 — Product integration
Deliver: CLI, report, MCP interface, local model adapter and CI integration.
Exit: another developer can install and run one supported scenario using docs.

### M6 — Public release
Deliver: GitHub repository, model card, Hugging Face artifact, Kaggle notebook, benchmark release and demo.
Exit: licences, reproducibility, security review and release checklist complete.

Status (December 2026): M0–M3 are implemented locally (simulator, scenarios S1–S5, dataset generator/validator with 24 accepted rows and 7 valid adverse diagnostics, frozen 2-row sealed test split, `drevk dataset generate|validate`). M4 has 2 completed Adaption runs (seed generation and train adaptation, 9/70 credits); no AutoScientist training run has completed yet.

## Scope rule

A new integration is not accepted into MVP unless it directly supports one of the four scenarios or is required for training/evaluation. Put all other integrations in `docs/ROADMAP.md`.
