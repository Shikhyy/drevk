# Connect Adaption to OpenCode

**Official docs:** https://docs.adaptionlabs.ai/tools/opencode/ and https://docs.adaptionlabs.ai/tools/mcp/

## A. Connect Adaption MCP (dataset and training tools)

Run:

```bash
opencode mcp add adaption --global --url https://api.prod.adaptionlabs.ai/api/v1/mcp
```

Then:

```bash
opencode
```

Inside the TUI run `/mcps`, select `adaption`, and complete OAuth in the browser. Verify:

```bash
opencode mcp list
```

The MCP connection does not require an Adaption inference API key when OAuth works. It is separate from the inference provider.

## B. Verify read access before write operations

Ask OpenCode to:

- List available datasets.
- List Invent domains/subdomains.
- List available training models.
- List AutoScientist runs.
- Show available tools.

Explicitly prohibit dataset creation, adaptation, augmentation, and training during this initial inspection.

## C. Optional Adaption inference provider

Only configure this if you want OpenCode itself to use Adaption-hosted models for coding. It is not required to use Adaption MCP.

Create an API key in Adaption Settings → API keys. Export it securely:

```bash
export ADAPTION_API_KEY="<YOUR_KEY>"
```

Use the current official OpenCode provider configuration in `setup/opencode.adaption-provider.example.jsonc`. Add only model IDs visible to your organization in Adaption's Models page. Never copy an example model ID blindly.

## D. Credit safety

Adaption MCP documentation says dataset adaptation, augmentation, translation, localization, dataset generation and AutoScientist training can consume credits. `estimate: true` is supported for dataset generation/adaptation/augmentation and related data operations. `create_autoscientist_run` does not have an estimate mode; call `recommend_autoscientist_hyperparameters` first and review the recipe. Require human approval before every credit-consuming launch.

## E. Available tool categories

The documented MCP catalog includes dataset list/get/status/evaluation/import/adaptation/augmentation, Invent domain listing and generation, training-model listing, AutoScientist recommendation/run/list/get and related export operations. Tool names and schemas can change; inspect the live MCP catalog before calling them.

## F. Troubleshooting

- Needs authentication: run `/mcps` and complete OAuth.
- Wrong organization: sign out/re-authenticate and choose the correct organization.
- Missing scope: create/authorize credentials with the documented read/write scopes.
- 429: avoid parallel jobs; wait and retry.
- 502/503: check service/model availability; do not repeatedly launch jobs.

## Official docs checked 2026-12-18

- https://docs.adaptionlabs.ai/tools/opencode/
- https://docs.adaptionlabs.ai/tools/mcp/
- https://docs.adaptionlabs.ai/autoscientist/overview
