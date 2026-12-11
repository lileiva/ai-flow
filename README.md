# AI-Flow

A unified AI-assisted development workflow plugin for [Claude Code](https://claude.ai/claude-code).

AI-Flow orchestrates structured development through DAG-based phases: exploration, proposal, specification, design, planning, implementation (with TDD), verification, and archival — with human review gates at critical points.

How 4.0 works:

- **Your main conversation is the coordinator.** It loads the `ai-flow:using-ai-flow` skill, launches one phase agent at a time, and asks you at each approval gate. Only the main thread asks you questions; agents return open questions to it.
- **No pinned models.** The coordinator picks the model and effort that fit each task. Leaving the model out inherits your session model, and effort goes up after a blocked return or a missed TDD evidence check.
- **Scoped agents.** Each agent declares a `tools` allowlist, so read-only agents cannot write or edit files.
- **A slim SessionStart hook** injects a short pointer (about 134 tokens); the coordinator protocol loads only when you use AI-Flow.

For the historical v3 design document (archived, not maintained), see [docs/archive/unified-ai-dev-flow.md](docs/archive/unified-ai-dev-flow.md). For version history, see [CHANGELOG.md](CHANGELOG.md).

## Installation

### Prerequisites

- [Claude Code](https://claude.ai/claude-code) (tested on 2.1.304)
- Optional: [engram](https://github.com/gentleman-programming/engram) for artifact persistence across sessions. It is a separate plugin (`engram@engram`), not part of AI-Flow. Without it, AI-Flow passes artifacts inline within one session (see `plugins/ai-flow/skills/_shared/engram-fallback.md`).
- Optional: superpowers for systematic-debugging and other discipline skills. Install: `claude plugin add superpowers`

### Step 1: Add the marketplace

Open Claude Code and run:

```
/plugin marketplace add lileiva/ai-flow
```

### Step 2: Install the plugin

```
/plugin install ai-flow@ai-flow
```

### Step 3: Initialize your project

```
/ai-flow:flow-init
```

This detects your tech stack, bootstraps persistence, and creates `.ai-flow.json` with your preferences.

### Step 4: Verify

Run `/help` and confirm the `/ai-flow:flow-*` commands and skills appear.

### Updating

```
/plugin update ai-flow@ai-flow
```

Upgrading from 3.x: the `ai-flow:orchestrator` agent is now a deprecated stub, and the main thread coordinates through `ai-flow:using-ai-flow`. If your personal `~/.claude/CLAUDE.md` holds a copy of the old orchestrator instructions, remove it or slim it to a one-line pointer to AI-Flow.

## Quick Start

A typical workflow looks like this:

```
/ai-flow:flow-new add-user-auth        # Explore the problem space, then create a proposal
                                       # → You approve or revise the proposal

/ai-flow:flow-spec                     # Write Given/When/Then scenarios
/ai-flow:flow-design                   # Create technical design (can run in parallel with spec)

/ai-flow:flow-plan                     # Break work into batched tasks with TDD steps
                                       # → You approve or revise the plan

/ai-flow:flow-apply                    # Execute tasks: tracer bullet first, then batches
                                       # → You review after tracer bullet

/ai-flow:flow-verify                   # Run compliance checks and test suite
                                       # → You approve or send back for rework

/ai-flow:flow-qa-verify                # After merge and QA deploy (only with qaVerify)
                                       # → You approve or send back for rework

/ai-flow:flow-archive                  # Archive artifacts and close the change
```

Or use the shortcuts:

```
/ai-flow:flow-ff add-user-auth         # Fast-forward: propose → spec + design → plan
/ai-flow:flow-continue add-user-auth   # Resume from the last completed phase
```

## Configuration

AI-Flow uses `.ai-flow.json` at the project root for per-project settings. Created automatically by `/ai-flow:flow-init`.

```json
{
  "testRunner": "npm test",
  "relatedTestsCommand": "npx vitest related --run {files}",
  "qaVerify": {"map": "qa/verification-map.yaml", "maxRounds": 2}
}
```

| Key | Type | Meaning |
|-----|------|---------|
| `testRunner` | string, optional | The command that runs the full test suite. The initializer writes the detected command and omits the key when it detects none. The TDD guide uses it when the plan names no test command. |
| `relatedTestsCommand` | string, optional | Runs the tests related to the changed files, with `{files}` replaced by the space-separated changed paths. The planner uses it for tier 1 of the regression watch. The initializer writes it only for runners with a related-tests mode that takes a file list (vitest, jest) and omits it otherwise. |
| `qaVerify` | object, optional | Turns on the qa-verify phase. `qaVerify.map` is the repo path of the verification map (read at the deployed commit), `qaVerify.maxRounds` the QA rework rounds allowed (default 2). The initializer writes it only when a verification map file exists. Without it the flow is verify -> archive. |

### QA verification

With `qaVerify` set, a change that passes the verification gate waits in `awaiting-qa-deploy`. You merge it to the deploy branch and let your pipeline deploy it to QA; no AI-Flow agent merges, pushes or triggers a deploy. Then run `/ai-flow:flow-qa-verify` (or `/ai-flow:flow-continue`). The `qa-verifier` agent confirms that the deploy contains the change, runs only the checks the verification map defines against the QA hosts it allows, and saves a report with a criterion -> evidence matrix and a PASS, FAIL or INCONCLUSIVE verdict. At the QA verification gate a FAIL can go back to apply as a QA rework, at most `qaVerify.maxRounds` rounds; a failed deploy or an unreachable environment is INCONCLUSIVE and never starts a rework. The map schema, the deploy contract and the verdict rules are in [qa-verification.md](plugins/ai-flow/skills/_shared/qa-verification.md).

The plugin does not guarantee that prod is never reached. It checks the map before each request and fails closed, but a command check runs project code that can call any host it names. The environment provides the isolation, and unattended runs require:

- QA-only credentials, so a stray prod request fails to authenticate.
- An egress allowlist on the runner (or the sandbox's allowed domains), so prod hosts are unreachable.
- QA identities that prod rejects.

## Commands

User-invokable commands (type directly):

| Command | Description |
|---------|-------------|
| `/ai-flow:flow-new <name>` | Start a new change — explore → propose → human gate |
| `/ai-flow:flow-ff <name>` | Fast-forward — propose → spec + design (parallel) → plan |
| `/ai-flow:flow-continue <name>` | Resume from last completed phase |

## Skills

Phase skills are user-invoked (`/ai-flow:flow-<phase>`); each one launches its phase agent. The coordinator skills `using-ai-flow`, `coordinating-apply`, `coordinating-commands` and `coordinating-qa` load on demand in the main thread.

| Skill | Phase | Description |
|-------|-------|-------------|
| `flow-init` | 0 | Bootstrap AI-Flow in your project |
| `flow-explore` | 1 | Brainstorm and explore a problem space |
| `flow-propose` | 2 | Create a formal change proposal |
| `flow-spec` | 3 | Write delta specifications with scenarios |
| `flow-design` | 4 | Create technical design |
| `flow-plan` | 5 | Break down into implementation tasks |
| `flow-apply` | 6 | Execute tasks with TDD and reviews |
| `flow-verify` | 7 | Verify implementation against specs |
| `flow-qa-verify` | 7b | Check the deployed change in QA (only with `qaVerify`) |
| `flow-archive` | 8 | Archive completed change |
| `flow-debug` | Any | Systematic debugging loop |

## Agents

Each phase is executed by a specialized agent. Every agent declares a `tools` allowlist in its frontmatter, so read-only agents have no Write or Edit tool. No agent pins a model: the coordinator chooses model and effort per launch.

| Agent | Phase | Tool Access | Role |
|-------|-------|-------------|------|
| `initializer` | 0 | Writes `.ai-flow.json` only | Detects stack, conventions, test runner |
| `explorer` | 1 | Read-only | Brainstorms approaches, investigates codebase |
| `proposer` | 2 | Read-only | Writes formal proposals with risks and rollback |
| `specifier` | 3 | Read-only | Writes Given/When/Then scenarios from requirements |
| `designer` | 4 | Read-only | Architecture decisions, interfaces, testing strategy |
| `planner` | 5 | Read-only | Task breakdown with TDD steps in batches |
| `implementer` | 6 | Full | Writes tests first, then code (RED-GREEN-REFACTOR) |
| `verifier` | 7 | Read + tests | Spec compliance matrix, quality gate; checks the test diff for silenced tests, count drops and judge-file changes |
| `qa-verifier` | 7b | Read + commands | Runs the verification map checks against QA after deploy |
| `archivist` | 8 | Read + engram | Consolidates artifacts, closes change |
| `debugger` | Any | Full | Root-cause-first investigation with TDD fix |
| `orchestrator` | — | Read | Deprecated stub; coordination runs on the main thread |

## DAG

```
            proposal
               |
       +-------+-------+
       |               |
     spec           design    <- run in parallel
       |               |
       +-------+-------+
               |
             plan
               |
             apply
               |
            verify
               |
          [qa-verify]   <- only with qaVerify
               |
           archive
```

The qa-verify phase runs only when `.ai-flow.json` has `qaVerify`; without it the flow goes from verify straight to archive.

## Hooks

Defined in `plugins/ai-flow/hooks/hooks.json`. One hook runs on `SessionStart`: `hooks/run-hook.cmd session-start` injects a short pointer (about 134 tokens) telling the main thread to load the `using-ai-flow` skill for AI-Flow requests, and warns when engram or superpowers is not installed. The full coordinator protocol loads on demand. In 3.x the hook never ran on Unix (`run-hook.cmd` was not executable); 4.0.0-alpha.2 injected the whole skill (about 2.9k tokens) before 4.0.0 slimmed it.

## MCP Servers

`plugins/ai-flow/.mcp.json` is intentionally empty: AI-Flow ships no MCP server. Persistence comes from the separate engram plugin (`engram@engram`, https://github.com/gentleman-programming/engram). The SessionStart hook warns when engram is not installed, and AI-Flow then runs in inline-only mode.

## Human Review Gates

| Gate | After | Options |
|------|-------|---------|
| Proposal approval | Phase 2 | Approve / Revise / Reject |
| Plan approval | Phase 5 | Approve / Revise / Reject |
| Tracer bullet feedback | Phase 6 (batch 0) | Continue / Adjust |
| Verification approval | Phase 7 | Archive / Rework |
| QA verification approval | After qa-verify | Archive / Rework |

Retries are bounded: the coordinator counts implementer blocked returns, debugger rounds and verify rework rounds, and at the attempt cap it stops that loop and reports what each attempt tried, also in unattended runs. After archive it asks you the archivist's rule proposals, lessons seen in two or more changes; unattended runs approve none, so they stay proposed.

## Project Structure

```
plugins/ai-flow/
  .claude-plugin/
    plugin.json              # Plugin metadata (name, version, author)
  .mcp.json                  # Intentionally empty (no MCP servers)
  hooks/
    hooks.json               # SessionStart hook registration
    run-hook.cmd             # Cross-platform hook launcher
    session-start            # Injects using-ai-flow, warns about missing plugins
  commands/
    flow-new.md              # /ai-flow:flow-new command
    flow-ff.md               # /ai-flow:flow-ff command
    flow-continue.md         # /ai-flow:flow-continue command
  skills/
    using-ai-flow/SKILL.md   # Session entry point (injected by the hook)
    coordinating-apply/SKILL.md   # Coordinator detail for apply, loaded on demand
    coordinating-commands/SKILL.md   # Coordinator detail for flow-new/ff/continue, loaded on demand
    coordinating-qa/SKILL.md   # Coordinator detail for qa-verify, loaded on demand
    flow-init/SKILL.md       # Phase 0: Project bootstrap
    flow-explore/SKILL.md    # Phase 1: Problem exploration
    flow-propose/SKILL.md    # Phase 2: Change proposal
    flow-spec/SKILL.md       # Phase 3: Delta specification
    flow-design/SKILL.md     # Phase 4: Technical design
    flow-plan/SKILL.md       # Phase 5: Task planning
    flow-apply/SKILL.md      # Phase 6: TDD implementation
    flow-verify/SKILL.md     # Phase 7: Verification
    flow-qa-verify/SKILL.md  # Phase 7b: QA verification (only with qaVerify)
    flow-archive/SKILL.md    # Phase 8: Archival
    flow-debug/SKILL.md      # Ad-hoc debugging
    _shared/
      engram-convention.md   # Engram topic key naming convention
      engram-fallback.md     # What to do when engram is unavailable
      persistence-contract.md # Sub-agent context protocol
      qa-verification.md     # QA verify: map schema, deploy contract, preflight, redaction, verdicts
      regression-watch.md    # Regression watch: dispositions, tiered selection, escalation
      tdd-protocol.md        # TDD guide (single TDD source)
  agents/
    orchestrator.md          # Deprecated stub (coordination runs on the main thread)
    initializer.md           # Phase 0 agent
    explorer.md              # Phase 1 agent
    proposer.md              # Phase 2 agent
    specifier.md             # Phase 3 agent
    designer.md              # Phase 4 agent
    planner.md               # Phase 5 agent
    implementer.md           # Phase 6 agent
    verifier.md              # Phase 7 agent
    qa-verifier.md           # Phase 7b agent (QA verification, only with qaVerify)
    archivist.md             # Phase 8 agent
    debugger.md              # Debug agent
  tests/
    run.sh                   # Single test entrypoint (validate + structure + evals tooling)
    structure/               # node:test structural and behavioural checks
  evals/                     # Offline-graded eval suite (see Evals)
    cases/
      a-e2e-bugfix-slugify/            # Bug fix, full flow
      b-e2e-feature-truncate-words/    # Small feature, full flow
      c-e2e-feature-csv/               # Larger feature, full flow
      d-phase-apply-seeded/            # Apply phase from a seeded plan
      e-phase-propose-plan-seeded/     # Propose to plan from a seeded exploration
      f-e2e-regression-trap-wordcount/ # Regression trap: a shared helper's keep test
      g-e2e-change-truncate-ellipsis/  # Behaviour change: update the old test in place
      h-phase-qa-verify-seeded/        # QA verify from seeded state
```

### Tests

```bash
node plugins/ai-flow/evals/tooling/prepare.mjs   # once (network): builds .eval-cache/ at the repo root
bash plugins/ai-flow/tests/run.sh                # validate + structure + evals tooling, offline
```

Run `prepare.mjs` first. Without `.eval-cache/`, about 47 evals tooling tests skip and a few fail. `run.sh` then prints a note naming `prepare.mjs`, and the run can miss its executed-test floors. Each suite has its own floor (`AIFLOW_TESTS_MIN_STRUCTURE`, `AIFLOW_TESTS_MIN_EVALS`), and the total floor (`AIFLOW_TESTS_MIN_EXECUTED`) defaults to their sum, so a structure suite that runs no tests fails the run. A suite that ends without a summary is reported as CRASHED with its exit code or signal and the last lines of its output. The last line is always `executed: N passed: P failed: F`.

Before publishing, run the public hygiene check from the repo root with `node scripts/public-hygiene.mjs`. It scans every tracked file and the commit messages of the branch since `origin/main` for home paths, personal emails, time zones from CLI limit lines, credentials, your own user name and home directory, and private patterns you keep outside the repo: one pattern per line in `~/.config/ai-flow/public-hygiene-denylist` (or the file named by `AIFLOW_HYGIENE_DENYLIST_FILE`), plus comma-separated patterns in `AIFLOW_HYGIENE_PATTERNS`. It prints only the file, line and rule id of a finding, never the matched text, and exits 0 when clean, 1 with findings and 2 on a usage or configuration error. The structure suite runs the same check on the repo.

## Evals

AI-Flow ships an offline-graded eval suite under `plugins/ai-flow/evals/` (since 4.0.0-alpha.1). It runs 8 cases through `claude plugin eval`, grades every run from its trace and workspace, and compares the result with a recorded baseline. The suite measures outcomes (hidden acceptance tests), TDD adherence, phase order, artifact completeness, tokens per phase, cost and wall time. Full details are in [`plugins/ai-flow/evals/README.md`](plugins/ai-flow/evals/README.md).

### Prerequisites

- Claude Code >= 2.1.301 and git >= 2.31.
- Node 26 from nvm: `nvm install 26 && nvm use 26`. The runner puts the nvm Node 26 `bin/` dir and its npm package dir on the eval child's `PATH` (strategy R1), so agents can run `npm test` inside the eval sandbox. No other Node install is used.
- A one-time cache build (needs network): `node plugins/ai-flow/evals/tooling/prepare.mjs`.
- Check everything with `node plugins/ai-flow/evals/tooling/preflight.mjs` (exit 3 with guidance when something is missing).

### Running

```bash
# Full suite: 8 cases x 3 runs on sonnet
bash plugins/ai-flow/evals/run.sh

# Subsets while iterating (1 run each by default)
bash plugins/ai-flow/evals/run.sh --case a --case d
bash plugins/ai-flow/evals/run.sh --tag smoke

# Alpha gate: full suite, 3 runs, compared with baselines/v3.4.0-<model>.json
bash plugins/ai-flow/evals/run.sh --gate

# Record a baseline at the v3.4.0 tag (also measures the SessionStart cost)
bash plugins/ai-flow/evals/run.sh --plugin-ref v3.4.0 --promote v3.4.0
```

There is no cost cap by default: evals run on a Claude Code subscription, so cost, tokens and duration are recorded as metrics, never used as gates. (For maintainers, the runner still accepts an opt-in `--max-cost-usd X` that forwards the native CLI ceiling; nothing sets it by default.) The real constraint is the subscription rate limit: a rate-limited run is a harness error that stops the runner (exit 5, not retried); after the window resets, `--resume <results-dir>` re-runs only the missing slots. Preflight warns when recent utilization is high. Use `--model opus` (or `AIFLOW_EVAL_MODEL`) to switch models and `--dry-run` to print the plan without spawning anything.

### Comparing with a baseline

```bash
node plugins/ai-flow/evals/tooling/compare.mjs --baseline plugins/ai-flow/evals/baselines/v3.4.0-sonnet.json --candidate plugins/ai-flow/evals/baselines/v3.4.0-sonnet.json
```

Replace `--candidate` with a run's `summary.json`. A metric regresses when it is worse than the baseline mean by more than 1 baseline stdev; for rate metrics (pass rates, TDD score, phase order, artifact completeness) the threshold is at least 0.34, so a single flipped run out of 3 is not flagged. Any regression exits 1. Baselines are per model: `baselines/v3.4.0-sonnet.json` is the reference for iteration and alpha gates, and `baselines/v3.4.0-opus.json` is the reference for the final 4.0.0 gate. Comparing across models or Claude Code major versions is refused (exit 6) unless `--allow-env-mismatch` is passed.

### Known gaps

- Human gates are auto-approved by an unattended policy appended to the system prompt, which is not how gates behave in real use.
- Engram is mocked (`plugin_engram_engram`), so artifacts are graded from `mem_save` payloads, not from a real store.
- Subagents launched by another subagent (for example when the flow is delegated to the `ai-flow:orchestrator` agent) are not in the trace, so their TDD, artifact and tool-use grades are recorded as n/a.
- As shipped, v3.4.0's SessionStart hook never runs on Unix (`run-hook.cmd` is not executable, exit 126), so its injection is 0 tokens. The baseline records both this as-shipped value and the intended cost measured on temp plugin copies (about 2.8k hook tokens on sonnet). This is fixed in 4.0.0-alpha.2 (the hook now runs), so candidate runs carry the injection and the baseline does not.

## ai-setup

The marketplace also ships ai-setup, a separate plugin that audits how ready a repository is for AI-assisted delivery, scores it per layer out of 10, and keeps the score from going down with a ratchet. It works with or without AI-Flow. Install it with `/plugin install ai-setup --marketplace lileiva/ai-flow` (Claude Code 2.1.275 or later), or with `/plugin install ai-setup@ai-flow` after Step 1 above. See [plugins/ai-setup/README.md](plugins/ai-setup/README.md).

## License

MIT
