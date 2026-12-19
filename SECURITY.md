# Security Policy

DREVK is a defensive security research project. Its simulator, fixtures
and model are synthetic and isolated; it must never be pointed at real
infrastructure.

## Reporting a vulnerability

Please report security vulnerabilities privately rather than opening a
public issue:

- Use GitHub's private vulnerability reporting: **Security → Report a
  vulnerability** on https://github.com/Shikhyy/drevk, or
- Open a draft security advisory if available, or contact the maintainer
  through the repository.

Include: affected component, reproduction steps, impact, and any
suggested mitigation. We aim to acknowledge reports within 7 days.

## Scope

In scope: the Go simulator/oracle/validators, dataset pipeline, MCP local
gateway, demo tooling, and published model artifacts (e.g., a model that
reliably emits unsafe or contract-violating plans).

Out of scope: findings requiring physical access, social engineering, or
attacks against third-party services (Adaption, Hugging Face, Kaggle).

## Notes for evaluators

- Model output is untrusted by design; do not execute model-produced
  plans outside the deterministic validators.
- All fixtures are synthetic — strings resembling credentials in tests
  are intentional and must not be treated as leaked secrets.
