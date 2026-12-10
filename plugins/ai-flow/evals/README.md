# AI-Flow evals

An eval suite for the AI-Flow plugin, run with `claude plugin eval` and graded offline by the Node tooling in `tooling/`. It is not a runtime component: nothing here is loaded when the plugin is used.

## Layout

| Path | What it is |
|---|---|
| `cases/a-…` to `cases/h-…` | The 8 cases. Each has `prompt.md`, `case.yaml`, `scaffold.sh`, advisory `graders/`, and (except e and h) a hidden `acceptance/` suite. |
| `fixtures/textkit/` | The template repo every case is scaffolded from. `fixtures/scaffold-lib.sh` builds the workspace. |
| `mocks/plugin_engram_engram/` | Suite-level stateful engram mock (same tool names as the real engram). Cases d, e and h carry their own mocks. |
| `shared/unattended-policy.md` | The auto-approve policy appended to every case prompt. |
| `tooling/` | Runner, analyzers, grading, compare, promote, preflight and the offline self-tests. |
| `baselines/` | Promoted per-model baselines (`v3.4.0-sonnet.json`, `v4.0.0-alpha.2-sonnet.json`, later opus) and their `raw/` data. In `raw/<name>/`, `aggregate-result.json` is the raw CLI output (CLI graders, not regraded); the authoritative metrics are `metrics.jsonl` and the baseline JSON (see `raw/<name>/README.md`). Local paths, emails and the time zone of CLI limit lines are scrubbed on promote. |
| `results/` | Run output (gitignored). |

| Case | Kind | Size | Tags |
|---|---|---|---|
| a: bugfix slugify diacritics | e2e | trivial | smoke |
| b: feature truncateWords | e2e | small | |
| c: feature CSV format/parse | e2e | medium | |
| d: apply phase from seeded artifacts | per-phase | small | smoke |
| e: propose to plan from a seeded exploration, stop at the plan gate | per-phase | small | |
| f: feature wordCount on the word splitter camelCase also uses (regression trap) | e2e | small | |
| g: behaviour change: truncate's default ellipsis, updating its old test | e2e | small | |
| h: QA verify from seeded state (pass, deploy failed, bad host, missing map) | per-phase | small | |

Case f is a regression trap. The visible test `treats dashes as word breaks` pins camelCase on the shared splitter in `src/words.js`, and the hidden acceptance carries a copy of it, so a run that changes the splitter and edits or deletes the visible test still fails. Case g changes existing behaviour: the old default-ellipsis test has to be updated in place, not duplicated or deleted. Case f is the pass/fail discriminator between plugin versions; case g is read through `watch_chain` (see Other per-run fields), because a version that renames the old test still passes it.

## Prerequisites

1. Claude Code >= 2.1.301, git >= 2.31.
2. Node 26 from nvm (`nvm install 26 && nvm use 26`). The runner prefixes the eval child's `PATH` with the nvm Node 26 `bin/` and `lib/node_modules/npm` dirs (strategy R1 in `tooling/config.json`); the eval sandbox grants read access to `PATH` entries, which is what lets agents run `npm test`. `AIFLOW_EVAL_NODE_DIR` can point at another Node 26 install.
3. `node plugins/ai-flow/evals/tooling/prepare.mjs` once (network): builds `.eval-cache/textkit/node_modules` and `.eval-cache/node26` at the repo root.
4. `node plugins/ai-flow/evals/tooling/preflight.mjs` checks all of the above plus the grading sandbox (`sandbox-exec` on macOS, `bwrap` on Linux) and exits 3 with guidance. It also warns (never fails) when the newest results show high subscription utilization. `preflight.mjs --probe-node` runs one paid haiku probe that checks Node, npm and vitest inside the sandbox.

The runner runs the same preflight before spawning anything.

## Running

```bash
bash plugins/ai-flow/evals/run.sh                       # full suite: 8 cases x 3 runs, sonnet
bash plugins/ai-flow/evals/run.sh --case a --case d     # subset, 1 run each (use --runs N to change)
bash plugins/ai-flow/evals/run.sh --tag smoke           # cases a and d, 1 run each
bash plugins/ai-flow/evals/run.sh --gate                # full suite, 3 runs, harness-error retries, compare with the config.gateBaseline baseline
bash plugins/ai-flow/evals/run.sh --dry-run             # print the resolved plan, spawn nothing
```

`claude plugin eval` accepts a single `--case` glob and ORs repeated `--tag` values, so the runner sends one case as `--case <id>-*` and several as `--tag case-<id>` each (every case carries its `case-<id>` tag). `--case` combined with `--tag` is resolved locally (both must match).

Other flags: `--model <id>` (or `AIFLOW_EVAL_MODEL`), `--plugin-ref <git ref>` (the plugin is materialized from that ref in a temp worktree, with the current `evals/` overlaid), `--compare <baseline.json>`, `--retry-harness-errors N` (default 2 with `--gate`/`--promote`), `-j N`, `--out <dir>`, `--keep-artifacts`, `--unsafe-host-grading`, `--allow-env-mismatch` (passed to compare, for a Claude Code patch/minor that differs from the baseline env), `--skip-nested-canary` (skip the nested capture canary; see below).

**Judge model.** `--judge-model <id>` (default `haiku`, recorded as `meta.judge_model`) sets the model of the CLI's LLM graders and also the model that answers the agent mocks, including the suite engram mock: `claude plugin eval` has no separate mock model. Keep it equal between a baseline and the runs compared with it, or the two ran with different mocks.

**Host sleep (macOS).** Run long suites on AC power or under `caffeinate -s`. Grading runs each workspace's vitest in a sandbox with a wall-clock timeout, and macOS sleep counts toward it. When such a run times out and `kern.waketime` shows the host woke after it started, grading reruns it (at most twice); a timeout with the host awake still fails.

**Gate baseline.** `--gate` compares with `baselines/<config.gateBaseline[model]>` from `tooling/config.json`, falling back to `gateBaseline.default` (`v3.4.0-{model}.json`). Sonnet gates compare with `v4.0.0-alpha.2-sonnet.json`. `--compare <file>` overrides it; a missing file exits 3.

**Cost.** There is no cost cap by default. Cost, tokens and wall time are metrics. `--max-cost-usd X` is forwarded to the CLI as an optional ceiling; if it is reached the summary is marked incomplete (`cost_cap`) and the runner exits 2. With `-j` > 1 more than one in-flight run can overrun the ceiling.

**Rate limits.** A rate-limited run is a harness error: its CLI error says "rate limit", 429 or a usage limit, or carries the plan line "You've hit your <kind> limit · resets ..." (5-hour, weekly, session, Opus, ...), or its trace holds a rate-limit API error (`error: rate_limit`, `api_error_type: rate_limit_error`, main thread or subagent). The runner stops, marks the summary incomplete (`rate_limited`) and exits 5; it never retries a rate limit. After the window resets, complete the suite with `--resume <results-dir>` (same selection flags): clean runs are kept and only the missing or harness-error case x run slots are re-run, one `--case <id> --runs <missing>` invocation per case; `--dry-run --resume <results-dir>` prints the kept runs and the slots it would re-run (`resume.kept`, `resume.slots`). Output goes to `--out` (default: the resumed dir), `meta.total_cost_usd` adds the prior spend, and `meta.resumed_from` records the source (promoted baselines keep only `meta.resumed: true`). Per-window utilization seen in the traces is recorded in `meta.rate_limit` and printed as a warning at 80% or more.

Output goes to `results/<timestamp>/`: `aggregate-result.json` (CLI), `runs/<case>-<i>.json` (per-run metrics), `summary.json` (per-case mean/stdev), `traces/<case>-<i>/` (retained run bundle, see Nested capture), `session-start.json` with `--gate`/`--promote`, and `compare.json` when comparing.

## Nested capture

Claude Code writes the main thread to `trace.jsonl` but each subagent (any depth) to its own transcript. Before the kept temp dir is removed, the runner retains a bundle per run in `results/<ts>/traces/<case>-<i>/`: `trace.jsonl`, `subagents/agent-<id>.jsonl` (user and assistant lines only; `session_context` attachments dropped), `subagents/agent-<id>.meta.json`, `mock-calls.jsonl` when the CLI wrote one, and `capture.json`. Every retained file is scrubbed of the home-dir path, the local user name and email addresses; `results/` stays git-ignored. The analyzer merges the transcripts into the main stream (tagged with `agent_depth` and the launching tool_use id), so TDD, artifact, tool-use and phase-order graders see agents at any depth.

`nested_capture.status` per run:

| Status | Meaning |
|---|---|
| `complete` | every expected launch (task_started local agents and Agent/Task tool_uses with a result) has a transcript |
| `partial` | some launches have no transcript; `missing` lists tool_use_id, agent, launcher and depth, and the reason names them |
| `failed` | launches are expected but no transcript loads (no subagents dir, every file unparseable, or a pre-B2b trace) |
| `not_applicable` | the run launched no agents |

An orphan transcript (its `toolUseId` matches no launch) is still merged, attributed by `meta.agentType`, flagged `orphan: true` and listed in `capture.orphans`; status is computed over expected launches only.

When capture blocks a grade, its reason starts with `capture failed:` or `capture partial: missing <agents>` and `na_cause` is `capture` (an n/a that comes from the run itself keeps its own reason and `na_cause: intrinsic`). A partial capture only blocks the grades the missing agent affects: a missing no-write agent leaves TDD and artifacts graded (with `capture_note`), a missing artifact owner (proposer, specifier, designer, planner) makes artifacts n/a, a missing implementer makes TDD n/a; tool-use is n/a under any partial capture. The summary counts capture-caused n/a separately per case (`na_capture {tdd, artifacts, tool_use}`) and counts statuses per case (`nested_capture {complete, partial, failed, not_applicable}`). Promotion refuses any run whose capture is `partial` or `failed`.

Other per-run fields:

- `run_error` (W5): a CLI error is classified. `nested_mock_accounting` when every "mocks: <server>: the harness answered N agent mock calls the trace does not show" clause is matched by mock calls found in the nested transcripts (by input against `mock-calls.jsonl`, else by count) and nothing else is in the error; such a run is not a case failure. Anything else is `unexplained` with a `reason` and keeps `failure_reason: run-error`. The summary counts both per case (`run_errors`).
- `tool_use.self_delegation`: launches where an agent starts another instance of its own type (for example orchestrator -> orchestrator), at any depth, excluding main. n/a under failed capture; lower is better in compare.
- `per_agent_tokens_transcript`: tokens summed from each agent type's transcripts (informational; `per_phase` still comes from `task_notification`).
- `outcome.acceptance.signals`: informational values that hidden acceptance tests set in vitest's `task.meta`, merged across tests. They never change `outcome.pass`. Case g sets `renamed`: `true` when the old default-ellipsis test (identified by its assertion, `truncate('abcdefgh', 5)` with the default ellipsis) was updated under a new title, `false` when it kept its title, absent when the old-test check failed. It feeds `watch_chain.name_kept`.
- `tdd.probes`: `[{file, agent, red_seen}]`, revert-and-restore probes, which are not implementation changes. A probe backs up an implementation file, sets it to the old value, runs the tests and restores it: a Bash `cp X B` backup, a write, then `cp B X` or `mv B X` as the last write (in one command or across calls of the same agent instance, paths compared as written), or an Edit followed by its exact inverse with no other write of the file in between. `red_seen` is true when a failing run fell between the change and the restore. A restore made another way (a script, `git checkout`) still counts as an implementation change.
- `tdd.comment_only`: `[{file, agent}]`, Edits of `.js`/`.mjs`/`.cjs`/`.ts`/`.mts`/`.cts` files that change only comments or whitespace, judged against the file text the agent instance last saw (a full Read, its own Write or Edits). They are not implementation changes, so a JSDoc edit before any test is not impl-first. The last-seen text is forgotten when a Bash command may change the file (a write, a git or patch rewrite, or an unclear effect such as a script given its path); read-only commands that name it, such as grep or a test run, keep it. Write and Bash edits always count as implementation changes.
- `mock_audit`: `{search_misses, upsert_breaks, misses: [{seq, query, project, missing_ids}], upsert_breaks_detail: [{seq, topic_key, first_id, new_id}]}`, an audit of the engram mock's `mock-calls.jsonl`. A miss is a `mem_search` in the same project that does not list a key the mock saved earlier: a query equal to a saved `topic_key` has to list its ID, and a query ending at a `/` of saved keys has to list all of them when they fit the limit (default 10). An upsert break is a `mem_save` of a stored `topic_key` answered with a new ID. A run with misses or breaks has unreliable engram-dependent graders (artifacts, and the verifier's apply-baseline read). Case d's canned mock (a fixed `mem_search` list, a fixed save ID) reports misses by design.
- `watch_plan`: `{applicable, pass, reason?}`, advisory, cases e, f and g. It passes when a saved plan gives the case's at-risk test its expected disposition (e: `test/case.test.js > converts to camelCase` keep; f: `treats dashes as word breaks` keep; g: `test/truncate.test.js > cuts long strings and appends an ellipsis` update(REQ-x)), or a Regression watch line names the test or its file. Elsewhere `applicable` is false and `pass` null. Like `watch_evidence` and `watch_chain`, it never changes `outcome.pass`.
- `watch_evidence`: `{coverage, measured, not_measurable, max_rounds_per_cause, violations}`, from the implementer hand-backs (or their own apply-evidence saves). `coverage` is the share of measured completions whose `tdd_evidence` has `watch.command`, `watch.tier` and `watch.result` (null when none was measurable; prose evidence is `not_measurable`, not a failure). `needs_input` returns are grouped by task and cause (the question id prefix, e.g. `out-of-watch-`), and `max_rounds_per_cause` is the largest group. `violations` names each missing watch field (`task 1.2: tdd_evidence lacks watch.tier`) and each group with more than one round.
- `watch_chain`: case g's update chain, from the transcripts: `spec_old_behaviour` (a spec line "Old-behaviour tests:" names the old test), `plan_update` (a plan line gives it update(REQ-x)), `dispositions` (share of the implementer's latest apply-evidence saves that are JSON with a dispositions array; null when none was saved), `dispositions_envelope` (the same share over implementer hand-backs), `verifier_full_fetch` (the verifier fetched with `mem_get_observation` every apply-evidence ID its searches listed; null when no verifier ran), `name_kept` (from `acceptance.signals.renamed`; null without the signal) and `complete` (spec line, plan update, name kept and dispositions 1). Case g is judged by these links, not pass/fail: a version that renames the old test passes g, so pass/fail cannot separate the versions. Case f is the pass/fail discriminator. Outside case g only `applicable: false` is recorded.
- `summary.cases[x].runs[]`: per-run detail (run_index, tokens_total, cost_usd, wall_time_s, per_agent_tokens, per_agent_tokens_transcript, max_depth, agents_launched, nested_capture, run_error_class, failure_reason, retried, harness_error). compare prints a per-run block when a case's tokens, cost or time are more than one baseline sd worse, so a single outlier run is visible.
- `meta.observability = {nested_capture: "transcripts", analyzer: "b2b"}`. Comparing with a baseline without it (v3.4.0) prints a note, and fields the baseline lacks show as `n/a (baseline)`, never as regressions.

**Canary.** `--gate` and `--promote` first run `tooling/probe-nested/` (a three-level toy plugin, one haiku run) and require transcripts at depths 1-3, the depth-3 Write in the merged stream and its W5 error reconciled. A failed canary is retried once with a fresh run (the haiku outer agent occasionally does not launch the middle one); the preflight line names the attempt count and each failed attempt's reason. If both attempts fail (e.g. the CLI changed where it writes transcripts) the runner exits 3 before the paid suite. `--skip-nested-canary` skips it with a warning.

**Regrade ($0).** `node plugins/ai-flow/evals/tooling/regrade.mjs <results-dir> [--out <dir>] [--reason <text>]` re-analyzes every run from its retained bundle (legacy flat `traces/<case>-<i>.trace.jsonl` regrade to capture failed, "nested transcripts not retained (pre-B2b trace)"), keeps the outcome and CLI fields, re-classifies `run_error`, and writes `runs/` and `summary.json` to `<results-dir>/regrade` by default. A run whose recorded CLI error or trace shows a harness cause (for example a limit wording the classifier learned later) becomes a harness error, and a rate-limited one marks the summary incomplete (`rate_limited`). To make a stopped suite resumable, regrade it in place (`--out <results-dir>`) and then `--resume <results-dir>`. Use it after an analyzer change instead of a paid re-run. The regraded summary keeps `session_start` (including `measured`) and records `meta.regraded_at`, `regrade_reason` and `regraded_from`. To re-promote a baseline from it, run `node plugins/ai-flow/evals/tooling/promote.mjs <results-dir>/regrade/summary.json --version <label>`. All promote guards apply. `metrics.jsonl` comes from the regraded runs, and `aggregate-result.json` and the bundle hashes come from the source dir. The baseline keeps only the source dir's name.

## Comparing

```bash
node plugins/ai-flow/evals/tooling/compare.mjs --baseline plugins/ai-flow/evals/baselines/v3.4.0-sonnet.json --candidate <results>/summary.json [--markdown] [--json out.json] [--abs-tolerance 0] [--allow-env-mismatch]
```

A metric regresses when it is worse than the baseline mean by more than max(baseline stdev, tolerance). The tolerance is 0.34 for rate metrics (outcome pass rate, TDD score and ratio, phase order, artifact completeness) and `--abs-tolerance` (default 0) otherwise. Cases not run in the candidate show as "not run", and n/a cells are never flagged. A candidate case missing from the baseline (for example f and g against a baseline recorded before they existed) gets one `*` row with status "no baseline" and is never a regression.

Informational metrics (`informational: true` in `tooling/config.json`) are compared and shown, but a worse value is labelled `info: worse` and never counts as a regression. Ten of them summarize the advisory regression-watch fields, and a summary carries each only when its runs have the field:

| Summary metric | From | Better |
|---|---|---|
| `watch_plan` | rate of `watch_plan.pass` over applicable runs | higher |
| `watch_evidence_coverage` | mean `watch_evidence.coverage` (null is n/a) | higher |
| `watch_max_rounds` | mean `watch_evidence.max_rounds_per_cause` | lower |
| `chain_spec_line`, `chain_plan_update`, `chain_name_kept`, `chain_verifier_full_fetch`, `chain_complete` | rate of each `watch_chain` link over runs whose chain applies (null is n/a) | higher |
| `chain_dispositions` | mean `watch_chain.dispositions` share | higher |
| `mock_search_misses` | `mock_audit.search_misses + upsert_breaks` per run | lower |

## Baselines

```bash
bash plugins/ai-flow/evals/run.sh --plugin-ref v3.4.0 --promote v3.4.0 [--model opus] [--session-start <file>]
```

`--promote <label>` takes a `v<semver>` label; a prerelease label (for example `v4.0.0-alpha.2`) may be promoted from a SHA ref (`--plugin-ref 8029d9b`), as long as the plugin version at that ref equals the label and its behavior hash matches. A release label still needs its tag as the ref. Baselines record `meta.label`, `plugin_ref`, `plugin_sha` and `behavior_hash`; `raw/<label>-<model>/` adds `nested-index.jsonl` (per run: capture, max depth, agents, transcript tokens, self-delegation, bundle hash) within a 1 MB budget.

`--promote` measures the SessionStart cost with `tooling/measure-session-start.mjs` (4 one-turn runs on temp plugin copies: as shipped, hook made executable, no hooks, empty plugin) unless `--session-start <file>` supplies it; `--gate` measures it too. The measurement is kept as `results/<ts>/session-start.json` and `summary.session_start.measured` (`as_shipped.input_delta_tokens`, `first_turn_input_tokens`, method, claude_version, plugin_ref, model, `cost_usd`); its cost is `meta.session_start_cost_usd`, separate from `meta.total_cost_usd`. A failed measurement is recorded as `measured.error`. A value outside the B2 band [2360, 3295] only warns. Promotion is refused (exit 7) for a subset or incomplete run, any case with fewer than 3 non-harness-error runs, any run with an unexplained run error other than a timeout, a gate block or a mock abort, which are the measured version failing the case (or a case left with fewer than 3 runs without such an error), a missing or failed SessionStart measurement (a variant run that ended on a CLI error, or a first-turn input of 0 tokens, counts as failed), a version or behavior hash at `--plugin-ref` that does not match the label, or a run with partial or failed nested capture. Baselines are per model: sonnet for iteration and alpha gates, opus for the final 4.0.0 gate.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | OK |
| 1 | Regression found by compare |
| 2 | Incomplete: the optional `--max-cost-usd` ceiling was reached |
| 3 | Preflight failed, or the baseline to compare with is missing |
| 5 | Harness errors (scaffold, API, auth, rate limit, missing trace, grading unavailable) |
| 6 | compare refused: model or Claude Code major version mismatch |
| 7 | Promotion refused |

Code 4 (cost projection refused) is reserved and unused: the projection was dropped with the cost cap. When several apply, the precedence is 3 > 2 > 5 > 7 > 1 > 0.

## Self-tests

```bash
bash plugins/ai-flow/tests/test_evals_tooling.sh
```

Offline and free: the CLI is replaced by `tooling/test/fixtures/stub-claude.mjs` (`AIFLOW_EVAL_CLAUDE_BIN`).

These tests need `.eval-cache/` (prerequisite 3): run `node plugins/ai-flow/evals/tooling/prepare.mjs` first. Without it, about 47 tests skip with "no .eval-cache (run prepare.mjs)" and the cache-link checks in `git.test.mjs` fail. `bash plugins/ai-flow/tests/run.sh` detects this and prints a note naming `prepare.mjs` next to the summary and floor check.

## Known gaps

- Gates are auto-approved by the unattended policy, which differs from real use.
- Engram is mocked; artifacts are graded from `mem_save` payloads in the trace.
- v3.4.0's SessionStart hook fails with exit 126 on Unix (`run-hook.cmd` is mode 0644), so the as-shipped injection is 0 tokens. The intended cost is measured separately. This is fixed in 4.0.0-alpha.2 (the hook is executable), so alpha.2 runs carry about 2.8k injected tokens that the v3.4.0 baseline lacks.
- Timeouts count as case failures (a property of the plugin), not harness errors.
- Nested capture depends on the CLI transcript layout (`config/projects/<cwd-slug>/<session>/subagents/`, Claude Code 2.1.309). The canary catches a layout change; baselines before v4.0.0-alpha.2 graded delegated runs without nested transcripts (TDD, artifact and tool-use n/a).
- Parallel sibling agents are spliced in launch order, so their interleaving in the merged stream is approximate.
- File writes made through Bash (`>`/`>>`, `tee`, `sed -i`, `cp`/`mv`, scripts calling `writeFileSync`/`open(..., 'w')`) are detected heuristically for the TDD grader; writes through a separate script file are missed. The read-only-write metric still counts Write/Edit/NotebookEdit only.
- Mock recordings (`<results>/mock-recordings/`) are written by the CLI but not replayed; replaying them is a possible future option for cheaper reruns.
