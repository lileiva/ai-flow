# Changelog

## [0.1.4] - 2026-12-24

0.1.3 was never published as a release: its darwin_arm64 smoke run never got a runner, which blocked publishing. 0.1.4 contains all of 0.1.3's changes, listed under 0.1.3 below.

### Fixed

- The release workflow publishes when the darwin_arm64 smoke run is cancelled before it starts, because no hosted macOS arm64 runner was available. It checks with the Actions API that the job ran no step; a darwin_arm64 smoke run that started and failed, timed out or was cancelled still stops the release, as does any other failed smoke run. The release notes then say that the darwin_arm64 binary was not smoke tested and is verified by checksum, and the run shows a warning.
- The smoke runs time out after 15 minutes.

## [0.1.3] - 2026-12-21

### Fixed

- The evidence note of `github-actions/prod-deploy-uses-environment` for an external reusable workflow call now reads `it passes the environment as input "cluster" instead of "environment"`. The old wording, "not as an environment input", seemed to contradict an `environmentInputs` list that names `cluster`.
- `github-actions/prod-environment-reviewers` asks GitHub about the environment that a production deploy through an external reusable workflow passes by name, such as `environment: production` or a `prodEnvironments` name passed as `cluster`. The evidence points at the calling job. An expression names an environment only at run time, so it is still not queried.
- When a reusable workflow call spells one environment input in several cases, such as `Environment` and `environment`, the input is matched in a fixed order: the exact spelling first, then the other spellings in sorted order. Before, Go's random map order decided which spelling the evidence named.
- The README says that a QA job `environment:`, such as `staging`, keeps a workflow QA, like a QA file name or `name`.
- The `github-actions` pack is now version 0.1.2.

## [0.1.2] - 2026-12-21

### Added

- `github-actions` option `environmentInputs`: the `with:` inputs of a reusable workflow call that pick the environment it deploys to, for a call that passes the target under another name, such as `"environmentInputs": ["environment", "cluster"]`. The default is `["environment", "env", "stage"]`, the inputs 0.1.1 matched, and a configured list replaces it rather than adding to it. Names match in any case; a value that is not a list of non-empty strings stops the check with an error naming the option. When the matched input of an external call is not `environment`, the evidence says so.
- A reusable workflow call whose literal environment input is named in `prodEnvironments` is a production deploy too.
- The `github-actions` pack is now version 0.1.1.

### Fixed

- `github-actions/prod-environment-reviewers` and `github-actions/post-deploy-smoke` use the same production deploy detection as `github-actions/prod-deploy-uses-environment`, so they now see a production deploy made through a reusable workflow call on a push to main or master: the reviewers check asks about the environments a called workflow of the repository declares, and the smoke check scores the deploy.
- A workflow whose file name, name or job environment says QA, such as `deploy-staging.yml`, stays QA even when it runs on a push to main and passes an environment input to a reusable workflow. Only a QA verdict taken from the push branch filter gives way to such a call. `prodDeployWorkflows` still makes the workflow production.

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
