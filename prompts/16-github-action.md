# Prompt 16 — GitHub Action

Implement a GitHub Action for safe DREVK checks on infrastructure/security-related pull requests. Start with static parsing and safe sandbox scenarios only. Use least-privilege `permissions`, pin third-party actions to full commit SHAs, avoid exposing secrets to forked PRs, do not run untrusted code with privileged tokens, and publish redacted artifacts. Action must not deploy, change production infrastructure or contact arbitrary external targets. Add workflow tests and security documentation.
