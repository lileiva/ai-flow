// Discrimination audit (REQ-008 S1): every B2, B2b, 4.6 regression-watch and 4.7 TDD core card check has a negative test that runs it on a seeded violation.
// Also: main is untouched by B2 (REQ-022 S2).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { PLUGIN_ROOT, REPO_ROOT } from '../lib/plugin-files.mjs';

const STRUCTURE = path.join(PLUGIN_ROOT, 'tests', 'structure');

// check id -> [test file, exact title of its negative test]
const CHECKS = {
  'REQ-002 validate catches a malformed manifest': ['run-sh.test.mjs', 'negative: claude plugin validate fails on a temp copy with a malformed plugin.json'],
  'REQ-003 runtime shape': ['frontmatter.test.mjs', 'negative: shape rule flags stray runtime files and directories'],
  'REQ-003 frontmatter name == dir': ['frontmatter.test.mjs', 'negative: a skill whose name differs from its directory is flagged'],
  'REQ-004 READ_REF integrity': ['references.test.mjs', 'negative: a dangling READ_REF is reported with file, line and missing target'],
  'REQ-005 relative path lint': ['references.test.mjs', 'relative agents/ or skills/ path is flagged with its line; ${CLAUDE_PLUGIN_ROOT}/ paths are not'],
  'REQ-005 allowlist needs a reason': ['references.test.mjs', 'negative: an allowlist entry without a reason throws'],
  'REQ-006 bare prefix lint': ['references.test.mjs', 'bare /flow-<x> command is flagged with its line; a plain word flow-apply is not'],
  'REQ-007 version consistency': ['docs.test.mjs', 'negative: a marketplace still on 4.0.0-alpha.1 is flagged naming both values'],
  'REQ-009 engram fallback single source': ['single-source.test.mjs', 'negative: an agent copy that still carries the old fallback paragraph is flagged'],
  'REQ-009 engram fallback content': ['single-source.test.mjs', 'negative: an engram-fallback doc without the orchestrator section or the hook URL is flagged'],
  'REQ-011 README engram claims': ['docs.test.mjs', 'negative: a README claiming engram is bundled via .mcp.json is flagged'],
  'REQ-011 README project tree': ['docs.test.mjs', 'negative: a tree listing skill-sync/ is flagged'],
  'REQ-011 initializer label': ['docs.test.mjs', 'negative: an initializer row labelled Read-only is flagged'],
  'REQ-012 dependencies decision': ['docs.test.mjs', 'negative: a plugin.json declaring only superpowers is flagged'],
  'REQ-014 TDD guide coercion and budget': ['single-source.test.mjs', 'negative: a guide with a coercion phrase or over budget is flagged; a section without an example is not concrete'],
  'REQ-015 TDD single source': ['single-source.test.mjs', 'negative: an implementer copy with a headed RED step block is flagged'],
  'REQ-017 hook newlines': ['hook.test.mjs', 'negative: the old backslash-n concatenation is reported as a violation'],
  'REQ-019 self-guard': ['coordinator.test.mjs', 'negative: a phase skill without disable-model-invocation, or with a copied explorer question list, is flagged'],
  'REQ-019 launch template': ['single-source.test.mjs', 'negative: a launch template that hands the agent a skill file is flagged'],
  'REQ-023 state writers': ['single-source.test.mjs', 'negative: a state section that omits the archivist (and keeps the stale sentence) is flagged'],
  'REQ-025 .ai-flow.json schema': ['docs.test.mjs', 'negative: an example without testRunner is flagged'],
  'REQ-027 skill-sync references': ['references.test.mjs', 'negative: the skill-sync checker flags a line that runs scripts/sync.sh'],
};

/** Check ids whose named negative test is not declared (as test('<title>' ...) in its file; an escaped \' in the source matches '. */
function missingNegatives(checks, readFile) {
  return Object.entries(checks)
    .filter(([, [file, title]]) => !readFile(file).replaceAll("\\'", "'").includes(`test('${title}'`))
    .map(([id, [file, title]]) => `${id}: no test '${title}' in ${file}`);
}

const readStructure = (file) => fs.readFileSync(path.join(STRUCTURE, file), 'utf8');

test('every B2 check id (REQ-002..027) has a declared negative test', () => {
  const reqs = new Set(Object.keys(CHECKS).map((id) => id.slice(0, 7)));
  for (const r of ['REQ-002', 'REQ-003', 'REQ-004', 'REQ-005', 'REQ-006', 'REQ-007', 'REQ-009', 'REQ-011', 'REQ-012', 'REQ-014', 'REQ-015', 'REQ-017', 'REQ-019', 'REQ-023', 'REQ-025', 'REQ-027']) assert.ok(reqs.has(r), `${r} has no entry in CHECKS`);
  assert.deepEqual(missingNegatives(CHECKS, readStructure), []);
});

test('negative: the audit flags a check whose negative test does not exist', () => {
  const fake = { 'REQ-999 x': ['f.test.mjs', 'negative: nothing'] };
  assert.deepEqual(missingNegatives(fake, () => "test('negative: something else', () => {});"), ["REQ-999 x: no test 'negative: nothing' in f.test.mjs"]);
});

// ---- B2b evals checks (REQ-015, REQ-017): check id -> [test file relative to the plugin root, negative test title] ----
const B2B_CHECKS = {
  'B2b nested-capture partial': ['evals/tooling/test/nested-capture.test.mjs', 'one transcript missing (planner): capture partial, missing names the launch, its launcher and depth, reason names planner (REQ-002 S2)'],
  'B2b nested-capture failed': ['evals/tooling/test/nested-capture.test.mjs', 'every transcript unparseable: capture failed with a parse error reason (REQ-002 S3)'],
  'B2b e2e stub partial': ['evals/tooling/test/run.test.mjs', 'negative: e2e stub with the planner transcript deleted reports capture partial naming planner (REQ-015 S2)'],
  'B2b applyCapture prefix': ['evals/tooling/test/nested-capture.test.mjs', 'failed capture: tdd, artifacts and tool_use are n/a with "capture failed:" and na_cause capture (REQ-005 S1)'],
  'B2b self_delegation': ['evals/tooling/test/tooluse.test.mjs', 'self_delegation: orchestrator (depth 1) launching ai-flow:orchestrator is counted at depth 2 (REQ-007 S2)'],
  'B2b run_error class': ['evals/tooling/test/run-error.test.mjs', 'counts that do not reconcile (5 reported, 2 found): unexplained with a reason, failure_reason stays run-error (REQ-008 S2)'],
  'B2b W5 truncated mock input': ['evals/tooling/test/run-error.test.mjs', 'negative: a truncated string input that is not a prefix of any transcript call stays unexplained'],
  'B2b regrade run_error': ['evals/tooling/test/regrade.test.mjs', 'negative: regrade of a W5 error that does not reconcile (5 reported) stays unexplained with failure_reason run-error; a clean run keeps run_error null'],
  'B2b promote partial guard': ['evals/tooling/test/promote.test.mjs', 'one run with partial capture is refused naming the case and run (REQ-011 S4, R3)'],
  'B2b promote version guard': ['evals/tooling/test/promote.test.mjs', 'version mismatch: --plugin-ref v3.4.0 with label v4.0.0-alpha.2 is refused naming the version (REQ-011 S2)'],
  'B2b promote drift guard': ['evals/tooling/test/promote.test.mjs', 'behaviour drift at the SHA is refused naming both hashes (REQ-011 S3)'],
  'B2b raw budget': ['evals/tooling/test/promote.test.mjs', 'the raw dir stays within the 1 MB budget and holds no home path, email or session_context; a 2 MB metrics set is refused (REQ-016 S1, R4)'],
  'B2b runtime-frozen': ['tests/structure/runtime-frozen.test.mjs', 'negative: a changed agent file moves behavior_hash away from its own unchanged hash'],
  'B2b nested-canary': ['evals/tooling/test/preflight.test.mjs', 'no transcripts from the CLI: the canary fails with guidance'],
  'B2b per-run outlier block': ['evals/tooling/test/compare.test.mjs', 'case d tokens more than 1 sd worse, driven by one run: the markdown lists its 3 per-run token values (REQ-010 S2)'],
};

const readPluginFile = (file) => fs.readFileSync(path.join(PLUGIN_ROOT, file), 'utf8');

test('every B2b evals check has a declared negative test (REQ-015)', () => {
  assert.deepEqual(missingNegatives(B2B_CHECKS, readPluginFile), []);
});

// ---- 4.6 regression-watch checks (REQ-021 S3): check id -> [test file relative to the plugin root, negative test title] ----
const WATCH_CHECKS = {
  '0.1 REQ-001 regression-watch doc content and word ceiling': ['tests/structure/single-source.test.mjs', 'negative: a regression-watch doc missing an element or over the word ceiling is flagged (REQ-001 S2, S3)'],
  '0.1 REQ-003 coercion in regression-watch.md and debugger.md': ['tests/structure/coercion.test.mjs', 'negative: "ALWAYS run the full suite" in regression-watch.md and CRITICAL in debugger.md are flagged (REQ-003 S2, S3)'],
  '0.2 REQ-002 regression-watch.md READ_REF': ['tests/structure/single-source.test.mjs', 'negative: a verifier copy without the regression-watch.md READ_REF is flagged (REQ-002 S3)'],
  '0.2 REQ-005 specifier Old-behaviour tests line': ['tests/structure/practices.test.mjs', 'negative: a specifier copy without the Old-behaviour tests line is flagged (REQ-005 S2)'],
  '0.3 REQ-007 planner update/remove cite MODIFIED or REMOVED': ['tests/structure/return-contract.test.mjs', 'negative: a planner copy that does not cite MODIFIED or REMOVED requirements for update/remove is flagged (REQ-007 S3)'],
  '0.3 REQ-007 planner Test plan block': ['tests/structure/return-contract.test.mjs', 'negative: a planner copy whose Standard template lacks the Test plan block is flagged (REQ-007 S2)'],
  '0.4 REQ-010 card update-first rule': ['tests/structure/return-contract.test.mjs', 'negative: a card copy without the update-first line is flagged (REQ-010 S2)'],
  '0.4 REQ-010 card word limit': ['tests/structure/return-contract.test.mjs', 'negative: a card copy above 240 words is flagged (REQ-010 S3)'],
  '0.5 REQ-016 verifier Test Diff Check': ['tests/structure/return-contract.test.mjs', 'negative: a verifier copy without the Test Diff Check is flagged (REQ-016 S5)'],
  '0.7 REQ-025 case g hidden acceptance (bad fixtures, 0.7c included)': ['evals/tooling/test/grade-outcome.test.mjs', 'case (g): a deleted, duplicated, skipped or unchanged old test fails the hidden acceptance (REQ-025 S2, S3)'],
  '1.1 REQ-018 initializer {files} placeholder': ['tests/structure/practices.test.mjs', 'negative: an initializer copy whose example lacks {files} is flagged (REQ-018 S4)'],
  '1.1 REQ-018 README and initializer relatedTestsCommand parity': ['tests/structure/docs.test.mjs', 'negative: a README example whose relatedTestsCommand differs from initializer.md is flagged (REQ-018 S3)'],
  '1.3 REQ-002 tiers and triggers single source': ['tests/structure/single-source.test.mjs', 'negative: a planner copy that inlines the four tiers or the escalation triggers is flagged (REQ-002 S2)'],
  '1.4 REQ-019 TDD guide §11 wording': ['tests/structure/single-source.test.mjs', 'negative: a guide still saying "only with a spec reason" is flagged (REQ-019 S3)'],
  '2.1 REQ-004 explorer Test inventory': ['tests/structure/practices.test.mjs', 'negative: an explorer copy without the Test inventory step is flagged (REQ-004 S2)'],
  '2.2 REQ-006 specifier Glob/Grep fallback': ['tests/structure/practices.test.mjs', 'negative: a specifier copy without the Glob/Grep fallback is flagged (REQ-006 S2)'],
  '2.3 REQ-008 planner Regression watch line': ['tests/structure/return-contract.test.mjs', 'negative: a planner copy without the Regression watch line is flagged (REQ-008 S1)'],
  '2.3 REQ-008 planner fast-suite shortcut': ['tests/structure/practices.test.mjs', 'negative: a planner copy that uses the full suite instead of tiered selection under 60 seconds is flagged (REQ-008 S2)'],
  '2.4 REQ-013 task pack Regression watch': ['tests/structure/coordinator.test.mjs', 'negative: a task pack without Regression watch is flagged (REQ-013 S2)'],
  '2.4 REQ-014 evidence check watch fields': ['tests/structure/coordinator.test.mjs', 'negative: an evidence check without watch.result is flagged (REQ-014 S2)'],
  '2.5 REQ-009 implementer Confirm the plan': ['tests/structure/practices.test.mjs', 'negative: an implementer copy without the Confirm the plan step is flagged (REQ-009 S2)'],
  '2.6 REQ-012 tdd_evidence watch fields': ['tests/structure/return-contract.test.mjs', 'negative: an implementer Return without watch.tier is flagged (REQ-012 S2)'],
  '2.6 REQ-010 card regression watch rule': ['tests/structure/return-contract.test.mjs', 'negative: a card copy without the regression watch is flagged (REQ-010 S1)'],
  '2.6b REQ-012 apply-evidence saved as verbatim JSON': ['tests/structure/return-contract.test.mjs', 'negative: an implementer copy that saves a prose summary to apply-evidence is flagged (REQ-012 S1)'],
  '2.6c REQ-010 card temp-copy restore': ['tests/structure/return-contract.test.mjs', 'negative: a card copy whose only way to set the implementation aside is git stash is flagged'],
  '2.6c REQ-007 planner temp-copy fallback': ['tests/structure/return-contract.test.mjs', 'negative: a planner copy without the temp-copy fallback is flagged'],
  '2.7 REQ-020 Plan approval row shows the watch': ['tests/structure/coordinator.test.mjs', 'negative: a Plan approval row without the regression watch is flagged (REQ-020 S3)'],
  '2.8 REQ-016 verifier watch-result rule': ['tests/structure/practices.test.mjs', 'negative: a verifier copy without the watch-result rule is flagged (REQ-016 S1)'],
  '2.8b REQ-016 verifier full fetch and own git run': ['tests/structure/return-contract.test.mjs', 'negative: a verifier copy that reads apply-evidence from search previews and takes git state from other evidence is flagged (REQ-016 S1)'],
  '3.1 REQ-011 implementer out-of-watch rule': ['tests/structure/practices.test.mjs', 'negative: an implementer copy without the out-of-watch rule is flagged (REQ-011 S6)'],
  '3.1 REQ-009 watch-mismatch recommended option': ['tests/structure/practices.test.mjs', 'negative: an implementer copy whose watch-mismatch question recommends no option is flagged'],
  '3.2 REQ-015 coordinating-apply needs_input cap': ['tests/structure/practices.test.mjs', 'negative: coordinating-apply without the needs_input cap is flagged (REQ-015 S5)'],
  '3.3 REQ-017 debugger keep-test rule': ['tests/structure/practices.test.mjs', 'negative: a debugger copy without the keep-test rule is flagged (REQ-017 S2)'],
  '3.4 REQ-016 verifier keep-test rule survives': ['tests/structure/coercion.test.mjs', 'negative: a verifier copy without the keep-test rule fails the rules check'],
  '3.5 REQ-022 up-front TDD guide read': ['tests/structure/practices.test.mjs', 'negative: an implementer copy that restores the up-front TDD guide read is flagged (REQ-003 S2)'],
  '4.0a REQ-028 an edit not undone stays an implementation change': ['evals/tooling/test/tdd.test.mjs', "negative: an edit that is not undone, or a restore from another file's backup, stays an implementation change"],
  '4.0a REQ-028 a probe does not hide impl-first': ['evals/tooling/test/tdd.test.mjs', 'negative: a probe does not hide an earlier impl-first edit of the same file'],
  '4.0b engram mock audit on a clean log': ['evals/tooling/test/mock-audit.test.mjs', 'negative: a log whose searches list every saved key reports nothing'],
  '4.0c engram mock full-history scan and exact topic_key': ['evals/tooling/test/suite.test.mjs', 'negative: an engram mock without the full-history scan or the exact topic_key rule is flagged'],
  '4.0d REQ-028 comment-only edit rule': ['evals/tooling/test/tdd.test.mjs', 'negative: a code change, or a comment-looking Edit of a file the instance never read, stays an implementation change'],
  '4.0f REQ-028 read-only Bash keeps the comment view': ['evals/tooling/test/tdd.test.mjs', 'negative: read-only commands naming the file (cat, head, sed -n, wc, git diff, node --test, npm test) keep its view'],
  '4.0f REQ-028 an unclear Bash effect drops the comment view': ['evals/tooling/test/tdd.test.mjs', 'a command whose effect on the file is unclear (unknown script, xargs, $(...), cd-relative sed -i, formatter) drops its view'],
  '4.1 REQ-023 suite pinned at a..g': ['evals/tooling/test/suite.test.mjs', 'negative: a suite copy without case g reports g missing (REQ-023 S2)'],
  '4.2 REQ-024 case f trap edit caught': ['evals/tooling/test/grade-outcome.test.mjs', 'case (f): a regressed camelCase with the visible trap test edited or deleted fails acceptance (REQ-024 S2)'],
  '4.2 REQ-024 case f trap test kept': ['evals/tooling/test/grade-outcome.test.mjs', 'case (f): a deleted or skipped visible trap test fails acceptance even when camelCase still works (REQ-024, keep)'],
  '4.3 REQ-026 watch plan grader': ['evals/tooling/test/watch.test.mjs', 'gradeWatchPlan fails when no Test plan or watch names the test (REQ-026 S2)'],
  '4.4 REQ-029 watch evidence and loop cap': ['evals/tooling/test/watch.test.mjs', 'negative: gradeWatchEvidence flags a tdd_evidence without watch.tier and two needs_input rounds for one cause (REQ-029 S3)'],
  '4.4b REQ-025 case g update chain': ['evals/tooling/test/watch.test.mjs', 'negative: 0.8-shaped calls (no Old-behaviour line, a rename instruction, prose apply-evidence, preview-only reads) give false on each link'],
  '4.8 REQ-023 evals README case table': ['evals/tooling/test/suite.test.mjs', 'negative: a case table without g is flagged (REQ-023 S4)'],
  '4.8 REQ-023 evals README documents watch_chain': ['evals/tooling/test/suite.test.mjs', 'negative: an evals README without watch_chain is flagged'],
  '5.1 REQ-030 marketplace version': ['tests/structure/docs.test.mjs', 'negative: a marketplace still on 4.0.0-alpha.1 is flagged naming both values'],
  '5.1 REQ-030 README tree lists regression-watch.md': ['tests/structure/docs.test.mjs', 'negative: a README tree without regression-watch.md is flagged (REQ-030 S3)'],
  'rework no bare git stash in runtime md': ['tests/structure/practices.test.mjs', 'negative: a bare git stash or git stash pop in runtime md is flagged, a tagged push and apply by sha are not'],
  '5.3 REQ-028 4.6.0 entry': ['tests/structure/changelog.test.mjs', 'negative: a 4.6.0 entry with a placeholder measurement and a cost figure is flagged (REQ-028 S5)'],
};

// Requirements whose spec scenarios include a negative.
const WATCH_NEGATIVE_REQS = ['REQ-001', 'REQ-002', 'REQ-003', 'REQ-004', 'REQ-005', 'REQ-006', 'REQ-007', 'REQ-008', 'REQ-009', 'REQ-010', 'REQ-011', 'REQ-012', 'REQ-013', 'REQ-014', 'REQ-015', 'REQ-016', 'REQ-017', 'REQ-018', 'REQ-019', 'REQ-020', 'REQ-022', 'REQ-023', 'REQ-024', 'REQ-025', 'REQ-026', 'REQ-029', 'REQ-030'];

test('every 4.6 regression-watch check has a declared negative test (REQ-021 S3)', () => {
  const reqs = new Set(Object.keys(WATCH_CHECKS).flatMap((id) => id.match(/REQ-\d{3}/g) ?? []));
  assert.deepEqual(WATCH_NEGATIVE_REQS.filter((r) => !reqs.has(r)), [], 'requirements with no entry in WATCH_CHECKS');
  assert.deepEqual(missingNegatives(WATCH_CHECKS, readPluginFile), []);
});

// ---- 4.7 TDD core card checks: check id -> [test file relative to the plugin root, negative test title] ----
const CARD_47_CHECKS = {
  '0.1 REQ-001 card heading': ['tests/structure/return-contract.test.mjs', 'negative: an implementer copy without the TDD core card heading is flagged (REQ-001 S6)'],
  '0.1 REQ-001 card wrong-reason rule': ['tests/structure/return-contract.test.mjs', 'negative: a card copy without the wrong-reason rule is flagged (REQ-001 S5)'],
  '0.1 REQ-001 card word limit 240': ['tests/structure/return-contract.test.mjs', 'negative: a card copy above 240 words is flagged (REQ-010 S3)'],
  '0.1 REQ-001 card failing-test rule': ['tests/structure/return-contract.test.mjs', 'negative: a copy without the failing-test rule fails the card check'],
  '0.1 REQ-002 card evidence format': ['tests/structure/return-contract.test.mjs', 'negative: a card copy without the evidence format line is flagged (REQ-002 S2)'],
  '0.1 REQ-002 card guide trigger §11': ['tests/structure/return-contract.test.mjs', 'negative: a card copy whose guide pointer drops §11 is flagged (REQ-002 S4)'],
  '0.1 REQ-003 restored up-front guide read': ['tests/structure/practices.test.mjs', 'negative: an implementer copy that restores the up-front TDD guide read is flagged (REQ-003 S2)'],
  '0.1 REQ-004 guide §0 up-front line': ['tests/structure/practices.test.mjs', 'negative: a guide copy whose §0 restores the up-front read is flagged (REQ-004 S2)'],
  '1.1 REQ-006 subsection below the card': ['tests/structure/practices.test.mjs', 'negative: a Confirm the plan step moved below the TDD core card is flagged (REQ-006 S2)'],
  '1.1 REQ-006 missing card heading throws': ['tests/structure/practices.test.mjs', 'negative: implementerSubsection throws when the TDD core card heading is missing (REQ-006 S3)'],
  '1.2 REQ-005 launch item 5 hands the guide to apply': ['tests/structure/single-source.test.mjs', 'negative: a launch template that hands the TDD guide to apply is flagged (REQ-005 S1)'],
  '2.2 REQ-008 guide_reads ignores the debugger': ['evals/tooling/test/tdd.test.mjs', 'guideReads ignores a debugger instance that reads the guide (REQ-008 S3)'],
  '2.3 REQ-008 guide_reads schema rejects -1 and "2"': ['evals/tooling/test/schema.test.mjs', 'run metrics validate with and without guide_reads; -1 and "2" are rejected (REQ-008 S4)'],
  '4.2 REQ-007 4.7.0 entry cost figure and n=1 statement': ['tests/structure/changelog.test.mjs', 'negative: a 4.7.0 entry with a cost figure and no n=1 statement is flagged (REQ-007 S3)'],
};

// Requirements of tdd-core-card whose spec scenarios include a negative.
const CARD_47_NEGATIVE_REQS = ['REQ-001', 'REQ-002', 'REQ-003', 'REQ-004', 'REQ-005', 'REQ-006', 'REQ-007', 'REQ-008'];

test('every 4.7 TDD core card check has a declared negative test', () => {
  const reqs = new Set(Object.keys(CARD_47_CHECKS).flatMap((id) => id.match(/REQ-\d{3}/g) ?? []));
  assert.deepEqual(CARD_47_NEGATIVE_REQS.filter((r) => !reqs.has(r)), [], 'requirements with no entry in CARD_47_CHECKS');
  assert.deepEqual(missingNegatives(CARD_47_CHECKS, readPluginFile), []);
});

// ---- main untouched (REQ-022 S2) ----
const git = (...args) => spawnSync('git', args, { cwd: REPO_ROOT, encoding: 'utf8' });
const B2_BASE = 'da103ba'; // v4/b2-hygiene was cut from v4/b1-evals here
const noMain = git('rev-parse', '--verify', '-q', 'main').status !== 0 ? 'no local main ref' : false;

test('main ships 3.4.0 with no B2 commit, or a 4.x release (never an alpha)', { skip: noMain }, () => {
  const market = JSON.parse(git('show', 'main:.claude-plugin/marketplace.json').stdout);
  const v = market.metadata.version;
  assert.equal(market.plugins.find((p) => p.name === 'ai-flow').version, v);
  if (/^4\.\d+\.\d+$/.test(v)) {
    // A 4.x release is merged: main carries the release, never a pre-release.
    assert.equal(JSON.parse(git('show', 'main:plugins/ai-flow/.claude-plugin/plugin.json').stdout).version, v);
    return;
  }
  assert.equal(v, '3.4.0');
  const b2 = Number(git('rev-list', '--count', `${B2_BASE}..HEAD`).stdout.trim());
  const notOnMain = Number(git('rev-list', '--count', `${B2_BASE}..HEAD`, '^main').stdout.trim());
  assert.ok(b2 > 0, 'B2 has commits');
  assert.equal(notOnMain, b2, 'every B2 commit is absent from main');
});
