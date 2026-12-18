# Risk Register

| Risk | Impact | Mitigation |
|---|---|---|
| Scope too broad | High | Limit MVP to four reproducible scenarios and Docker Compose. |
| Model is decorative | High | Define a narrow output task and compare base vs adapted model. |
| Synthetic data is low quality | High | Ground labels in simulator oracle; human-review ambiguous cases. |
| Test leakage | High | Split by scenario template/environment; seal final set. |
| Model hallucinates evidence | High | Exact evidence-ID validation; deterministic validators. |
| Unsafe sandbox actions | Critical | Fixed actions, allowlist, disposable env, default-deny network, approval. |
| Cryptographic misuse | High | Use established Sigstore/Cosign/in-toto tools; no custom protocol. |
| Network tests target external systems | Critical | Fixed local inventory, no arbitrary targets, egress deny. |
| Adaption costs exceed credits | Medium/High | Estimate operations, one initial SFT run, explicit approval. |
| Current model unavailable | Medium | Query Adaption live supported-model list before run. |
| Name/package conflict | Medium | Check GitHub, package registries, domains and trademarks before public brand commitment. |
| Challenge deadline passed | High for current competition | Confirm late-entry/update policy; continue product independently. |
| Overclaiming novelty | High | Compare against related work and state bounded research contribution. |
