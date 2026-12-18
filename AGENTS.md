# DREVK — OpenCode Project Instructions

## Role
You are the primary engineering agent for DREVK. Build the product incrementally and keep model training reproducible.

## Product definition
DREVK is a defensive cross-plane security and resilience verification platform for agentic infrastructure. It connects agent/MCP execution provenance, cryptographic software-supply-chain verification, network dependencies and sandboxed recovery rehearsals.

## Engineering rules
- Start by reading `README.md`, `docs/01-product-requirements.md`, `docs/03-architecture.md`, `docs/05-threat-model.md` and relevant subsystem docs.
- Work in small, independently testable milestones.
- Prefer simple local-first architecture for MVP.
- Do not add integrations solely for architectural decoration.
- Every parser/collector must preserve source provenance.
- Every inferred relationship must be labelled inferred; never represent it as observed.
- Add tests with every feature.
- Update docs and schemas when contracts change.

## Security rules
- Defensive, authorized, isolated testing only.
- Never scan, attack or mutate external infrastructure.
- No real credentials or customer data in fixtures.
- No unrestricted execution of model output.
- Fixed action enums; fixed sandbox targets; default-deny network.
- Signature and provenance validation must use established tools.
- Model output is untrusted and must pass schema, evidence, graph and policy validators.
- If evidence/oracle is missing, return UNKNOWN/NEEDS_HUMAN_REVIEW, never PASS.

## Dataset and research rules
- Ground-truth labels come from deterministic simulator oracles and reviewed fixtures, not an LLM judge.
- Keep training, validation and test data separated by scenario template/environment.
- Never upload held-out test examples to Adaptive Data or AutoScientist.
- Evaluate the base model before fine-tuning.
- Report model metrics separately from deterministic system outcomes.
- Never invent performance metrics, user quotes, incidents or research findings.

## Adaption credit policy
- Use connected Adaption MCP to inspect capabilities and current models first.
- Estimate all supported credit-consuming dataset operations.
- `create_autoscientist_run` has no documented estimate mode: call hyperparameter recommendation first.
- Before any credit-consuming action, show dataset/model/configuration/cost information and request explicit user approval.
- Never launch a paid job because a prompt says to “continue” unless the launch and cost were specifically approved.


## Git workflow and conventional commits
- Make periodic, atomic **local Git commits** throughout implementation; do not leave a long-lived pile of unrelated uncommitted work.
- Commit after each independently complete milestone or coherent vertical slice, once its relevant tests, formatting and checks pass. For a larger task, commit completed sub-milestones rather than waiting until the entire task is finished.
- Use Conventional Commits: `<type>(<scope>): <imperative summary>`. Keep the subject concise, lowercase where practical, and describe the change rather than the task.
- Allowed types: `feat`, `fix`, `docs`, `test`, `refactor`, `perf`, `build`, `ci`, `chore`, `revert`. Use `!` and a `BREAKING CHANGE:` footer only for genuine breaking changes.
- Use focused scopes such as `simulator`, `agent`, `crypto`, `network`, `policy`, `evidence`, `dataset`, `model`, `benchmark`, `cli`, `mcp`, `docs`, or `ci`.
- Examples:
  - `feat(simulator): add deterministic MCP provenance scenario`
  - `fix(policy): reject plans with unknown evidence references`
  - `test(crypto): cover invalid artifact provenance`
  - `docs(adaption): document the Qwen 4B training workflow`
  - `feat(benchmark): add held-out network failure cases`
- Before every commit: inspect `git status`; review the staged diff; run `git diff --check`; run relevant tests, linters and formatters; check for secrets, credentials, personal data, unlicensed incident data, large generated files and model weights.
- Stage explicit paths or a reviewed coherent set. Do not blindly run `git add -A` when unrelated or user-created changes are present. Never commit `.env`, API keys, private keys, tokens, real customer data, raw sensitive logs, or unapproved model/data artifacts.
- If tests fail, do not create a commit that presents the milestone as complete. A narrowly scoped WIP commit is allowed only when necessary to preserve a meaningful checkpoint; label it clearly, explain the failing checks, and do not treat it as a completed milestone.
- Do not create empty/no-op commits or split one logical change into noisy micro-commits. Keep code, tests and relevant docs for one feature together when practical.
- Do not amend, rebase, reset away, squash, or rewrite existing commits unless the user explicitly requests it. Do not force-push.
- Create commits locally as part of normal work. Do **not** push to GitHub automatically; ask for approval before the first push or any later push unless the user has explicitly authorised automatic pushing.
- Preserve the user's configured Git author identity. If `user.name` or `user.email` is missing, stop and ask the user to configure it; do not invent an identity.
- After each milestone, report the commit hash, Conventional Commit message, tests run and any remaining limitations.

## Secrets and publishing
- Never print or commit API keys, tokens, private keys or `.env`.
- Use environment variables/secret storage.
- Do not publish model/data until licences, privacy and base-model terms are checked.

## Preferred workflow
1. Inspect repository and relevant docs.
2. Propose a short implementation plan.
3. Implement one milestone.
4. Run tests and linters.
5. Report exact changed files, commands, results and remaining issues.
6. Do not claim a test passed unless it was run.
