# DREVK — Executive Brief

## One sentence

DREVK is an open-source cross-plane security and resilience verification platform that turns structured incident evidence into safe, executable sandbox rehearsals for agentic cloud infrastructure.

## The problem

Cloud-native applications increasingly depend on external identity providers, source-control platforms, CI systems, package registries, artifact signing systems, network services, model/tool providers and autonomous agents. These dependencies create coupled failure and trust boundaries.

An outage can remove the control plane needed to recover. A compromised build process can produce artifacts that appear operationally valid but have unacceptable provenance. An agent can receive untrusted content and attempt actions outside its original task. A network path can differ from declared architecture. A backup or recovery procedure can depend on the same provider that failed.

Monitoring can report symptoms. A runbook can describe intended recovery. A vulnerability scanner can list known weaknesses. None of those alone proves that a specific environment can safely contain and recover from a compound incident.

## The product proposition

DREVK builds an evidence-backed view of four connected planes:

1. **Agentic execution:** agent identities, MCP tools, tool schemas, argument provenance, delegation and authorization.
2. **Cryptographic trust:** artifact signatures, signer identity, build provenance, SBOMs and update metadata.
3. **Network and infrastructure:** declared and observed dependencies, service identities, allowed egress and failure domains.
4. **Resilience:** containment actions, independent recovery paths, backups, recovery objectives and post-recovery verification.

A specialist model proposes an incident interpretation and constrained rehearsal plan. Deterministic validators check evidence references, graph membership, policy, signatures and allowed actions. A sandbox runner executes only approved scenarios. An oracle establishes whether the expected outcome occurred.

## Why a custom model?

The model's narrow job is **evidence-grounded incident-to-rehearsal planning**: map a compound incident to affected trust boundaries, choose relevant tests, state expected invariants, identify uncertainty and specify approval requirements. It does not sign artifacts, grant permissions, execute arbitrary commands, or determine cryptographic validity.

## Initial users

- Platform engineering and SRE teams.
- DevSecOps and product-security engineers.
- Teams operating MCP-enabled or tool-using agents.
- Cloud-native startups with a small security/reliability function.
- Open-source maintainers of infrastructure and agent integrations.

## Initial wedge

A local-first CLI and Docker-based lab that can reproduce four representative scenarios: untrusted MCP input, invalid artifact provenance, unauthorized network egress, and a cloud/control-plane dependency outage. Keep the first vertical slice small enough for a solo developer to validate.

## What success looks like

- Users can reproduce a scenario locally without cloud credentials.
- Each finding cites evidence and a source artifact.
- Unsafe actions are blocked by deterministic policy.
- DREVK-Bench contains held-out scenario templates and reproducible oracles.
- DREVK-4B improves a clearly defined model task over its base checkpoint.
- The open-source CLI is useful without a paid hosted service.
