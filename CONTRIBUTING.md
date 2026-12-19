# Contributing

Thanks for your interest in DREVK. This project values small, reviewable,
well-tested changes.

## Ground rules

- **Defensive security only.** No scanning, attacking or mutating external
  infrastructure. All fixtures stay synthetic — never commit real
  credentials, customer data or incident logs.
- **Oracle-grounded labels.** Dataset labels come from the deterministic
  simulator oracle, never an LLM judge.
- **Model output is untrusted.** Any change that lets model output bypass
  schema, evidence, graph or policy validation is rejected by design.
- **No secrets in commits.** Use environment variables; run a secret scan
  before pushing.

## Development setup

```bash
go build ./... && go test ./... && make check
python3 -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt
python3 research/eval-harness/test_evaluate.py
```

## Workflow

1. Fork and branch from `main`.
2. Keep commits atomic and use Conventional Commits
   (`feat(scope): ...`, `fix(scope): ...`, `docs: ...`).
3. Add tests with every feature; update docs and schemas when contracts
   change.
4. Ensure `go test ./...`, `make check` and the Python tests pass.
5. Open a pull request with a clear description and test evidence.

## Reporting issues

Use GitHub Issues for bugs and feature requests. For security
vulnerabilities, follow `SECURITY.md` — do not open public issues.
