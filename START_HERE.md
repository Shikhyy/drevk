# Start Here — First 90 Minutes

This guide deliberately avoids spending Adaption credits before the engineering foundation exists.

## 0. Important context

DREVK is a proposed system, not a finished product. The first milestone is a tiny, repeatable Docker-based testbed that can produce ground-truth evidence for one scenario. Do not begin with Kubernetes, eBPF, a web dashboard, or 2,400 synthetic rows.

## 1. Create the repository

```bash
mkdir drevk && cd drevk
git init
```

Extract this kit into the repository root. Review `AGENTS.md` before starting OpenCode.

## 2. Connect OpenCode to Adaption (read-only verification first)

```bash
opencode mcp add adaption --global --url https://api.prod.adaptionlabs.ai/api/v1/mcp
opencode
```

In the OpenCode TUI, run `/mcps`, select `adaption`, and complete Adaption OAuth in the browser. Then run:

```bash
opencode mcp list
```

Ask OpenCode to list available datasets, training models and tools. Explicitly tell it not to create or adapt datasets and not to launch training yet.

The Adaption MCP server is separate from an Adaption inference provider. MCP grants dataset/training tools; configuring a hosted inference provider is optional and only needed if you want OpenCode's coding model itself to run through Adaption.

## 3. Ask OpenCode to inspect the kit

Use `prompts/00-repo-audit-and-plan.md`. Require a plan before implementation.

## 4. Build only the first vertical slice

Use prompts in this order:

1. `01-architecture-and-threat-model-review.md`
2. `02-repo-foundation.md`
3. `03-simulator-foundation.md`
4. `04-agent-provenance-scenario.md`
5. `05-cryptographic-verification.md`
6. `06-network-observation-and-faults.md`
7. `07-recovery-scenario.md`
8. `08-evidence-and-dataset-generator.md`
9. `09-dataset-validation-and-splits.md`

Do not move to model training until all scenario tests are deterministic and the dataset validator passes.

## 5. Only then use Adaption

Follow `setup/ADAPTION-TRAINING-RUNBOOK.md` and use prompts `10` through `14`. Start with a small seed dataset; do not treat generated examples as ground truth. Run the base-model evaluation before fine-tuning.

## Definition of the first milestone

A local command runs a sandbox scenario, produces an event/evidence manifest, checks the expected result through a deterministic oracle, and can reproduce the same result on a clean run.

## 6. Commit continuously

OpenCode is instructed to create meaningful local commits after independently complete, tested milestones using Conventional Commits. Read `docs/21-conventional-commits.md`. It must not push to GitHub without your approval.
