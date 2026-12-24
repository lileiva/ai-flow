# ai-setup

Audits how ready a repository is for AI-assisted delivery: CI gates, coverage thresholds, escape hatches, secret scanning, gated QA deploys, production protection, post-deploy verification and agent context. Each check scores a layer; the layers add up to a total out of 10 that a ratchet keeps from going down.

## Install

ai-setup is listed in the ai-flow marketplace, the `.claude-plugin/marketplace.json` of the `lileiva/ai-flow` repository. On Claude Code 2.1.275 or later, install it in one step:

```text
/plugin install ai-setup --marketplace lileiva/ai-flow
```

On older versions, add the marketplace first, then install the plugin from it:

```text
/plugin marketplace add lileiva/ai-flow
/plugin install ai-setup@ai-flow
```

ai-setup works on its own. It does not need ai-flow, and ai-flow does not need it.

## What it measures

Every check belongs to one of 8 fixed layers. A layer's score is the weighted mean of its checks that pass (1), warn (between 0 and 1), fail (0) or error (0); checks that skip, are unavailable or are disabled do not count. A layer with no counted check has no coverage and stays out of the total. The total is the weighted mean of the covered layers, times 10, and the report shows the coverage as N/8.

ai-setup ships 12 checks in 4 packs. A pack runs only when the repository has its marker: `core` always, `github-actions` when `.github/workflows/` holds a workflow, `typescript-node` when `package.json` comes with `tsconfig.json`, `tsconfig.base.json` or a `typescript` dependency, and `nx-monorepo` when `nx.json` exists.

| Layer | Checks |
| --- | --- |
| ci | `github-actions/ci-on-pull-request`, `nx-monorepo/module-boundaries-effective` |
| coverage | `typescript-node/coverage-threshold-configured` |
| escapes | `typescript-node/escape-hatch-count` |
| secrets | `github-actions/secret-scanning-in-ci` |
| qa-deploy | `github-actions/qa-deploy-gated-on-ci` |
| prod-protection | `github-actions/prod-deploy-uses-environment`, `github-actions/codeowners-present`, `github-actions/prod-environment-reviewers` |
| post-deploy-verify | `github-actions/post-deploy-smoke`, `core/qa-verify-map-present` |
| agent-context | `core/agent-instructions-present` |

`github-actions/prod-environment-reviewers` is the one extended check: it asks GitHub, through `gh`, whether the production environment requires reviewers, so it needs `gh` and the network. Everything else reads only the files of the repository.

The offline score counts only the checks that need neither `gh` nor the network. `audit --offline` computes just that score; without `--offline`, the report also carries an extended score with every check that could run. The ratchet and the GitHub Action use the offline score only, so a network hiccup never fails a build.

`core/qa-verify-map-present` reads `qaVerify.map` from `.ai-flow.json` and passes when that file exists and parses as YAML or JSON. It never checks what the map says: its schema and the deploy status contract belong to ai-flow and are described in [`plugins/ai-flow/skills/_shared/qa-verification.md`](https://github.com/lileiva/ai-flow/blob/main/plugins/ai-flow/skills/_shared/qa-verification.md). Without `.ai-flow.json` the check skips.

## Skills

### `/ai-setup:audit`

Audits the repository you are in and presents the report: the offline total, the extended total when `gh` is signed in, the coverage N/8, the score of each layer, and every check that fails or warns with its evidence and the recipe that closes it. It writes the reports to a temporary directory and never writes to the repository. When the repository has no baseline yet, it explains how to adopt the ratchet (below) and leaves the decision to you.

### `/ai-setup:setup <recipe-id> [--enforce]`

Applies one recipe and opens at most one pull request. You start it yourself; the model never runs it on its own. The recipe id may be the full id or just its name (`secret-scanning`).

| Recipe | Fixes | Scope | Modes |
| --- | --- | --- | --- |
| `github-actions/gate-qa-deploy-on-ci` | `github-actions/qa-deploy-gated-on-ci` | in-repo | enforce |
| `github-actions/secret-scanning` | `github-actions/secret-scanning-in-ci` | in-repo | advisory, then enforce |
| `github-actions/prod-environment-reviewers` | `github-actions/prod-environment-reviewers`, `github-actions/prod-deploy-uses-environment` | out-of-repo | enforce |

For an in-repo recipe the skill works in this order. Every git and `gh` step runs in its helper script, [`scripts/setup.sh`](scripts/setup.sh), so the safeguards below hold whatever the model does:

1. **Preflight**, before it creates a branch: `gh` is installed and `gh auth status` succeeds (otherwise it asks you to run `gh auth login`), you are at the repository root, the working tree is clean, the default branch is checked out and has nothing unpushed, and neither the recipe branch nor an open pull request for it exists yet. If the recipe's checks already meet the mode's expectation, it says there is nothing to do and stops.
2. **Branch**: it creates the recipe branch from the default branch. A recipe with one mode uses the branch its manifest names, for example `ai-setup/gate-qa-deploy-on-ci`. A recipe with two modes appends the mode, `<branch>-<mode>`: `ai-setup/secret-scanning-advisory` and `ai-setup/secret-scanning-enforce`.
3. **Apply**: it follows the recipe's `RECIPE.md`, copying a template when the target file is missing and editing the existing workflow when it is not.
4. **Check**: it runs `audit --offline --check <id>` for the checks the recipe fixes, at most three times. If they still miss the expectation, it stops with the evidence, leaves the branch local, and opens no pull request.
5. **Review and publish**: it shows you the diff and waits for you to confirm. Only then does it commit, push the recipe branch (never the default branch) and open exactly one pull request with `gh pr create`. It never merges.

**Advisory first, then enforce.** `github-actions/secret-scanning` first opens an advisory pull request: the scan runs on every pull request but cannot fail the build (`continue-on-error: true`), and the check reports warn. Once that pull request is merged, `/ai-setup:setup secret-scanning` (or `--enforce`) opens a separate pull request that makes the scan blocking, and the check passes. Marking the scan as a required status check is left to a repository admin. The recipe's [`RECIPE.md`](packs/github-actions/recipes/secret-scanning/RECIPE.md) explains how to move to a newer gitleaks release.

**Out-of-repo recipes** change settings outside the repository, such as GitHub environments. `github-actions/prod-environment-reviewers` only prints instructions for a human: the settings page to open, and the `gh api` command an admin can run. The skill never runs that command and makes no other write to GitHub. Afterwards, an extended audit shows whether the reviewers are in place.

If the repository has an `.ai-flow.json` and ai-flow is installed, the skill offers to run the recipe as an ai-flow change instead (`/ai-flow:flow-new`). Without ai-flow it works the same.

## How the binary gets there

The checks run in a single Go binary, `ai-setup`. The skills and the GitHub Action never call it directly: they go through the launcher, [`scripts/ai-setup`](scripts/ai-setup), a POSIX `sh` script that ships with the plugin.

On first use the launcher reads the plugin's version from its committed `release/checksums.json` (added for each release), picks the asset for your platform (darwin/amd64, darwin/arm64, linux/amd64, linux/arm64 or windows/amd64 under Git Bash, MSYS2 or Cygwin), and downloads it over HTTPS from the GitHub release `ai-setup--v<version>`. It then compares the file's sha256 with the hash in `release/checksums.json` and runs it only if they match. A mismatch stops with the URL, the expected hash and the one it got, and nothing is run or cached. The hash it trusts is the one committed with the plugin, never one downloaded with the binary, so a replaced release asset cannot run. A download that fails, for example because the release of this version may not be published yet, stops with `cannot download ai-setup <version> from <url>`, and nothing is run or cached.

Verified binaries are cached per version in `AI_SETUP_CACHE_DIR` when set, else in the plugin's data directory (`$CLAUDE_PLUGIN_DATA/bin`), else in `${XDG_CACHE_HOME:-$HOME/.cache}/ai-setup/bin`. Later runs use the cache without the network, and hash the cached file again first; a cached file that no longer matches is downloaded again.

The launcher needs `curl` and either `sha256sum` or `shasum`. Without a sha256 tool, or on another platform, it stops and runs nothing.

Two environment variables change where the binary comes from:

- `AI_SETUP_BIN=<path to an ai-setup binary>` runs that binary directly: no download and no cache. It **skips the checksum verification**, so use it only for development (for example a binary you built with `go build -o <dir>/ai-setup ./cmd/ai-setup`) or on a machine without network access, and only with a binary you trust. Until the first release of a version exists, the launcher stops with `no release yet; set AI_SETUP_BIN`.
- `AI_SETUP_DOWNLOAD_BASE=<https URL>` downloads from a mirror instead of GitHub releases (the URL ends up as `<base>/ai-setup--v<version>/<asset>`). The committed hash still decides whether the file runs.

Maintainers of the repository that publishes the releases should turn on GitHub's immutable releases, so the assets of a published release cannot be replaced or deleted.

## Configuration: `.ai-setup.json`

An optional `.ai-setup.json` at the root of the audited repository tunes the score. Without it every layer and check weighs 1 and there is no threshold. An invalid file stops the audit with exit code 2 and the location of the error. A complete example:

```json title=.ai-setup.json
{
  "schemaVersion": 1,
  "weights": {
    "layers": { "qa-deploy": 2, "escapes": 0 },
    "checks": { "github-actions/codeowners-present": 2 }
  },
  "threshold": 6,
  "disable": [
    {
      "check": "github-actions/secret-scanning-in-ci",
      "justification": "Secrets are scanned by a pre-receive hook on the Git server."
    }
  ],
  "options": {
    "github-actions": {
      "qaDeployWorkflows": [".github/workflows/ship.yml"],
      "prodEnvironments": ["production"],
      "environmentInputs": ["environment", "cluster"]
    },
    "typescript-node/escape-hatch-count": {
      "halfScoreAt": 100,
      "exclude": ["src/generated/*"]
    }
  },
  "baseline": ".ai-setup/baseline.json"
}
```

- `weights.layers` and `weights.checks`: integers from 0 to 100. A layer weighing 0 leaves the total; a check weighing 0 leaves its layer. At least one layer must weigh more than 0.
- `threshold`: a total from 0 to 10. The ratchet fails when the offline total is below it.
- `disable`: each entry needs a non-empty `justification`. A disabled check does not run, does not score, and shows in the report with its justification.
- `options`: keyed by pack (`github-actions`) or by check (`typescript-node/escape-hatch-count`); a check gets both, and its own keys win. The official options are:
  - `github-actions`: `ciWorkflows`, `qaDeployWorkflows` and `prodDeployWorkflows` list workflow files that replace the automatic classification of that kind; `prodEnvironments` names the environments the reviewers check asks GitHub about, and that count as production when a reusable workflow call passes one of them.
  - `github-actions`: `environmentInputs` lists the `with:` inputs of a job-level reusable workflow call (`uses:`) that pick the environment it deploys to, matched in any case (default `["environment", "env", "stage"]`); when a call spells one input in several cases, such as `Environment` and `environment`, the exact spelling wins, then the others in sorted order. On a push to main or master, a call that passes one of them with an expression (`${{ ... }}`) or a production name deploys production, for `prod-deploy-uses-environment`, `prod-environment-reviewers` and `post-deploy-smoke` alike. `prod-environment-reviewers` also asks GitHub about the environment that a call to an external reusable workflow passes by name, such as `environment: production`; an expression names one only at run time, so it is not queried. A workflow whose file name, `name` or a job `environment:` says QA, such as `deploy-staging.yml` or a job with `environment: staging`, stays QA; list it in `prodDeployWorkflows` to make it production. A configured list replaces the default rather than adding to it, so keep `"environment"` in it when you still want that input matched; an empty list turns the rule off. A reusable workflow that takes the target as `cluster`, for example because an `environment` input would change the OIDC subject its cloud role trusts, needs `"environmentInputs": ["environment", "cluster"]`.
  - `typescript-node/coverage-threshold-configured`: `min`, the lowest coverage threshold that counts (default 80).
  - `typescript-node/escape-hatch-count`: `halfScoreAt`, the count at which the score is 0.5 (default 50; the score is `halfScoreAt / (halfScoreAt + count)`), and `exclude`, path globs to leave out.
- `baseline`: where the baseline lives, relative to the repository root (default `.ai-setup/baseline.json`).

An id that matches no check, in `disable`, `weights.checks` or `options`, is reported as a warning rather than an error.

## Command line

The skills cover the everyday use. The same binary also runs on its own, through the launcher (`sh <plugin dir>/scripts/ai-setup <subcommand> ...`) or from a local build:

```text title=commands
ai-setup audit <repo> [--offline] [--json <file|->] [--md <file|->] [--check <id>]... [--packs-dir <dir>]... [--config <file>]
ai-setup report <report.json> [--md <file|->]
ai-setup ratchet <repo> [--report <file>] [--baseline <file>] [--config <file>] [--packs-dir <dir>]...
ai-setup baseline --update <repo> [--report <file>] [--baseline <file>] [--config <file>] [--packs-dir <dir>]...
ai-setup list <repo> [--json] [--packs-dir <dir>]...
ai-setup builtin <check-id>
ai-setup yaml2json <file|->
ai-setup query <expr> <file|->
ai-setup --version
```

- `audit` runs the checks that apply and writes the JSON report (`report.v1`, to stdout unless `--json` or `--md` names a file) and the Markdown report. Findings never change its exit code. Two offline runs on the same commit give the same JSON apart from `generatedAt`, which follows `SOURCE_DATE_EPOCH` when it is set.
- `report` renders the Markdown of a saved JSON report without running anything.
- `list` shows the packs the repository triggers and their checks: layer, requirements, offline or extended, enabled or disabled with its justification.
- `builtin` runs one official check in the current directory and prints its result; the official manifests use it as their command.
- `yaml2json` prints a YAML file as JSON with sorted keys; `query` prints one value of a JSON or YAML file, selected with a path such as `.on.push.branches[0]`.

Exit codes: 0 success; 1 the ratchet found a regression or a threshold miss; 2 a usage, configuration, contract or I/O error; 3 only from `query`, when the path selects nothing (it prints `null`).

## Baseline and ratchet

The ratchet keeps the score from going down. Record the current offline score once and commit it:

```text
ai-setup baseline --update <repo>
git add .ai-setup/baseline.json
```

The baseline holds the offline status, exact score and metrics of every check, each layer and the total, and no timestamp: running `baseline --update` twice on the same commit writes the same bytes. `ratchet <repo>` audits again (or reads `--report`) and compares. It exits 1 when any check scores lower, a metric gets worse (one more escape hatch, one more untagged project), a check that used to score stops scoring, the offline total drops by at least 0.01, or the total is below the configured threshold. Disabling a check with a justification is noted, not counted as a regression; new checks are noted too. When something improved and nothing regressed, it suggests running `baseline --update` so the ratchet holds the new score. It never writes the baseline itself, and checks that need the network never take part.

## GitHub Action

The plugin directory is also a composite action that runs the offline audit, appends the Markdown report to the job summary and runs the ratchet. Pin it to the full commit SHA of an `ai-setup--v<version>` tag, as for any third-party action:

```yaml
- uses: actions/checkout@<commit sha of the checkout release>
- uses: lileiva/ai-flow/plugins/ai-setup@<commit sha of the ai-setup--v<version> tag>  # ai-setup--v<version>
  with:
    working-directory: .
    ratchet: 'true'
```

The action gets its binary through the same launcher, verified against the `release/checksums.json` of the pinned commit, and caches it per version, OS and architecture with `actions/cache` (also pinned by SHA).

| Input | Default | Meaning |
| --- | --- | --- |
| `working-directory` | `.` | Repository to audit, relative to the workspace. |
| `baseline` | empty | Baseline file, relative to the workspace. Empty uses `baseline` from `.ai-setup.json`, else `<working-directory>/.ai-setup/baseline.json`. |
| `ratchet` | `'true'` | `'false'` runs the audit and the summary only. |

| Output | Meaning |
| --- | --- |
| `total` | Offline total from 0 to 10 with two decimals, or `null` when no layer is covered. |
| `coverage` | Covered layers as `covered/of`, for example `8/8`. |
| `regression` | `true` when the ratchet failed on a regression or a threshold miss, `false` when it passed, empty when it did not run or could not compare. |

The job fails when the binary does not match its checksum, when the ratchet finds a regression or a threshold miss (exit 1), and when it cannot compare (exit 2, for example with no baseline committed yet).

## Writing a pack

Any program can be a check. The runner starts it with the audited repository as its working directory and reads one JSON document, `check-result.v1`, from its stdout. Official and third-party checks go through the same contract, and the schemas live in [`contracts/`](contracts). Load your packs with `--packs-dir <dir>` (repeatable) on `audit`, `list`, `baseline` and `ratchet`; a pack named like an official one is rejected.

A pack is a directory with a `pack.json` and one directory per check. This one checks that `package.json` pins a Node.js version:

```json title=my-packs/node-engine/pack.json
{
  "schemaVersion": 1,
  "name": "node-engine",
  "version": "0.1.0",
  "description": "Checks that package.json pins the Node.js version.",
  "detect": { "all": [{ "exists": "package.json" }] },
  "checks": ["engine-pinned"],
  "recipes": []
}
```

```json title=my-packs/node-engine/checks/engine-pinned/check.json
{
  "schemaVersion": 1,
  "id": "node-engine/engine-pinned",
  "title": "Node.js engine is pinned",
  "description": "Passes when package.json sets engines.node.",
  "layer": "ci",
  "run": ["sh", "check.sh"]
}
```

```sh title=my-packs/node-engine/checks/engine-pinned/check.sh
#!/bin/sh
set -eu

pass='{"schemaVersion":1,"status":"pass","score":1,"summary":"package.json pins engines.node","evidence":[]}'
fail='{"schemaVersion":1,"status":"fail","score":0,"summary":"package.json does not pin engines.node","evidence":[{"path":"package.json","message":"set engines.node"}]}'

status=0
"$AI_SETUP_BIN" query .engines.node package.json > /dev/null || status=$?
case $status in
	0) printf '%s\n' "$pass" ;;
	3) printf '%s\n' "$fail" ;;
	*) exit "$status" ;;
esac
```

`ai-setup list <repo> --packs-dir my-packs` shows the new check, and `ai-setup audit <repo> --packs-dir my-packs` scores it.

- `run` is the command line. A relative path in it, such as `check.sh`, is relative to the check's directory, and `["ai-setup", ...]` runs the ai-setup binary itself.
- `layer` is one of the 8 layers; packs cannot add layers. `weight` (default 1), `requires` (for example `["node"]`, `["gh", "network"]`) and `timeoutSeconds` (default 60) are optional. A check whose requirement is missing is reported as unavailable and not run; one that needs `gh` or `network` counts only in the extended score.
- `detect` is `{"always": true}` or a list of rules under `all` and `any`: `{"exists": "<glob>"}` or `{"jsonHas": {"file": "package.json", "anyOf": ["devDependencies.typescript"]}}`.
- The result's `score` must agree with its `status`: 1 for pass, 0 for fail, strictly between 0 and 1 for warn, and `null` for skip, unavailable and error. Evidence paths are relative to the repository root. Optional `metrics` (`{"name": {"value": 3, "better": "lower"}}`) let the ratchet catch a count that gets worse.
- A check that prints anything else, more than one document, or exits non-zero is recorded as `error` (which scores 0), and the audit goes on with the other checks.

The environment of a check holds only `PATH`, `HOME` and the contract variables: `AI_SETUP_REPO` (the repository), `AI_SETUP_CHECK_ID`, `AI_SETUP_OFFLINE` (`1` under `--offline`), `AI_SETUP_OPTIONS` (the check's `options` from `.ai-setup.json`, as JSON) and `AI_SETUP_BIN` (the ai-setup binary). A shell check needs no YAML or JSON tooling of its own: `"$AI_SETUP_BIN" yaml2json <file>` turns a workflow into JSON, and `"$AI_SETUP_BIN" query <expr> <file>` reads one value from JSON or YAML, exiting 3 when it is not there.

## What checks can read

The official checks read the repository through a file system that refuses files that usually hold credentials: `.env` and `.env.*` (except `.env.example` and `.env.sample`), `*.pem`, `*.key`, `id_rsa*`, `id_ed25519*`, `.npmrc`, `.netrc` and anything under `.git/`. It also refuses symbolic links that lead outside the repository, and evidence paths are always relative to the repository root, so reports never reveal where it lives on disk.

That protection covers the official checks only. It is not a sandbox: a third-party check is an ordinary process, run with your user's permissions, that can read whatever you can. Its environment is limited to `PATH`, `HOME` and the `AI_SETUP_*` variables, so tokens in your shell do not reach it, but load packs only from sources you trust. The extended check calls `gh` with your credentials and only reads (GET requests).

## Development and releases

The Go module lives in this directory; `go.mod` pins the toolchain. One command runs every gate:

```text
sh tests/run.sh
```

It runs `go vet`, the tests with the 100% coverage gate (`tests/coverage.sh`, which also measures the binary in subprocesses), `shellcheck` on the scripts and on the shell embedded in the workflows and templates (skipped with a warning when shellcheck is missing), the release build of the 5 targets, `govulncheck` when installed, and `claude plugin validate` on the plugin and on the marketplace. It stops at the first failing step and names it. `sh tests/run.sh --with-ai-flow` also runs ai-flow's own suite.

A release goes in two steps:

1. A pull request sets the version in `.claude-plugin/plugin.json`, `internal/version/version.go` and a new `## [<version>]` section of `CHANGELOG.md` (a test keeps them equal), then commits the checksums of the reproducible build: `sh scripts/release-build.sh build`, copy `dist/checksums.json` to `release/checksums.json`, and `sh scripts/release-build.sh verify`. CI rebuilds on Linux and verifies the hashes whenever that file changes.
2. After the merge, a maintainer pushes the tag `ai-setup--v<version>` (never a `v*` tag, which belongs to ai-flow). The release workflow checks that the tag, `plugin.json`, the code and `release/checksums.json` agree, rebuilds, stops before publishing if any hash differs, runs each target's binary on its own runner, attests the build provenance, and publishes the 5 binaries and `SHA256SUMS` with `--latest=false`, using the version's `CHANGELOG.md` section as the notes. It never replaces the assets of an existing release.
