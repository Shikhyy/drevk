# Prompt 21 — Periodic Conventional Commits

From this point onward, maintain the repository using periodic, meaningful local Git commits. Read `AGENTS.md` and `docs/21-conventional-commits.md` first.

For every implementation milestone:
1. Inspect `git status` and identify pre-existing/user changes.
2. Implement one coherent, independently testable vertical slice.
3. Add/update tests and relevant docs.
4. Run appropriate formatters, linters, type checks, tests and `git diff --check`.
5. Inspect the exact staged diff and scan for secrets, private data, unlicensed data, large generated artifacts and model weights.
6. Stage only the intended files.
7. Create a local commit using `<type>(<scope>): <imperative summary>`.
8. Report the hash, message, checks and any limitations.

Use allowed types: `feat`, `fix`, `docs`, `test`, `refactor`, `perf`, `build`, `ci`, `chore`, `revert`. Prefer scopes such as `simulator`, `agent`, `crypto`, `network`, `policy`, `evidence`, `dataset`, `model`, `benchmark`, `cli`, `mcp` and `docs`.

Do not make noisy micro-commits, do not wait for one giant final commit, do not commit secrets or raw sensitive data, do not amend/rebase/squash/rewrite existing commits, and never force-push. Commit locally without asking each time, but ask the user before pushing to any remote. Preserve the user's Git author configuration; if missing, ask for it rather than inventing an identity.

Before beginning, inspect the repository's current Git state. Do not include unrelated changes in the first commit.
