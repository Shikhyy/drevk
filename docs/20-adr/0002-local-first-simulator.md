# ADR 0002 — Local-First, Disposable Simulator

- Status: Accepted for MVP
- Date: 2026-12-18

## Context
The project needs repeatable ground truth and must avoid unauthorized testing or cloud spend.

## Decision
MVP scenarios run in disposable Docker Compose environments with synthetic identities, artifacts, data and network targets. No production credentials or arbitrary external destinations are permitted.

## Consequences
- Reproducible datasets and evaluation.
- Lower initial operational cost.
- Some production fidelity is deferred.
- Cloud/Kubernetes integrations can be added after the oracle and scenario contracts are stable.
