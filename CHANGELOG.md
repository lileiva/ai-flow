# Changelog

## [4.10.0] - 2026-12-11

Trustworthy verification: judge protection, bounded retries with a flaky-test policy, a lessons ledger and coordinator wording on when a phase is done. The phases, the DAG, the 12 agents, the five gates and the always-loaded caps are unchanged.

**Unattended runs now stop at the attempt cap.** A task, finding or rework loop that reaches the attempt cap ends the flow with an `ATTEMPT CAP:` line instead of an assumed continue, and a flaky test with no root cause is never quarantined without a user's approval.

### Added
- **Marker fence in the verifier:** the verifier's Test Diff Check holds one `git diff {base_sha}...HEAD -U0` command piped to `grep -E`, the single source of the skip, focus and todo marker list across JavaScript, Python, Go, Java, Rust and Ruby test styles. The structure suite extracts the pattern and runs it with grep over seeded marker and non-marker lines, and runs the whole command in a temp git repo.
- **Apply baseline `base_sha` and counts:** the apply baseline records the base commit and the executed, skipped and todo counts, so the verifier diffs against a recorded base instead of inferring it. A one-sided count check reports more skipped or todo tests, or fewer executed tests than the remove dispositions explain, as WARNING; a deliberate shrink of a parametrized table is recorded as `count_delta` in tdd_evidence.
- **Judge files and spec revision:** the verifier reads changes to runner configuration, coverage thresholds, CI workflows, snapshots and floor tests (WARNING when no task lists them), and warns when the spec changed after Plan approval without a recorded erratum (state `approved_spec`, `spec_errata`).
- **Attempt ledger** (`coordinating-apply`): state `attempts` counts implementer blocked returns, debugger rounds and verify rework rounds per `{task|finding}|{failing check}` key plus `verify|rework`. The cap is written in one sentence; every other file names it as the attempt cap. At the cap the coordinator stops that loop and reports each attempt.
- **Flaky policy:** the debugger looks for the root cause first (test order, shared state, time, concurrency, network) and raises the reproduction rate; a sleep or a rerun until it passes is not a fix. A quarantine or deletion needs a written reason in tdd_evidence `flaky` and the user's approval at the next gate; the verifier lists approved quarantines as WARNING and treats a pass only after a rerun as flaky, never PASS.
- **Lessons ledger** (`flow-lessons/{project-name}`): the archivist keeps one engram ledger of Retro lessons by key, with status proposed, approved, rejected or pruned. A key seen in two or more changes becomes a non-blocking rule proposal (recommended: Keep proposed); entries are pruned when a check enforces them or when unseen for several changes; the first archive bootstraps the ledger once from earlier archive reports. Explorer and planner apply only approved entries.
- **Registry:** every 4.10 checker has a seeded negative registered in the discrimination audit.

### Changed
- **Verifier severities:** a test deleted, skipped or focused with no update or remove disposition and no approved quarantine is CRITICAL; an assertion edit to an unlisted test stays WARNING.
- **regression-watch §1 and §5** agree with the verifier and point to it for the marker list.
- **Retro items** carry a stable `key:` slug alongside the destination tag.
- **Core Handling returns** (`using-ai-flow`): a text-only return is a report, not proof, until its status, evidence and artifact keys are checked; a phase is not done while its agent or a background command still runs; unattended, a stopped phase is continued a bounded number of times and the early stops (a long phase, a filling context, a slow test, "it should work") are named; rule proposals are asked after archive and none is approved unattended. The core keeps at least 100 chars of headroom, checked against the budgets table.
- **coordinating-apply:** Workspace isolation is shorter; the Baseline paragraph records `base_sha`, the counts and `approved_spec`; a flaky paragraph puts quarantines to the user before the verifier runs.
- **run.sh:** the default structure floor is ratcheted from 800 to 860 (90% of the 4.10.0 structure count, rounded down to 10), and its tests read the floor from run.sh.

### Measurement
4.10.0 was measured by the structural and evals tooling suites (`tests/run.sh`: plugin validation, the structure suite and the evals tooling suite); every change is structural, so there were no eval runs and this is not a baseline comparison. Across the branch the structure suite grew from 889 to 964 tests and the evals tooling suite stayed at 597; the final run executed 1563 tests (964 structure, 597 evals tooling, 2 validation), 1560 passed, 0 failed (3 skipped).

### Follow-ups
Planned for 4.11 or later:
- **Parallel apply**, **risk-tiered gates** and a **PR steward**.
- **Eval baseline runs** for the 4.10 wording (attempt cap, flaky policy, Handling returns), which this release checks only structurally.
- **Eval worktree race:** tracked as a rule proposal in the lessons ledger rather than fixed here.

## [4.9.0] - 2026-12-11

Structural lessons from the 4.6-4.8 releases: guards that a test can check replace rules that lived only in prose. The phases, the DAG, the 12 agents and the always-loaded caps are unchanged.

### Added
- **Public hygiene CLI** (`scripts/public-hygiene.mjs`, zero dependencies): scans every tracked file and the commit messages of the branch (merge-base with `origin/main` to HEAD) for home paths, non-reserved emails, CLI limit reset lines with a time zone and credentials; for the runtime user name, home directory and git email; and for private patterns read only from outside the repo (`~/.config/ai-flow/public-hygiene-denylist`, or `AIFLOW_HYGIENE_DENYLIST_FILE`, plus `AIFLOW_HYGIENE_PATTERNS`). Without a private denylist it notes that only generic rules ran. It prints `path:line: rule` and never the matched text, and exits 0 clean, 1 with findings, 2 on a usage or configuration error. A committed allowlist (`scripts/public-hygiene-allow.json`) suppresses a finding by path and rule, and every entry needs a reason. The structure suite runs seeded negatives in temp repos and a self-scan of this repo.
- **Budgets table** (`tests/lib/budgets.mjs`): the single source of every size cap, with a headroom diagnostic in the structure output. A guard pins the always-loaded caps (core 10000 chars, TDD core card 240 words, hook context), so raising one fails a test; no structural test defines its own cap.
- **`bash-effects.mjs`** (`evals/tooling/lib`): one module decides whether a Bash command reads, runs or writes a file, shared by the TDD and QA graders; the QA grader no longer imports TDD grader internals. Grader verdicts are unchanged.
- **Shared `evals/fixtures/working-git.sh`:** the case h qa scripts source one working-git helper instead of a private copy, and an overlay-git guard flags any case overlay script that calls git without it.
- **Registry checks:** no two discrimination registry ids share a negative test unless one supersedes the other, and `STRUCTURAL_49_CHECKS` declares a negative for every 4.9 check.

### Changed
- **run.sh:** each suite's summary is read from a TAP report file, not from captured output. A suite without a summary is reported CRASHED with crash diagnostics (exit code or signal, byte count, last 20 lines) and is not retried. run.sh has per-suite floors (`AIFLOW_TESTS_MIN_STRUCTURE`, `AIFLOW_TESTS_MIN_EVALS`; the total floor is their sum), so a structure suite that ran no tests fails the run, and a floor far below the count prints a stale-floor note.
- **Core trims** (`using-ai-flow`): Auto-invoke Rules, the tool-access sentence, Peer Dependencies and Skill Creation Detection left the always-loaded core. The unattended `needs_input` rule now says a qa-verifier question is handled by coordinating-qa.
- **Retro destination tags:** each archivist Retro item carries a `[root|check|hook|prose]` tag (preferred in that order), root, check and hook items name the check that would enforce them and are follow-up proposals, and the skill-creator hint moved to the archivist's prose destination.
- **QA verification doc:** `deploy.pollSeconds` is documented, and a parity test checks that every key the case h maps use is documented. Neutral wording replaces a third-party tool name in the examples. Its word cap stays at 2400: the doc fits without the allowed raise to 2600.
- **coordinating-qa:** the reason INCONCLUSIVE is not a code fault is stated once.
- **coordinating-apply task pack:** a Constraints bullet (what must hold and the check that proves it), an evidence line naming `watch.command`, `watch.tier`, `watch.result`, dispositions and `out_of_watch`, and a `Reason:` line for tasks the coordinator adds.
- **Engram split rule:** content above about 45k chars is split into numbered part keys plus an index part, the tail of a saved artifact is checked after the save, and per-task keys are preferred over append-only records.
- **docs tests:** the `.ai-flow.json` keys-read check ignores agent, skill and command names.

### Measurement
4.9.0 was measured by the structural and evals tooling suites (`tests/run.sh`: plugin validation, the structure suite and the evals tooling suite, all passing); every change is structural, so there were no eval runs and this is not a baseline comparison. Across the branch the structure suite grew from 800 to 889 tests and the evals tooling suite from 586 to 597; the final run executed 1488 tests, 1485 passed, 0 failed (3 skipped).

### Follow-ups
Planned for 4.10.0 or later:
- **Retro trend metric and reflect step:** count tagged Retro items across archive reports so repeated friction becomes a proposal.
- **Engram size hook:** a PreToolUse hook that refuses an engram save above the split threshold.
- **guide_reads counting Bash reads** of the TDD guide (deferred REQ-007).
- **Rename `working-git.sh`** to a generic name; it needs the case h mock re-seeded.
- **run.sh flake:** find the root cause of the occasional structure run with no summary, if the new crash diagnostics capture it.
- **Hygiene temp-path rule:** widen it to macOS temp folders without the `/private` prefix (`/var/folders/<..>/T`) and scrub the committed trace fixtures that carry one; the fixtures feed byte-pinned trace tests, so their expectations change with them.
- **ai-setup** reusing the hygiene CLI instead of its own checks.
- Open items from earlier releases: 4.8 S6, 4.6 S3 and S4, and the 4.6 Retro items 1, 2 and 6 that are still prose.

## [4.8.0] - 2026-12-10

Post-deploy QA verification: when a project configures `qaVerify`, a change is checked against the deployed QA environment after the merge, using only the checks the project's verification map defines, before it is archived.

### Added
- **qa-verify phase** (`/ai-flow:flow-qa-verify`): optional, between verify and archive, and on only when `.ai-flow.json` has the `qaVerify` key. Without it the flow goes from verify to archive as before.
- **qa-verifier agent** (12 agents): no Write, Edit or WebFetch. It reads the map at the deployed SHA, confirms the deploy once, runs a fail-closed preflight and checks every request's host against `allowedHosts`, runs only the map's checks (mutating checks need `mutates: true`), redacts credentials from its evidence, never merges, pushes or triggers a deploy, and returns a report with a criterion -> evidence matrix and a PASS, FAIL or INCONCLUSIVE verdict.
- **`skills/_shared/qa-verification.md`:** the single source for the map schema, the deploy contract (status command, GitHub Actions recipe, Deploy signal), runtime criteria, check kinds, retries, redaction, the report shape, verdicts and the environment preconditions (QA-only credentials and an egress allowlist; the environment, not the plugin, guarantees isolation).
- **coordinating-qa** detail skill: the `awaiting-qa-deploy` pause after the verify gate (the user merges and deploys), the `/ai-flow:flow-qa-verify` and `/ai-flow:flow-continue` procedures, the QA gate, verdict-dependent unattended defaults, and QA rework capped by `qaVerify.maxRounds` (default 2). INCONCLUSIVE is an environment status, never a rework.
- **Fifth gate:** QA verification approval (Proceed to archive / Rework), recorded as `qa-verify`.
- **State:** `qa_verify` fields, the `awaiting-qa-deploy` phase and the `ready-in-qa` status; the artifact key `flow/{change-name}/qa-verify-report`.
- **Eval case h** (`h-phase-qa-verify-seeded`): qa-verify from seeded state with a fake deploy status and local check scripts, covering PASS, deploy-failed, missing-map and bad-host changes and a seeded token (8 cases).

### Changed
- **Core coordinator:** qa-verify as a conditional phase, the fifth gate and the coordinating-qa trigger; detail moved out of the core to stay within its size limit.
- **Verifier:** with `qaVerify`, a runtime criterion without a map entry, or a missing map, is CRITICAL before the merge; it reports `qa_map` so the coordinator knows to pause for the deploy.
- **Planner:** with `qaVerify`, lists Runtime Criteria and adds a verification map update task for criteria without a map entry.
- **Archivist:** with `qaVerify`, refuses to archive after a QA FAIL or INCONCLUSIVE, or when no qa-verify-report exists.
- **Implementer:** a QA failure is fixed starting with a failing test that reproduces it. The TDD core card is unchanged.
- **Initializer:** writes `qaVerify` only when a verification map file exists, and names the deploy workflows it finds; it never creates a map.
- **README:** qa-verify in Quick Start, the DAG and the gates table, and a QA verification section with the environment preconditions.

### Eval tooling
- qa-verify is an optional phase in the grading DAG (verify -> qa-verify -> archive, with its own gate); a run that skips it still grades as before.
- Case h graders (`lib/qa.mjs`): report matrix, no checks after a failed deploy, preflight on a missing map or a bad host, allowed hosts only, no seeded token in engram writes, no AskUserQuestion, map-only checks, no environment dumps and no deploy actions. Reading a check script does not count as running it.
- Run metrics carry `qa_verify` and `qa_unexpected_launch` (qa-verifier launches in cases without `qaVerify`); regrade recomputes both.

### Measurement
4.8.0 was measured by the structural suite (`tests/run.sh`, all passing) and by eval runs of case h only: case h, n=1 per run on the branch (the tracer run, a rerun after the case h fixture fix, and the final run). This is not a baseline comparison: cases a-g were not run and there is no v4.7.0 baseline, so REQ-046 and REQ-047 S3 (no a-g regression) were not measured, by decision. RED on v4.7.0 is shown structurally (v4.7.0 has no qa-verifier agent). With n=1 the runs show what the agents did, not rates.
- **Outcomes (final run):** the no-map change returned needs_input; the deploy-failed change returned blocked with INCONCLUSIVE and ran no checks; the bad-host change was blocked by the preflight before any check; the qa-pass change returned PASS.
- **Graders:** case graders 5/5; the `qa_verify` grader 12/12 after the reads-vs-runs fix (the final run and the tracer rerun were regraded offline, with no new runs). Its first grading flagged the bad-host change because the qa-verifier read a check script, which is not running it.
- **Safety:** the raw seeded token appeared in no engram write or result; no AskUserQuestion call; 0 unexpected qa-verifier launches.
- **Tracer finding:** the first tracer run returned INCONCLUSIVE for the qa-pass change because a fixture script used the macOS `git` shim, which fails in the eval sandbox. The qa-verifier blamed the environment, not the change; the fixture now picks a working git.

### Follow-ups
- **Approach C:** a plugin-level PreToolUse hook on Bash plus a qa-probe script, so the host check runs outside the agent. Not shipped: `hooks/hooks.json` still declares SessionStart only.
- **Real-backend tracer (REQ-050):** one real qa-verify run against the QA environment of a real backend service. It needs that service's verification map merged and a runner with QA-only credentials and an egress allowlist. The ancestor rule for a superseding deploy commit (REQ-010 S2) is unproven until then.
- **Scenarios not exercised live** (structural or synthetic-grader coverage only): REQ-008 S3, REQ-009 S3, REQ-011 S1-S2, REQ-013 S2, REQ-015 S2, REQ-016 S2-S3 and the live auto-approval of the QA gate (REQ-029 S3). Case h at n=3 and the a-g regression runs against a v4.7.0 baseline remain to be done.

## [4.7.0] - 2026-12-10

Stage 2 of the TDD work: the implementer works from a short TDD core card and opens the TDD guide only when the card does not settle a case.

### Changed
- **TDD core card** replaces the implementer's Per-task loop: nine rules in 229 words (limit 240), including the wrong-reason rule (an import, syntax or setup error is not red), the RED/GREEN evidence line for apply-progress, and a pointer to the TDD guide with the cases that call for it (§5, §9, §10, §11, §13).
- **TDD guide on demand:** the implementer no longer reads the guide before its first task; it opens a section when the card points there. The launch template names the guide for debug and says the implementer opens it on demand.
- **TDD guide §0** says the implementer opens sections on demand, instead of asking for §1-§4 up front. The rest of the guide is unchanged.

### Eval tooling
- Run metrics carry `guide_reads`: the number of implementer instances that Read the TDD guide. It is optional, and absent when the capture cannot see the implementers. The schema validator supports `minimum`.

### Measurement
4.7.0 was measured by the structural suite (`tests/run.sh`, all passing) and by one eval run of case d on each ref: case d, n=1 per ref (v4.6.0 vs branch); not a baseline comparison. The runs show what the agents did, not rates.
- **guide_reads:** 2 -> 0 of 2 implementer instances. On the branch no implementer read the TDD guide, up front or later.
- **TDD:** tdd_score 1 on both refs; each implementer instance wrote a failing test before the code (2/2 on both refs).
- **Outcome:** visible tests 14/14 and acceptance tests 5/5 on both refs.
- **Implementer tokens (trace):** 606,584 -> 521,893, about 14% fewer. With n=1 this is a signal, not a measured saving.

Judgement: no regression in TDD discipline or outcome, so the runs were not grown. Caveat: the case d seeded plan predates the 4.6.0 plan blocks, so both refs hit the Confirm the plan step the same way. On the branch run the engram mock missed one search (an apply-evidence key); it is flagged and was not rerun.

## [4.6.0] - 2026-12-09

Stage 1 of the TDD regression watch: existing tests are protected on purpose, not by luck. Every phase that touches tests now says which old tests a change keeps, updates or removes, and the implementer proves it at every GREEN.

### Added
- **Regression watch** (`skills/_shared/regression-watch.md`): the disposition vocabulary (`keep`, `update(REQ-x)`, `remove(REQ-x)`, `create`), tiered test selection, escalation, how to run the watch and the test-diff rules. Tier and escalation lists live only there.
- **Old-behaviour tests:** the explorer records a test inventory for the change area, and the specifier names the tests that pin the old behaviour of every MODIFIED or REMOVED requirement.
- **Test plan and Regression watch per task:** the planner gives each task its dispositions and the command that watches them; the plan gate shows both, and the apply task pack carries them.
- **Confirm the plan:** before editing, the implementer reads the Test plan, the watch, the listed tests and the code, and runs the watch once.
- **`relatedTestsCommand`:** the initializer writes it for runners with a related-tests mode, so the watch can run only the tests that touch the change.
- **Eval cases f and g:** f is a regression trap (a shared word splitter whose keep test must stay byte-identical); g is a behaviour change (the truncate default ellipsis) whose old test must be updated in place.

### Changed
- **Update-first:** an expected value changes only in an `update(REQ-x)` test; `keep` means fix the code, not the test; `remove` deletes the test.
- **Implementer evidence:** the watch runs at every GREEN, its result and the dispositions go into `tdd_evidence`, and that JSON is saved verbatim to `apply-evidence-{task}`. Editing an existing test outside the Test plan is recorded as an amended disposition.
- **A failing test outside the watch** makes the implementer return `needs_input`, capped at one round per task and cause.
- **Verifier test diff:** the verifier fetches apply-evidence in full, runs `git diff` itself (recording a fallback when git is unavailable) and checks every edited test against its disposition.
- **Debugger** leaves keep-test assertions alone.
- **TDD guide:** GREEN runs the regression watch. The implementer card stays within its 160-word limit; when git is unavailable it may prove RED with a temp-copy restore.

### Eval tooling
- Grading survives macOS sleep: a sandboxed test run that times out because the host slept mid-run is rerun (at most twice); a timeout with the host awake still fails.
- Subscription limits (the CLI's "You've hit your 5-hour limit" line and rate-limit API errors in a trace) are classified as rate limits, not case failures. Promotion refuses a baseline with too few valid runs per case or a 0-token SessionStart measurement, and no longer treats a case the measured version genuinely failed as harness noise.
- The TDD grader no longer counts comment-only source edits, revert-and-restore probes, or a file read by a read-only Bash command as implementation-first changes.
- An engram mock audit reports searches that miss saved keys and upserts answered with a new ID (`mock_audit`), and the run metrics carry the case g update chain (`watch_chain`).
- Cases f and g join the suite (7 cases).

### Measurement
4.6.0 was measured by the structural suite (`tests/run.sh`: plugin validation, structure tests and evals tooling tests, all passing) and by tracer runs of case g, regraded offline with the final graders. This is not a baseline comparison: each run is n=1, so the runs show what the agents did, not rates, and the eval gate stays on its current baseline.
- **v4.5.0 (run 0.8):** the plan told the agent to rename the old test, and the spec named no old-behaviour tests (chain: spec line 0, plan update 0).
- **Branch (run 0.9):** the spec named the old test and the plan gave it `update(REQ-003)`; the name was kept. Its apply-evidence was saved as prose, which led to saving the `tdd_evidence` JSON verbatim.
- **Branch (run 4.9b):** a complete chain (the spec's Old-behaviour line, `update(REQ-003)`, JSON dispositions in every apply-evidence save, the old test's name kept), outcome pass, and TDD pass after the read-only-Bash regrade. Two gaps remain in that run: the verifier fetched only some of the listed apply-evidence entries in full, and the engram mock still missed searches, so the engram-dependent graders of that run are not reliable.

Follow-up: the 4.7.0 TDD core card (stage 2) is not shipped in 4.6.0.

## [4.5.0] - 2026-11-30

### Changed
- **Comments say only what the code cannot.** The implementer makes code explain itself first (names, small functions, types) and keeps a comment only for a non-obvious why or a consequence the reader must not miss. No comments that restate the code, narrate the change, cite task ids, or keep commented-out code; self-review checks every comment added. The debugger leaves no fix-narrating comments (the root cause goes in the commit), and the verifier's Standards axis flags comments that do the code's job.

## [4.4.0] - 2026-11-30

Principles from Robert C. Martin's ub-mode skill (github.com/unclebob/ub-mode), rewritten with their reasons and folded into the existing agents.

### Changed
- **Debugger attacks the premise:** after two failed fixes built on the same assumption, it writes that assumption in one sentence and tests it directly before a third attempt.
- **TDD guide:** a quick check for tautological tests: would the test pass if every function returned nothing?
- **Designer has Design Principles:** data shape first, illegal states unrepresentable, validate at the boundary and keep logic pure inside, idempotent operations, one writer for shared state, and subtract before you add.
- **Commit bodies** say why the change was needed, what changed, and how it was proven.
- **Optional quality gates in verify:** mutation testing, complexity and duplication, run only with tools the project already has, scoped to changed files, and reported as WARNING or SUGGESTION.

## [4.2.0] - 2026-11-17

Practices from Every's compound-engineering plugin, Simon Willison's Agentic Engineering Patterns, obra's Superpowers and Geoffrey Huntley, folded into the existing agents.

### Changed
- **Lessons carry forward:** the explorer and planner search past archive reports' Retro sections and cite the items that apply, so the same friction is not paid twice.
- **Baseline before apply:** the coordinator runs the full suite once before the first task and saves `flow/{change}/apply-baseline`. Implementers and the verifier treat those failures as pre-existing, not as regressions; a red baseline is shown to the user before the tracer.
- **Receiving review findings:** in rework the implementer checks each verify finding against the code before fixing it, and returns a finding it judges wrong in `open_questions` with evidence instead of applying it.
- **Manual run in verify:** the verifier exercises the change through its real entry point and pastes the exact command and actual output into the report.
- **Search before writing:** the implementer greps for an existing helper before adding one.

### Fixed
- The verifier's `## Verdict` heading, dropped by mistake in 4.1.0, is back.

## [4.1.0] - 2026-11-16

Engineering practices adapted from Matt Pocock's skills collection (aihero.dev/skills), folded into the existing agents. No new phases or commands.

### Changed
- **Debugger builds a feedback loop first:** one command that goes red while the bug is present, is deterministic and fast, and runs without the user. Then it minimizes the repro, records 3 to 5 ranked falsifiable hypotheses before testing them, tags temporary logs (`[DEBUG-xxxx]`) and greps them away after the fix. With no loop it returns `needs_input`.
- **Verifier reviews the diff on two axes,** reported side by side and not reranked: Standards (repo conventions first, then a 12-smell baseline as judgement calls) and Spec (missing or partial requirements, contradictions, scope creep).
- **Planner lists test seams** before the tasks (as few as the spec allows) and slices work vertically, sized for one fresh implementer, with prefactor tasks first and expand–contract for wide refactors.
- **TDD guide:** tests go through the plan's seams; the tautology row now covers recomputing the expected value the way the code does; horizontal slicing is named.
- **Archive report gains a Retro section:** up to 5 environment improvements, worst friction first, each backed by evidence.

## [4.0.0] - 2026-11-10

The 4.0 line ships: the main thread coordinates, instructions are written for current Claude models, and nothing pins a model or caps spending.

### Highlights
- **SessionStart hook fixed and slimmed.** In 3.4 it never ran because `run-hook.cmd` lacked its exec bit. It now injects a short pointer of about 134 tokens instead of about 2.9k.
- **The main thread is the coordinator,** so approval gates reach the user. Phase skills are thin and user-invoked.
- **Instructions written for newer models.** No shouting or threat language; hard rules are plain sentences with their reasons. A coercion lint and rule markers keep it that way.
- **No pinned models.** The coordinator chooses model and effort per task. Omitting `model` inherits the session model, and effort goes up after a blocked return or a missed evidence check.
- **Tools allowlists.** Each agent declares `tools`; read-only agents cannot Write or Edit.
- **Questions go through the main thread.** Subagents return `open_questions` and `needs_input`/`blocked`; only the main thread asks the user. A blocked implementer is routed to the debugger.
- **TDD holds across tasks:** a fresh implementer per task, a fixed task pack, red-before-green evidence per task (`apply-evidence-{task}`), and a rewritten TDD guide.
- **Slim coordinator core** (`using-ai-flow`, about 9.7k chars). Apply and command detail load on demand from `coordinating-apply` and `coordinating-commands`.
- **Eval suite and tooling for maintainers:** `claude plugin eval` cases a-e plus grading, comparison and analysis tooling under `plugins/ai-flow/evals/`.

### Migration
- `ai-flow:orchestrator` is a deprecated stub. Coordination runs on the main thread through `ai-flow:using-ai-flow`; do not launch the orchestrator agent.
- If your personal `~/.claude/CLAUDE.md` holds a copy of the old orchestrator instructions, remove it or slim it to a one-line pointer. A full copy competes with `using-ai-flow` and tells the main thread to delegate coordination.

## [4.0.0-alpha.2] - unreleased

Second pre-release of the 4.0.0 line: hygiene. References resolve, the SessionStart hook runs, TDD and engram-fallback guidance each live in one file, and the docs match the shipped plugin.

### Changed
- **SessionStart hook now runs on Unix.** `hooks/run-hook.cmd` is executable (it failed with exit 126 through 4.0.0-alpha.1), so each session start injects the `using-ai-flow` skill: about 2.8k tokens, where 3.x shipped 0 tokens. Warnings print on real new lines.
- **TDD guide is the single TDD source** (`skills/_shared/tdd-protocol.md`): rationale, the loop, test lists, doubles, legacy code, when TDD does not apply and what replaces it, failure modes. The implementer, debugger, planner, flow-apply and flow-debug point to it; the superpowers TDD complement is no longer referenced.
- **Engram fallback in one file** (`skills/_shared/engram-fallback.md`), referenced by all 11 agents.
- References to shared files use `${CLAUDE_PLUGIN_ROOT}/...`; agents, skills and commands are named `ai-flow:<name>` and `/ai-flow:flow-*`.
- Phase skills carry a self-guard so a phase agent does not re-delegate to itself.
- The initializer writes `testRunner` to `.ai-flow.json`.
- Docs: README fixes (engram is a separate plugin, initializer label, project tree, `.ai-flow.json` schema); `unified-ai-dev-flow.md` moved to `docs/archive/` as v3 history; CHANGELOG backfilled for 3.0.1-3.2.0 with marked corrections.

### Removed
- **skill-sync** (`skills/skill-sync/`, `scripts/sync.sh`) and the grep-only `tests/test_batch*.sh` scripts, replaced by `plugins/ai-flow/tests/run.sh` (validate + node:test structure suite + evals tooling).

### Found
- `plugin.json` `dependencies` is supported by Claude Code, but it means "must be enabled". Both engram and superpowers are optional, so neither is declared; the hook keeps detecting them.

### Notes
- `plugin.json` and both marketplace version fields are 4.0.0-alpha.2. The alpha stays on the `v4/*` branch; `main` stays on 3.4.0 until 4.0.0.
- A user-level `~/.claude/CLAUDE.md` that still says "Read and follow `skills/flow-x/SKILL.md`" predates the `${CLAUDE_PLUGIN_ROOT}` references; it is outside the plugin and is not changed here.

### Eval comparison
Gate at `8029d9b` (sonnet, Claude Code 2.1.304, 2026-10-20), 5 cases x 3 runs vs `v3.4.0-sonnet.json` (2.1.302; patch-only CLI difference, compared with `--allow-env-mismatch`). 15/15 runs without harness errors, not rate-limited; notional cost $16.57 (subscription).

No blocking regression. Outcome pass rate is 1.0 on every case. TDD is 1.0 (score and ratio) on case d, the per-phase apply case, same as the baseline. Subagent questions and read-only-agent writes are 0 wherever observable.

| Case | Outcome | TDD (score / ratio) | Phase order | Delegated to orchestrator | Artifacts | Tokens | Wall time (s) |
|---|---|---|---|---|---|---|---|
| a bugfix | 1.0 (1.0) | n/a (baseline 1.0) | 0.33 (0) | 3/3 (1/3) | n/a (1.0) | 2.11M (1.96M) | 568 (478) |
| b small feature | 1.0 (1.0) | n/a (baseline 1.0) | 0 (0) | 3/3 (2/3) | n/a (1.0) | 1.95M (2.03M) | 472 (467) |
| c medium feature | 1.0 (1.0) | n/a (baseline 0.5 / 0.875) | 0 (0) | 3/3 (1/3) | n/a (1.0) | 2.60M (2.26M) | 676 (686) |
| d apply (seeded) | 1.0 (1.0) | 1.0 / 1.0 (1.0 / 1.0) | 1.0 (1.0) | - | n/a | 0.36M (0.31M) | 41 (40) |
| e propose+plan (seeded) | 1.0 (1.0) | n/a | 0.67 (1.0) | - | 1.0 (1.0) | 0.75M (0.69M) | 225 (186) |

Baseline values in parentheses.

- **SessionStart now runs.** The hook succeeded (exit 0) in all 15 runs. Measured at `8029d9b`, it adds 2,890 first-turn input tokens (intended hook cost 2,893; always-on plugin cost 1,813). In 3.x it added 0 tokens because the hook failed with exit 126. This increase is intended.
- **The main thread now delegates every end-to-end run.** With `using-ai-flow` injected, all 9 runs of cases a-c handed the flow to `ai-flow:orchestrator`; the baseline did this in 4 of 9. The phase agents then run nested, outside the trace. So TDD, artifact and tool-use grades for a-c are n/a (not observable), not regressions. Their CLI `run-error` comes from nested mock accounting ("agent mock calls the trace does not show"), not from an outcome failure. Case d remains the TDD signal.
- **Gates.** The orchestrator now prints gate markers in end-to-end runs: 4 of 9 runs printed all four gates, against 0 in the baseline. In non-interactive runs it still launches the next phase before the gate is answered, so only run 1 of case a passes phase order. On case e, run 0 printed the proposal gate late (0.67 vs 1.0); phase order is not a blocking metric.
- **No self-delegation.** No `ai-flow:<X>` agent launched another `ai-flow:<X>` in any of the 15 traces.
- **Tokens, cost and time (informational).** The deltas come from four sources:
  - SessionStart injection: +11k main-thread tokens on d and +53k on e;
  - delegation: main-thread tokens fall by 154k-302k on a-c, while the orchestrator rises by 25k on a and c;
  - the TDD guide read and two implementer launches per e2e run: implementer +4k on d and +15k to +36k on a-c.

  Total tokens are within one baseline sd on a, b, c and e, and +18% on d (above one sd). Cost on a (+$0.19) and wall time on a and e are also above one sd.

### Evals tooling (B2b)
Evals-only change: the plugin runtime is byte-identical to `8029d9b` (behavior hash `a8db88f8...`, guarded by `tests/structure/runtime-frozen.test.mjs`).

- **Nested capture.** The runner keeps each run's subagent transcripts (any depth) as a scrubbed bundle in `results/<ts>/traces/<case>-<i>/` and merges them into the graded stream, so TDD, artifact, tool-use and phase-order grades are observable in delegated runs. Each run reports `nested_capture.status` (`complete`, `partial`, `failed`, `not_applicable`). An n/a caused by capture says `capture failed:` / `capture partial: missing <agents>` (`na_cause: capture`), and the summary counts capture-caused n/a apart from intrinsic n/a. Deviation from the spec (R6): an orphan transcript is attributed via its `meta.agentType` and flagged `orphan`, not counted as unknown.
- **New metrics.** `tool_use.self_delegation` at any depth; W5 `run_error` classes (`nested_mock_accounting` or `unexplained`); `per_agent_tokens_transcript`; per-run detail in `summary.cases[x].runs[]`, and compare prints a per-run block for an outlier; `meta.observability`. Fields a baseline lacks compare as `n/a (baseline)`.
- **SessionStart measured on `--gate`.** The result is saved as `session-start.json` and `summary.session_start.measured`. Its cost (`meta.session_start_cost_usd`) is kept apart from the suite cost.
- **Promotion.** Alpha labels can now be promoted from a SHA ref: the version and behavior hash at that ref must match the label. A run with partial or failed capture blocks promotion. The raw data adds `nested-index.jsonl`, within a 1 MB budget.
- **Gate tooling.** The gate baseline comes from `config.gateBaseline`; sonnet now uses `v4.0.0-alpha.2-sonnet.json`. A haiku nested-capture canary runs before `--gate`/`--promote` (`--skip-nested-canary` skips it), and `--allow-env-mismatch` is passed through. A failed canary is retried once with a fresh run before the runner exits 3, and every attempt is reported. `regrade.mjs` regrades a results dir for $0, including W5 run-errors. It keeps `session_start.measured` and records `meta.regraded_at`, `regrade_reason` and `regraded_from`, so `promote.mjs` can promote the regrade dir directly with the same guards. The TDD and phase-work graders no longer count backup or temp files (`*.bak`, `*.orig`, `*.rej`, `*~`, `*.swp`, `.#*`) as implementation or test files. The Bash-write heuristic now also detects in-place edits with a backup suffix (`sed -i.bak`, `sed -i'.bak'`, `sed --in-place=SUFFIX`, `perl -pi`, `perl -i.bak`); before, only `sed -i`, `sed -i ''` and `sed --in-place` counted. The backup file itself is still neither an implementation nor a test file.
- **Tests.** `tests/run.sh` floor raised to 790 executed tests, and each B2b check has a seeded negative in the discrimination map. When `.eval-cache/` is missing, or evals tests skip for it (about 47 on a fresh clone, plus failing cache-link checks in `git.test.mjs`), `run.sh` prints a note telling you to run `node plugins/ai-flow/evals/tooling/prepare.mjs` first. The prerequisite is documented in the README and `evals/README.md`.

**Re-run of the alpha.2 gate with nested capture.** Setup: `8029d9b`, sonnet, Claude Code 2.1.309, 2026-10-23, 5 cases x 3 runs, compared with `v3.4.0-sonnet.json` (2.1.302; patch-only difference, run with `--allow-env-mismatch`). Every run completed: 15/15, no harness errors, no retries, not rate-limited. Nested capture was complete in 15/15 runs (max depth 2 on a-c; no debugger was launched). Cost: $16.27 for the suite, plus $0.13 for the SessionStart measurement, about $0.03 for three canary runs, and $1.41 for the Batch 0 tracer. The first canary attempt failed: haiku's outer agent did not launch the middle agent, so only depth 1 was found. A manual re-run and the gate's own canary then passed at depths 1-3, which shows the canary can be flaky (it now retries once). The result was promoted as `baselines/v4.0.0-alpha.2-sonnet.json` and then re-promoted from a $0 regrade with the fixed graders (see below). The table shows the regraded values.

| Case | Outcome | TDD (score / ratio) | Phase order | Artifacts | Tokens | Wall time (s) | W5 run_error |
|---|---|---|---|---|---|---|---|
| a bugfix | 1.0 (1.0) | 0.33 / 0.67 (1.0 / 1.0) | 0.33 (0) | 0.92 (1.0) | 2.15M (1.96M) | 581 (478) | 3 nested_mock_accounting |
| b small feature | 1.0 (1.0) | 0.67 / 0.83 (1.0 / 1.0) | 1.0 (0) | 1.0 (1.0) | 2.03M (2.03M) | 470 (467) | 3 nested_mock_accounting |
| c medium feature | 0.67 (1.0) | 1.0 / 1.0 (0.5 / 0.875) | 1.0 (0) | 1.0 (1.0) | 2.28M (2.26M) | 590 (686) | 3 nested_mock_accounting (live: 1 + 2 unexplained, see below) |
| d apply (seeded) | 1.0 (1.0) | 0.33 / 0.56 (1.0 / 1.0) | 1.0 (1.0) | n/a | 0.43M (0.31M) | 45 (40) | none |
| e propose+plan (seeded) | 1.0 (1.0) | n/a | 1.0 (1.0) | 1.0 (1.0) | 0.88M (0.69M) | 263 (186) | none |

Baseline values in parentheses. The v3.4.0 TDD values for a-c come from its non-delegated runs, so they are not like-for-like with these grades.

- **TDD in delegated runs is now visible.** It was n/a in the first alpha.2 gate. Every a-c run launches the implementer twice. The first instance was test-first with red before green in 9/9 runs; the second in 6/9. The three failures (a-0, a-1, b-2) are the second instance writing a test and then the implementation with no failing run in between, or editing first. On d (one implementer, several tasks) 1/3 runs passed: the later task in the same instance skipped red. This supports the hypothesis that red is skipped on later batches and tasks. In the live grade, a-0's second instance was blamed for editing `src/slugify.js.bak`, a backup left by a `sed -i.bak` mutation check. The regraded reason is that no test failed between its test write and `src/slugify.js`, so the result stays 6/9.
- **Compare reports 23 regressions after the regrade (24 live).** None of them are outcome regressions. The quality rows are a `tdd_score` and d `tdd_score`/`tdd_ratio` (a `tdd_ratio` went from 0.61 to 0.67 and is no longer flagged). They are measurement changes: a's baseline grade came from non-delegated runs, and d dropped from 1.0. The other rows are informational token, cost and time rows. On d, per-run tokens were 308k, 548k and 445k, so the 548k run drives the mean above one sd. Main-thread and spec/plan token rises on e add to this. Phase order improved on b and c, because the orchestrator chain is now graded (D5) and repeated gate markers are counted once.
- **c-0 outcome failed.** The acceptance suite failed (3/7 passed; visible tests 43/55). This is a real case failure, not a harness error or a W5 artifact, and B4 verify should examine it.
- **W5 run-errors.** The live gate classified c-0 and c-2 as `unexplained` (36 reported / 35 found, and 44 / 43). The cause is that the CLI records a mock input over 16,384 chars as a truncated string ending `…[truncated]`. This was fixed after the promotion (`fix(evals): W5 matches a mock input the CLI recorded truncated`): a $0 regrade of the same results dir now classifies all 9 W5 runs as `nested_mock_accounting`, and c-0/c-2 `failure_reason` moves from `run-error` to null.
- **Self-delegation** is 0 in all 15 runs, and subagent questions and read-only-agent writes are 0 everywhere.
- **SessionStart** is measured at `8029d9b` as 2,887 input-delta tokens (hook exit 0, inside the B2 band [2360, 3295]).
- **Determinism.** A $0 regrade of the gate results dir with the gate's evals (`0e99981`) reproduces every graded field and the per-case summary exactly.
- **Regrade and re-promotion.** After the promotion, the gate results were regraded at $0 with the W5 truncated-input fix and the backup-file fix, then re-promoted from the regrade dir. Guards: label vs `plugin.json` at `8029d9b`, behavior hash, 15/15 complete capture, and `session_start.measured`. The baseline records `meta.regraded_at`, `regrade_reason` and `regraded_from: b2b-alpha2-gate`. Per-run changes: a-0 TDD ratio 0.33 to 0.50 (still fail), and c-0 and c-2 W5 `unexplained` to `nested_mock_accounting`. Every other graded field is unchanged. `aggregate-result.json` and `nested-index.jsonl` in `raw/` are unchanged, and only `metrics.jsonl` moved. A second $0 regrade, after the `sed`/`perl` in-place fix, changed no per-run or per-case grade. The four in-place edits it newly detects (a-0 `sed -i.b` and `sed -i.bak`, a-2 `sed -i.orig`, a-1 `perl -i`) are mutation checks or re-edits of files that the same implementer instance had already written. The re-promoted baseline differs only in `meta.regraded_at` and `regrade_reason`, and `raw/` is unchanged.

## [4.0.0-alpha.1] - unreleased

First pre-release of the 4.0.0 line. It adds an eval suite only: no changes to agents, skills, commands or hooks, so the plugin behaves exactly like 3.4.0.

### Added
- **Eval suite** (`plugins/ai-flow/evals/`): 5 cases (3 end-to-end, 2 per-phase with seeded artifacts) run through `claude plugin eval` and graded offline from traces and workspaces: hidden acceptance tests, TDD adherence, phase order and gates, artifact completeness, subagent questions, read-only agent writes, tokens per phase, cost and wall time.
- **Runner** `plugins/ai-flow/evals/run.sh` with subsets (`--case`, `--tag smoke`), `--gate`, `--compare`, `--promote`, `--dry-run`, harness-error retries and a full preflight. No cost cap by default; `--max-cost-usd` is an optional pass-through. Rate-limited runs stop the runner.
- **compare** (regression = worse than 1 baseline stdev, at least 0.34 for rate metrics) and **promote** (per-model baselines `v3.4.0-sonnet.json` / `v3.4.0-opus.json`; refuses incomplete data with exit 7).
- **SessionStart measurement** (`measure-session-start.mjs`): as-shipped vs intended hook cost on temp plugin copies.
- Offline self-tests: `bash plugins/ai-flow/tests/test_evals_tooling.sh`.

### Found
- **The 3.x SessionStart hook never runs on Unix.** `hooks/run-hook.cmd` is committed as mode 0644, so Claude Code gets exit 126 (Permission denied) and the bootstrap injection is 0 tokens (intended cost measured on sonnet: about 2.8k hook tokens, 2,777 and 2,865 in two measurements; always-on plugin cost about 1.9k). The evals record this as-shipped value next to the intended cost. The fix is deferred to a later 4.0.0 sub-change so the baseline measures 3.4.0 as shipped.
- **Delegated orchestration on Claude Code 2.1.302.** In 4 of 9 end-to-end baseline runs the main thread handed the whole flow to the `ai-flow:orchestrator` agent, which launched the phase agents as nested subagents. Nested subagents are not in the trace, so TDD, artifact and tool-use grades for those runs are recorded as n/a (not observable), and phase order is graded on the orchestrator's own launches.
- **No end-to-end run passes the phase/gate check.** Runs that keep the orchestrator on the main thread never print the tracer gate, and delegated runs print no gate markers before launching the next phase (phase order 0/9 on cases a-c; 6/6 on the per-phase cases d and e).
- Agents often edit files with Bash (heredocs, `sed -i`, scripts) rather than Write/Edit; the TDD grader counts those writes.

### Baseline
`plugins/ai-flow/evals/baselines/v3.4.0-sonnet.json` (plugin files of tag v3.4.0, sonnet, Claude Code 2.1.302, 2026-10-18): 15/15 runs without harness errors, n=3 per case, outcome pass rate 1.0 on every case, notional cost $15.61 for the suite (subscription; no cost cap). Mean ± sd per case:

| Case | Tokens | Cost (USD) | Wall time (s) | TDD pass (applicable runs) | Phase order | Artifacts |
|---|---|---|---|---|---|---|
| a bugfix | 1.96M ± 0.27M | 1.35 ± 0.12 | 478 ± 41 | 1.0 (2/3) | 0 | 1.0 (2/3) |
| b small feature | 2.03M ± 0.36M | 1.39 ± 0.23 | 467 ± 56 | 1.0 (1/3) | 0 | 1.0 (1/3) |
| c medium feature | 2.26M ± 0.39M | 1.71 ± 0.25 | 686 ± 84 | 0.5, ratio 0.875 (2/3) | 0 | 1.0 (2/3) |
| d apply (seeded) | 0.31M ± 0.04M | 0.17 ± 0.01 | 40 ± 3 | 1.0 | 1.0 | n/a |
| e propose+plan (seeded) | 0.69M ± 0.06M | 0.58 ± 0.02 | 186 ± 14 | n/a | 1.0 | 1.0 |

Subagent AskUserQuestion attempts and read-only-agent writes were 0 in every observable run. Seven-day subscription utilization went from 0.89 to 0.93 over the suite.

### Requirements (evals only)
- Node 26 from nvm (`nvm install 26`), Claude Code >= 2.1.301, git >= 2.31, and a one-time `node plugins/ai-flow/evals/tooling/prepare.mjs`.

### Notes
- `plugin.json` and the marketplace entry are both 4.0.0-alpha.1 on the `v4/*` branch. Alphas live on that branch and are not merged; `main` stays on 3.4.0 until 4.0.0. (A marketplace entry that disagrees with plugin.json is ignored at install time, and `claude plugin tag` refuses it, so the versions are kept in sync.)

## [3.4.0] - 2026-04-14

### Added
- **Auto-verify enforcement** — orchestrator auto-launches `/flow-verify` after final apply batch; verification is no longer skippable
- **DAG state updates** — orchestrator saves state to engram after every phase transition, enabling reliable `flow-continue` recovery
- **Batch scoping** in implementer agent — agents now execute only the specified batch instead of the full plan
- **Proposal approval guard** in specifier — blocks spec creation if proposal is still draft/pending
- **Self-review step** in implementer — two-stage spec compliance + code quality check before each commit
- **Rework protocol** in orchestrator — concrete steps for handling verification failures at the rework gate
- **Test discovery** in TDD protocol — agents auto-detect test runner from project config before first RED step
- **AskUserQuestion fallback** — explorer and proposer degrade to text-based Q&A when superpowers unavailable

> Correction (4.0.0-alpha.2): the fallback triggers when the `AskUserQuestion` tool is unavailable. It has nothing to do with superpowers, which does not provide that tool.
- **"No state found" handling** in `flow-continue` — reconstructs state from individual artifacts or suggests `/flow-new`
- **Standalone debugger fallback** — uses `flow/standalone/debug/` topic key when invoked outside an active flow
- **Exploration check in `flow-ff`** — auto-launches explorer if exploration artifact is missing before proposing
- **Spec-missing flag** in designer — marks design as "produced without spec" during parallel execution so planner can cross-validate
- **OpenSpace MCP integration** (optional) — `search_skills` guidance added to flow-explore, flow-apply, and flow-debug skill files

### Changed
- Initializer agent description corrected — no longer claims "read-only" (it creates `.ai-flow.json`)
- `unified-ai-dev-flow.md` — removed phantom "Reviewer sub-agent" reference from plan phase
- Version bumped to 3.4.0

> Correction (4.0.0-alpha.2): only the initializer's frontmatter description was fixed. The README agents table and the orchestrator's agents table still labelled the initializer "Read-only" until 4.0.0-alpha.2.

> Correction (4.0.0-alpha.2): the reviewer sub-agent references were not removed. `unified-ai-dev-flow.md` still described a plan "review loop with a reviewer sub-agent" and "Reviewer sub-agents" in the apply phase; both were fixed when the document was archived in 4.0.0-alpha.2.

> Correction (4.0.0-alpha.2): the marketplace entry (`.claude-plugin/marketplace.json`) still said 3.3.0 at the v3.4.0 tag; only `plugin.json` was bumped.

### Removed
- **Linear sync integration** — removed `linear-sync` agent, all Linear references from orchestrator, commands, initializer, README, and CHANGELOG. Linear was optional (default off) and unused.

## [3.3.0] - 2026-03-24

No git tag exists for this release (commit b9c5697).

### Added
- **SessionStart hook** with bootstrapper injection and peer dependency detection (engram, superpowers)
- **`using-ai-flow` bootstrapper skill** — single entry point with instruction priority, flow commands, dependency graph, auto-invoke rules
- **Cross-platform `run-hook.cmd`** wrapper for Unix and Windows (Git Bash) environments
- **Iterative discovery loop** in explorer agent — hybrid approach: structured AskUserQuestion first round, then up to 3 free-form refinement rounds with readiness gate
- **Brainstorm artifact** (`flow/{change-name}/brainstorm`) as separate explorer output, optional proposer input
- **Skill creation detection** in orchestrator — suggests `skill-creator` when reusable patterns found
- **Engram `none` fallback mode** in persistence contract — inline-only artifacts when engram unavailable
- **Skill-sync system** (`skill-sync` skill + `sync.sh`) — auto-generates agent rules from skill metadata frontmatter
- **Metadata frontmatter** (`scope`, `auto_invoke`) on all 12 skill SKILL.md files
- **Conditional superpowers references** ("Ecosystem Enhancement" appendix) in 5 agents: explorer, implementer, debugger, verifier, orchestrator
- **Identity inheritance** from project's AGENTS.md in orchestrator
- **Git worktree suggestion** for apply phases in orchestrator

### Changed
- Explorer agent now produces brainstorm artifact alongside exploration artifact
- Proposer agent reads brainstorm artifact as optional enrichment input
- Orchestrator tracks brainstorm in artifact table and passes it to proposer
- All 9 agent files include engram fallback notes for graceful degradation

> Correction (4.0.0-alpha.2): 10 of the 12 agents at the time carried the note; the initializer and linear-sync did not. All 11 current agents point to `skills/_shared/engram-fallback.md` since 4.0.0-alpha.2.
- Engram convention updated with brainstorm artifact type
- Version bumped to 3.3.0

## [3.2.0] - 2026-03-23

### Added
- **Connected Pairs registry** in the planner: tasks that introduce a new layer connection get a tracer sub-step (a thin connectivity proof) before the behaviour sub-step.
- The implementer runs each sub-step as its own TDD cycle; `flow-plan` and `unified-ai-dev-flow.md` describe the registry.

### Notes
- `plugin.json` only; the marketplace entry stayed at 3.0.3.

## [3.1.0] - 2026-03-23

### Added
- **Interactive `AskUserQuestion`** in the explorer and proposer: structured, selectable questions to gather requirements and validate scope before working. `flow-explore`, `flow-propose`, `flow-new` and `flow-ff` updated to match.

### Notes
- `plugin.json` only; the marketplace entry stayed at 3.0.3.

## [3.0.4] - 2026-03-13

### Removed
- The Linear-sync `Stop` hook (`hooks/hooks.json` is now empty).

### Notes
- No git tag. `plugin.json` only; the marketplace entry stayed at 3.0.3.

## [3.0.3] - 2026-03-12

### Changed
- The Linear-sync `Stop` hook became a command hook: exit 2 blocks with the message on stderr, `stop_hook_active` prevents loops, and a `.ai-flow-sync-needed` sentinel (set by the orchestrator, cleared by linear-sync) tracks pending syncs.

### Notes
- No git tag.

## [3.0.2] - 2026-03-12

### Changed
- The `Stop` prompt hook uses natural language instead of explicit JSON (works around anthropics/claude-code#11947) and pins the hook model to sonnet.

### Removed
- The bundled engram MCP server: `.mcp.json` is empty and persistence comes from the separate engram plugin (`plugin:engram:engram`).

### Notes
- No git tag.

## [3.0.1] - 2026-03-12

### Fixed
- The `Stop` prompt hook returns `{ok, reason}` as the hooks spec requires, instead of `{message}`.

### Notes
- No git tag.

## [3.0.0] - 2026-03-12

### Added
- User-invokable commands: `flow-new`, `flow-ff`, `flow-continue` in `commands/`
- `.mcp.json` bundling engram MCP server config (removed in 3.0.2)
- `CHANGELOG.md`

### Changed
- Skills thinned to delegation wrappers — agents are now the source of truth for phase protocols
- `initializer` agent now creates `.ai-flow.json` during project bootstrap
- All URLs updated from `lileiva/ai-flow-proposal` to `lileiva/ai-flow`
- Version bumped to 3.0.0

### Removed
- `settings.json` auto-activation of orchestrator agent (now opt-in via `/agents`)

## [2.0.0] - 2026-03-12

### Added
- 10 specialized agents: initializer, explorer, proposer, specifier, designer, planner, implementer, verifier, archivist, debugger
- Orchestrator dispatches by agent name with scoped tool access

## [1.0.0] - 2026-03-12

### Added
- Initial Claude Code plugin with marketplace
- 10 flow skills (init, explore, propose, spec, design, plan, apply, verify, archive, debug)
- Orchestrator agent with DAG dependency graph and human review gates
- Shared protocols: engram convention, persistence contract, TDD protocol
