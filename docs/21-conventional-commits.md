# Git workflow and Conventional Commits

OpenCode must make periodic, meaningful **local commits** as part of normal DREVK development. Do not wait until the entire project is finished.

## Commit cadence

1. Make a small, coherent implementation change.
2. Add or update tests and relevant documentation.
3. Run formatting, linting, type checks and the relevant tests.
4. Review the staged diff and `git diff --check`.
5. Check that no secrets, personal/customer data, unlicensed material, raw sensitive logs, large generated datasets or model weights are included.
6. Create a local commit when the milestone/vertical slice is independently complete.
7. Report the commit hash, message and verification results.

For a large milestone, commit independently completed sub-milestones. Avoid both extremes: one giant end-of-project commit and noisy commits for every trivial file edit.

## Message format

Use: `<type>(<scope>): <imperative summary>`

Allowed types: `feat`, `fix`, `docs`, `test`, `refactor`, `perf`, `build`, `ci`, `chore`, `revert`.

Examples:

- `feat(simulator): add deterministic MCP provenance scenario`
- `fix(policy): reject plans with unknown evidence references`
- `test(crypto): cover invalid artifact provenance`
- `docs(adaption): document the Qwen 4B training workflow`
- `feat(benchmark): add held-out network failure cases`
- `ci(github): add sandbox resilience workflow`

Use a `BREAKING CHANGE:` footer only when an actual compatibility break is introduced.

## Git safety rules

- Inspect `git status` before staging. Stage explicit files or a reviewed coherent set; do not blindly stage unrelated user changes.
- Never commit `.env`, API keys, access tokens, private keys, customer data, sensitive raw logs or data without redistribution rights.
- Keep large model weights and generated artifacts out of ordinary Git history; use the agreed model/dataset release mechanism.
- If relevant tests fail, do not label the commit as a completed milestone. A clearly labelled WIP checkpoint is permitted only when needed to preserve useful work, with the failure disclosed.
- Do not create empty commits or meaningless micro-commits.
- Never amend, rebase, squash or rewrite existing commits unless the user explicitly asks. Never force-push.
- Commit locally automatically as part of the workflow, but do not push to GitHub without explicit user approval.
- Preserve the configured Git author. If author name/email is missing, ask the user to configure it instead of inventing one.

## Milestone report

After each milestone, report:

- Commit hash and exact commit message.
- Files or feature area included.
- Tests, linters and checks run, with actual outcomes.
- Known failures, limitations or follow-up work.
