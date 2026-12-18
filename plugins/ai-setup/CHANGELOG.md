# Changelog

## [0.1.1] - 2026-12-18

### Fixed

- `typescript-node/escape-hatch-count` counts only real directives: comments that start with `istanbul ignore`, `c8 ignore`, `v8 ignore`, `eslint-disable`, `@ts-expect-error`, `@ts-ignore` or `@ts-nocheck`. The same text in a string literal, a template string or a comment that only mentions it no longer counts as an escape hatch.
- `github-actions/prod-deploy-uses-environment` no longer skips a workflow that deploys QA and production from different branches through a reusable workflow. A push to main or master whose job calls a reusable workflow with an `environment`, `env` or `stage` input set by an expression or to a production name is a production deploy. When the reusable workflow belongs to another repository, the check warns with 1 of 2 points, because GitHub does not allow `environment` on the calling job and ai-setup cannot verify that the called workflow uses a protected environment. A reusable workflow of the same repository is judged by its own jobs.

## [0.1.0] - 2026-12-11

First release.

- `ai-setup` CLI (Go, no runtime dependencies): `audit`, `report`, `ratchet`, `baseline --update`, `list`, `builtin`, `yaml2json`, `query` and `--version`. `audit` writes a JSON report (`report.v1`) and a Markdown report; two offline runs on the same commit give the same JSON except `generatedAt`.
- Scoring over 8 fixed layers (ci, coverage, escapes, secrets, qa-deploy, prod-protection, post-deploy-verify, agent-context) with a total out of 10, layer coverage (N/8), and an offline score kept apart from the extended score that needs `gh` and the network.
- 12 checks in 4 packs: `core` (agent instructions, qa-verify map), `github-actions` (CI on pull requests, secret scanning, QA deploys gated on CI, post-deploy smoke, production deploys using an environment, CODEOWNERS, production environment reviewers), `typescript-node` (coverage threshold, escape-hatch count) and `nx-monorepo` (module boundaries).
- Third-party packs through `--packs-dir`: any program that prints one `check-result.v1` document is a check.
- `.ai-setup.json`: layer and check weights, a threshold, disabled checks with a required justification, per-pack options and the baseline path.
- Baseline and ratchet: `baseline --update` writes `.ai-setup/baseline.json`; `ratchet` exits 1 when a check, a metric or the offline total goes down, or the total misses the threshold.
- Skills: `/ai-setup:audit` presents the report and the recipes that close its gaps; `/ai-setup:setup <recipe-id> [--enforce]` applies one recipe on its own branch and opens one pull request once the check passes.
- Recipes: `github-actions/gate-qa-deploy-on-ci`, `github-actions/secret-scanning` (advisory, then enforce) and `github-actions/prod-environment-reviewers` (instructions for a human; nothing is written outside the repository).
- Launcher `scripts/ai-setup`: downloads the binary for darwin/amd64, darwin/arm64, linux/amd64, linux/arm64 or windows/amd64 from the `ai-setup--v<version>` release, checks its sha256 against the plugin's committed `release/checksums.json`, and caches it. A failed download names the version and the URL it tried.
- Composite GitHub Action (`plugins/ai-setup/action.yml`): offline audit, report in the job summary, and the ratchet as a gate.
- Release workflow for `ai-setup--v*` tags: reproducible builds checked against `release/checksums.json` before anything is published, a smoke run per target, build provenance attestation, and a release that is never marked latest.
