# Prompt 09 — Dataset Validator and Leakage Audit

Implement strict dataset validation. Check JSON syntax, prompt/completion fields, output schema, evidence references, graph node references, allowed actions, labels vs oracle, secret redaction, source provenance, exact duplicates and near-duplicate scenario templates. Split by scenario template and environment, not random rows only. Add a leakage audit and summary statistics. Fail the pipeline on any invalid reference, unsupported action, secret pattern or split collision. Include unit/property-based tests and a reproducibility test.
