# Network and Agentic Security Specification

## Network evidence

Track three distinct views:

1. Declared dependencies from Compose/workflow/configuration.
2. Observed connections from local instrumentation or test proxy logs.
3. Permitted connections from explicit policy.

Report differences without assuming every undeclared connection is malicious; it may be a parser gap, test artifact or newly introduced legitimate dependency.

## Initial network capabilities

- Docker network segmentation.
- Local service-to-service connection logs.
- Toxiproxy-controlled latency, connection failure and response delay.
- Egress allowlist test cases.
- TLS identity metadata from test endpoints where available.

Future: eBPF/Cilium/Hubble runtime flow collection, SPIFFE/SPIRE workload identity integration, DNS security analysis and Kubernetes NetworkPolicy validation.

## Agent/MCP evidence

Capture, where supported:
- Agent/task ID.
- Agent identity and delegated capability reference.
- MCP server identity and tool name.
- Tool schema version/fingerprint.
- Argument digest and redacted argument provenance.
- Source labels for values (operator, trusted config, retrieved content, tool output, model-generated).
- Requested action and policy result.
- Tool response/outcome.

Do not treat OpenCode session metadata or any client-supplied correlation ID as authentication. Authentication must come from verified credentials/transport and server-side identity.

## Agentic security scenarios

- Indirect prompt-injection text in an untrusted document.
- Tool descriptor/schema drift.
- Tool argument sourced from untrusted content.
- Delegation beyond parent capability.
- Agent-to-agent message lacking expected integrity/identity.
- False success claim after tool failure.
- Benign content that mentions suspicious strings but is not an instruction.

## Enforcement

The model can identify a possible violation and propose a test. Deterministic policy evaluation must block unauthorized actions. Human approval is required for privileged or state-changing tests unless the sandbox policy explicitly pre-authorizes the scenario.
