# DREVK-TrustTraces Dataset Specification

## Purpose

Train and evaluate the specialist model on structured, evidence-grounded incident-to-rehearsal tasks.

## Dataset versions

- `DREVK-TrustTraces-0.1-seed`: small manually reviewed seed examples; not authoritative.
- `DREVK-TrustTraces-1.0`: simulator-backed authoritative dataset.
- `DREVK-TrustTraces-test-1.0`: held-out final evaluation set; never uploaded into training/adaptation.

## Proposed initial target

A reasonable initial experiment is approximately 2,400 examples. Illustrative distribution:

| Family | Target |
|---|---:|
| Agentic input/tool provenance | 400 |
| MCP/tool integrity and delegation | 300 |
| Artifact signatures/build provenance | 400 |
| Network trust/egress | 350 |
| Cloud availability/recovery | 350 |
| Compound cross-plane incidents | 300 |
| Benign/ambiguous/insufficient evidence | 300 |
| Total | 2,400 |

These are targets, not existing rows. Reduce the target if labels cannot be validated. Adaption's documented SFT minimum and current supported models must be checked before launch.

## Authoritative label generation

1. Create a scenario manifest with a known injected condition.
2. Run it in the isolated simulator.
3. Capture observed event and verifier outputs.
4. Ask the deterministic oracle to calculate expected state.
5. Build a normalized evidence package.
6. Generate the expected JSON response from controlled scenario rules/templates.
7. Run automated schema, evidence-reference and action-allowlist validation.
8. Human-review ambiguous and compound cases.

The language model must not be the authority for ground-truth labels.

## Train/validation/test split

Preferred initial split for 2,400 rows:
- Train: 1,800.
- Validation: 300.
- Test: 300.

Split by scenario template, topology family, service composition and fault seed. Do not randomly split adjacent variants of the same template across sets. Keep final test inputs sealed until the model and evaluation protocol are frozen.

## Row format

Required columns:
- `prompt`: full evidence package and instruction.
- `completion`: exact JSON response.
- `case_id`: stable identifier (metadata, not necessarily model input).
- `scenario_family`: label for analysis.
- `scenario_template`: leakage control metadata.
- `environment_id`: simulator build/topology.
- `ground_truth_ref`: reference to oracle output.

Map only `prompt` and `completion` to standard SFT columns unless Adaption's current UI/API requires otherwise.

## Quality rules

- Every evidence reference exists in prompt evidence.
- Every asset is present in supplied graph.
- Every action is in allowed enum.
- No secrets or real customer data.
- No unlicensed third-party incident data.
- Benign and ambiguous cases included.
- Unknown tool is not automatically malicious.
- Outage is not automatically classified as an attack.
- Valid signature does not imply approved signer or valid provenance.
- Signature/provenance results come from actual verifier fixtures.
- Timestamps, units, IDs and digests preserved exactly.

## Data card requirements

Document source, generation process, simulator versions, scenario coverage, known limitations, licences, privacy/redaction, split strategy and intended use.
