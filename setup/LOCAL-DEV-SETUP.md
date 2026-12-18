# Local Development Setup

## Recommended first environment

Use the simplest available local setup. On a laptop with limited RAM/disk, avoid running a full Kubernetes cluster initially.

Required:
- Git.
- Docker Desktop or compatible Docker Engine/Compose.
- Go toolchain compatible with `go.mod` once created.
- Node.js LTS and package manager compatible with lockfile.
- Python 3.11+ (confirm package compatibility before pinning).
- `jq` for local JSON inspection.
- Optional: Cosign, OPA, Toxiproxy CLI.

## Environment variables

Copy `.env.example` to `.env` only if needed. Never commit `.env`.

## First commands (once implementation exists)

```bash
make help
make lint
make test
make simulator-up
make scenario-agent-provenance
make simulator-down
```

The actual targets must be implemented and documented by OpenCode. Do not add placeholder targets that appear successful but do nothing.

## Resource discipline

- Start with one or two containers and SQLite.
- Avoid simultaneous large model serving and Docker experiments on a low-memory laptop.
- Use cloud/hosted inference for model evaluation if local RAM is insufficient.
- Keep datasets and Docker volumes small; add a cleanup command that never deletes user files outside the project.
