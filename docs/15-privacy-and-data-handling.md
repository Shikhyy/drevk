# Privacy, Secrets and Data Handling

## Defaults

- Local-first operation.
- No telemetry upload by default.
- No real credentials in simulator fixtures.
- No customer data in training dataset.
- Redact tokens, private keys, cookies, authorization headers and sensitive environment values.
- Keep raw traces outside public benchmark releases unless explicitly licensed and anonymized.

## Training data

Publish only synthetic simulator evidence and legally redistributable data. Do not scrape private repositories, incident tickets or customer environments. If public postmortem data is used, record the source and licence/terms and transform only what is permitted.

## Secrets

- Use environment variables or a secrets manager.
- Commit `.env.example`, never `.env`.
- Do not print secrets in model prompts, logs or error traces.
- Rotate any key accidentally committed.

## Model provider

Document what evidence is sent to hosted inference. Provide local/self-hosted inference option where practical. Offer deterministic-only mode if no model provider is configured.

## Retention

MVP keeps evidence local. Users can delete scenario runs and generated reports. Define retention clearly before adding any hosted service.
