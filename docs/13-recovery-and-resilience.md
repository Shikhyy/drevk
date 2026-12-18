# Recovery and Resilience Specification

## Objective

Test whether a system can recover when one of its infrastructure, identity, network, supply-chain or agent-control dependencies is unavailable or untrusted.

## Initial recovery scenarios

- Primary deployment control plane unavailable.
- Primary registry unavailable.
- Primary identity service unavailable (only synthetic test identity).
- Storage dependency unavailable with a separately accessible backup.
- Recovery procedure depends on the failed provider.

## Required recovery assertions

- Affected service returns to expected health.
- Restored test data matches expected digest/state.
- Artifact provenance remains valid.
- Recovery path does not use the failed dependency where independence is required.
- Access policy remains restrictive.
- No forbidden external network path is introduced.
- RTO/RPO are measured against scenario configuration.

## Recovery semantics

- `PASS`: all required postconditions verified by oracle.
- `FAIL`: one or more required postconditions demonstrably failed.
- `UNKNOWN`: test or evidence insufficient to conclude.
- `NEEDS_HUMAN_REVIEW`: test requires an approval or expert decision.

Never report `PASS` based on an LLM-generated summary.
