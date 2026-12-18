# Trust Graph and Evidence Data Model

## 1. Entity model

Initial node types:

- `service`
- `workload`
- `agent`
- `tool`
- `identity`
- `artifact`
- `registry`
- `policy`
- `network_endpoint`
- `provider`
- `backup`
- `recovery_procedure`

Initial relationship types:

- `calls`
- `trusts`
- `signs`
- `built_by`
- `deploys`
- `reads_from`
- `writes_to`
- `communicates_with`
- `authorized_by`
- `depends_on`
- `delegates_to`
- `restores_from`

## 2. Relationship evidence

Each edge must include:

```json
{
  "edge_id": "edge-001",
  "source_node": "service-api",
  "relationship": "depends_on",
  "target_node": "database-primary",
  "status": "observed",
  "evidence_refs": ["ev-001", "ev-004"],
  "collector": "compose-parser/0.1.0",
  "collected_at": "2026-12-18T00:00:00Z",
  "confidence": "high"
}
```

Allowed status values: `declared`, `observed`, `verified`, `inferred`, `unknown`.

Never collapse declared and observed dependencies into one unqualified edge.

## 3. Evidence item

```json
{
  "evidence_id": "ev-001",
  "kind": "artifact_signature_verification",
  "source_type": "cosign_result",
  "source_ref": "scenario/supply-chain/verification.json",
  "content_sha256": "<64-hex-digest>",
  "collected_at": "2026-12-18T00:00:00Z",
  "collector_version": "0.1.0",
  "trust_level": "tool_verified",
  "redactions": [],
  "attributes": {
    "signature_valid": false,
    "expected_identity_match": false
  }
}
```

Use placeholders in examples; do not invent actual digests and claim they are real.

## 4. Event envelope

Every event should have:
- `event_id`
- `scenario_id`
- `run_id`
- `trace_id`
- `span_id` if available
- `event_type`
- `source_component`
- `observed_at`
- `sequence_number`
- `payload`
- `integrity` metadata

## 5. Data provenance

- Preserve the original source reference.
- Record parser/collector version.
- Record whether a value is directly observed, declared, derived or inferred.
- Preserve timestamps and time zones.
- Hash raw evidence where permitted.
- Redact secrets before logging or training export.
- Never include live credentials in benchmark fixtures.
