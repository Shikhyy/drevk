# Adaption dataset audit (2026-12-19)

Dataset `41e2cadd-c587-44b1-8e91-e5f04adc815c` ("drevk-training-seed-v2 (augmented)", 1,118 rows) was downloaded and audited row-by-row against the dre-v1 contract (`schemas/drevk-plan.schema.json`).

## Method
For each row: parse `original_prompt` as the dre-v1 evidence package, parse `original_completion` as the plan JSON, then check schema_version, classification enum (11 values), severity enum, required fields, test_plan environment/actions enums, and evidence_refs resolvable against evidence IDs present in the prompt package.

## Result
- 1,118 rows total; 939 have a well-formed dre-v1 prompt; 936 parse as JSON completions.
- Only **18 rows are fully contract-valid** — these are the unchanged seed rows.
- Dominant rejection reasons: `test_plan` not an object (615), invalid severity casing/values (e.g. "Critical", "high"; ~900 rows), invalid environment (303), invalid classification (free-text labels like "Lateral Movement / Credential Theft", "Supply Chain Compromise"; ~180 rows), unresolved evidence refs.
- The augmentation invented generic cybersecurity incidents (Pass-the-Hash, DNS tunnelling, DLL sideloading) rather than preserving the rigid dre-v1 evidence-package contract.

## Decision
The 1,118-row augmented dataset is **not usable for training**. Training corpus is instead produced deterministically by the simulator variant generator (`research/variant-gen/gen_variants.py`), which preserves oracle-derived labels and evidence integrity. The raw download is not committed (third-party generated content, unclear licence).
