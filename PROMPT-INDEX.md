# OpenCode Prompt Index

Run prompts in order. Do not batch all prompts into one request.

| Prompt | Purpose | Credit spend? |
|---|---|---|
| 00 | Inspect repo + Adaption catalog, no mutations | No |
| 01 | Architecture and threat model | No |
| 02 | Repo foundation | No |
| 03 | Simulator | No |
| 04 | Agent/MCP provenance scenario | No |
| 05 | Cryptographic verification | No |
| 06 | Network observation/faults | No |
| 07 | Recovery scenario | No |
| 08 | Evidence and dataset generator | No |
| 09 | Dataset validation/splits | No |
| 10 | Adaption seed dataset (estimate first) | Yes, if generated |
| 11 | Adaptive Data import/adaptation (estimate first) | Yes |
| 12 | AutoScientist run (explicit approval required) | Yes |
| 13 | Independent evaluation | Inference may incur cost depending on provider |
| 14 | Model integration | Depends on inference host |
| 15 | CLI/MCP/report | No Adaption spend |
| 16 | GitHub Action | External CI minutes may be consumed |
| 17 | Security review | Depends on models/tools used |
| 18 | Benchmark audit | No Adaption spend unless model eval uses hosted inference |
| 19 | Release readiness | Publishing/service fees depend on accounts |
| 20 | Research paper outline | No Adaption spend unless external research services are used |

Always inspect the live MCP tool catalog. If tool names/schema differ, adapt to the advertised schema rather than inventing a tool call.

## Git commit cadence

OpenCode must make periodic, meaningful local commits using Conventional Commits. Follow `docs/21-conventional-commits.md` and `prompts/21-periodic-conventional-commits.md`. Do not push without explicit approval.
