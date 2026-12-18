# Prompt 17 — Independent Security Audit

Use the `security-reviewer` subagent in read-only mode. Review actual code for unsafe model-output execution, authorization bypass, task/agent identity confusion, MCP provenance loss, signature/provenance mistakes, egress allowlist bypass, sandbox escape, secret leakage, evidence tampering, replay, race conditions and fail-open behavior. Reproduce findings only in the local simulator. Return severity, exact file/line, impact, reproduction and fix. Do not claim comprehensive security certification.
