// Discrimination audit (REQ-008 S1): every B2, B2b, 4.6 regression-watch, 4.7 TDD core card, 4.8 qa-verify, 4.9 structural-lessons and 4.10 trustworthy-verification check has a negative test that runs it on a seeded violation.
// Also: main is untouched by B2 (REQ-022 S2).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { PLUGIN_ROOT, REPO_ROOT } from '../lib/plugin-files.mjs';

const STRUCTURE = path.join(PLUGIN_ROOT, 'tests', 'structure');

// check id -> [test file, exact title of its negative test, optional { supersedes: '<earlier id declaring the same test>' }]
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
  '5.1 REQ-030 marketplace version': ['tests/structure/docs.test.mjs', 'negative: a marketplace still on 4.0.0-alpha.1 is flagged naming both values', { supersedes: 'REQ-007 version consistency' }],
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
  '0.1 REQ-001 card word limit 240': ['tests/structure/return-contract.test.mjs', 'negative: a card copy above 240 words is flagged (REQ-010 S3)', { supersedes: '0.4 REQ-010 card word limit' }],
  '0.1 REQ-001 card failing-test rule': ['tests/structure/return-contract.test.mjs', 'negative: a copy without the failing-test rule fails the card check'],
  '0.1 REQ-002 card evidence format': ['tests/structure/return-contract.test.mjs', 'negative: a card copy without the evidence format line is flagged (REQ-002 S2)'],
  '0.1 REQ-002 card guide trigger §11': ['tests/structure/return-contract.test.mjs', 'negative: a card copy whose guide pointer drops §11 is flagged (REQ-002 S4)'],
  '0.1 REQ-003 restored up-front guide read': ['tests/structure/practices.test.mjs', 'negative: an implementer copy that restores the up-front TDD guide read is flagged (REQ-003 S2)', { supersedes: '3.5 REQ-022 up-front TDD guide read' }],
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

// ---- 4.8 qa-verify checks (REQ-039 S3): check id -> [test file relative to the plugin root, negative test title] ----
const QA_48_CHECKS = {
  'REQ-001 qa-verification map schema elements': ['tests/structure/single-source.test.mjs', 'negative: a qa-verification copy without allowedHosts, mutates or the runtime-criterion marker names each (REQ-001 S2)'],
  'REQ-002 statusCommand exit contract': ['tests/structure/single-source.test.mjs', 'negative: a qa-verification copy where exit 2 means failed is flagged (REQ-002 S2)'],
  'REQ-003 no prod-isolation guarantee in qa-verification': ['tests/structure/single-source.test.mjs', 'negative: a qa-verification copy claiming the plugin guarantees prod is never reached is flagged (REQ-003 S3)'],
  'REQ-003 redaction list': ['tests/structure/single-source.test.mjs', 'negative: a redaction list without Set-Cookie or the JWT pattern names the missing item (REQ-003 S4)'],
  'qa-verification word budget': ['tests/structure/single-source.test.mjs', 'negative: a qa-verification copy over the word budget is flagged'],
  'REQ-004 statusCommand table single source': ['tests/structure/single-source.test.mjs', 'negative: a qa-verifier copy that inlines the statusCommand 0/1/2 table is flagged (REQ-004 S2)'],
  'REQ-005 coercion in qa-verifier.md': ['tests/structure/coercion.test.mjs', 'negative: "NEVER touch prod" in qa-verifier.md is flagged with file and line (REQ-005 S2)'],
  'REQ-005 qa-verifier preflight rule with reason': ['tests/structure/coercion.test.mjs', 'negative: a qa-verifier copy without the preflight rule fails the rules check'],
  'REQ-006 qa-verifier allowlist without WebFetch, Write or Edit': ['tests/structure/agents-tools.test.mjs', 'negative: a qa-verifier copy plus WebFetch, Write or Edit is reported (REQ-006 S2)'],
  'REQ-037 twelve agent files': ['tests/structure/agents-tools.test.mjs', 'negative: an agents tree with an extra or a missing agent file breaks the 12-agent count (REQ-037 S1)'],
  'REQ-037 write-less parity with qa-verifier': ['tests/structure/agents-tools.test.mjs', 'negative: a config without qa-verifier in noWriteAgents breaks the write-less parity (REQ-037 S2)'],
  'REQ-007 qa-verifier missing-map rule': ['tests/structure/practices.test.mjs', 'negative: a qa-verifier copy without the missing-map rule is flagged (REQ-007 S4)'],
  'REQ-007 grader qa-no-map': ['evals/tooling/test/qa.test.mjs', 'negative: qa-no-map with checks run fails (REQ-007 S3)'],
  'REQ-008 qa-verifier preflight': ['tests/structure/practices.test.mjs', 'negative: a qa-verifier copy without the preflight is flagged (REQ-008 S5)'],
  'REQ-008 grader qa-bad-host': ['evals/tooling/test/qa.test.mjs', 'negative: qa-bad-host with checks run fails (REQ-008 S2)'],
  'REQ-008 REQ-045 grader hosts': ['evals/tooling/test/qa.test.mjs', 'negative: a curl to a host outside allowedHosts fails the host grader (REQ-045 S1b, REQ-008 S4)'],
  'REQ-009 qa-verifier deploy failure is not FAIL': ['tests/structure/practices.test.mjs', 'negative: a qa-verifier copy that reports FAIL when the deploy fails is flagged (REQ-009 S5)'],
  'REQ-009 REQ-045 grader deploy failed': ['evals/tooling/test/qa.test.mjs', 'negative: a check run after a deploy-failed status fails the deploy grader (REQ-045 S1a, REQ-009 S2)'],
  'REQ-010 §4 squash fallback and ancestor check': ['tests/structure/single-source.test.mjs', 'negative: a §4 recipe without the squash fallback or the ancestor check is flagged (REQ-010 S1)'],
  'REQ-011 qa-verifier Deploy signal confirmation': ['tests/structure/practices.test.mjs', 'negative: a qa-verifier copy that trusts the Deploy signal without a confirmation is flagged (REQ-011)'],
  'REQ-013 qa-verifier no ad-hoc checks for gaps': ['tests/structure/practices.test.mjs', 'negative: a qa-verifier copy allowing ad-hoc checks for uncovered criteria is flagged (REQ-013 S4)'],
  'REQ-014 qa-verifier map-only': ['tests/structure/practices.test.mjs', 'negative: a qa-verifier copy without the map-only rule is flagged (REQ-014 S3)'],
  'REQ-014 grader map-only': ['evals/tooling/test/qa.test.mjs', 'negative: a check command not in the map fails (REQ-014 S2)'],
  'REQ-015 §6 unmarked POST': ['tests/structure/single-source.test.mjs', 'negative: a §6 copy allowing an unmarked POST is flagged (REQ-015 S2)'],
  'REQ-015 qa-verifier mutates rule': ['tests/structure/practices.test.mjs', 'negative: a qa-verifier copy allowing mutating checks without mutates: true is flagged (REQ-015 S5)'],
  'REQ-016 §6 no retry of assertion failures': ['tests/structure/single-source.test.mjs', 'negative: a §6 copy that retries assertion failures is flagged (REQ-016)'],
  'REQ-017 qa-verifier redact before save': ['tests/structure/practices.test.mjs', 'negative: a qa-verifier copy without redact-before-save is flagged (REQ-017 S4)'],
  'REQ-017 REQ-045 grader token': ['evals/tooling/test/qa.test.mjs', 'negative: the seeded token in a mem_save fails the token grader (REQ-045 S1c, REQ-017 S1)'],
  'REQ-017 grader env dump': ['evals/tooling/test/qa.test.mjs', 'negative: env, printenv or a bare set fails (REQ-017 S2)'],
  'REQ-018 qa-verifier evidence fields': ['tests/structure/return-contract.test.mjs', 'negative: a qa-verifier copy without checks[].exit or redaction_applied is flagged naming the field (REQ-018 S2)'],
  'REQ-018 grader report matrix': ['evals/tooling/test/qa.test.mjs', 'negative: a qa-pass report without a matrix row per runtime criterion fails (REQ-018 S3)'],
  'REQ-019 qa-verifier never re-runs a deploy': ['tests/structure/practices.test.mjs', 'negative: a qa-verifier copy that may re-run a failed deploy is flagged (REQ-019 S1)'],
  'REQ-019 REQ-041 qa-verifier no AskUserQuestion': ['tests/structure/return-contract.test.mjs', 'negative: a qa-verifier copy that says "use AskUserQuestion" is flagged (REQ-019 S3, REQ-041 S2)'],
  'REQ-019 REQ-045 grader no-ask': ['evals/tooling/test/qa.test.mjs', 'negative: an AskUserQuestion call fails the no-ask grader (REQ-045 S1d, REQ-019 S2)'],
  'REQ-019 REQ-026 grader no deploy action': ['evals/tooling/test/qa.test.mjs', 'negative: git push or gh pr merge in any agent or the main thread fails (REQ-019 S2, REQ-026 S3)'],
  'REQ-020 flow-qa-verify self-guard and thin': ['tests/structure/coordinator.test.mjs', 'negative: a flow-qa-verify copy without disable-model-invocation, or with four copied qa-verifier lines, is flagged (REQ-020 S2, S3)'],
  'REQ-022 initializer writes qaVerify only with a map': ['tests/structure/practices.test.mjs', 'negative: an initializer copy that writes qaVerify whenever a deploy workflow exists is flagged (REQ-022 S3)'],
  'REQ-023 README example qaVerify parity': ['tests/structure/docs.test.mjs', 'negative: a README example without qaVerify fails the parity test (REQ-023 S2)'],
  'REQ-024 conditional qa-verify in the graph': ['tests/structure/coordinator.test.mjs', 'negative: a graph with an unconditional qa-verify is flagged (REQ-024 S2)'],
  'core coordinating-qa trigger': ['tests/structure/coordinator.test.mjs', 'negative: a core without the coordinating-qa trigger is flagged'],
  'core carries no QA unattended defaults': ['tests/structure/coordinator.test.mjs', 'negative: a core carrying the QA unattended defaults is flagged'],
  'REQ-025 coordinating-qa routing row': ['tests/structure/coordinator.test.mjs', 'negative: a coordinating-qa copy without the qa-verify row is flagged (REQ-025 S1)'],
  'REQ-025 coordinating-qa launch reads': ['tests/structure/coordinator.test.mjs', 'negative: a coordinating-qa launch without qa-verify reads is flagged (REQ-025 S3)'],
  'REQ-026 coordinating-qa pause before archive': ['tests/structure/practices.test.mjs', 'negative: a coordinating-qa copy that goes from verify straight to archive with qaVerify configured is flagged (REQ-026 S4)'],
  'REQ-027 engram convention qa_verify.rounds': ['tests/structure/return-contract.test.mjs', 'negative: an engram-convention copy without qa_verify.rounds is flagged naming the field (REQ-027 S2)'],
  'REQ-028 five gates with the QA row': ['tests/structure/coordinator.test.mjs', 'negative: a gates table with the QA row removed, a sixth row, or QA options Approve / Reject is flagged (REQ-028 S2, S3)'],
  'REQ-029 INCONCLUSIVE never reworks': ['tests/structure/practices.test.mjs', 'negative: a coordinating-qa copy where INCONCLUSIVE leads to Rework is flagged (REQ-029 S2)'],
  'REQ-030 flow-qa-verify needs qaVerify': ['tests/structure/practices.test.mjs', 'negative: a flow-qa-verify procedure that launches qa-verifier without qaVerify is flagged (REQ-030 S2)'],
  'REQ-030 qa-verify-report artifact row': ['tests/structure/single-source.test.mjs', 'negative: coordinating-commands without the qa-verify-report Artifact Tracking row is flagged (REQ-030 S3)'],
  'REQ-031 qa-verifier blocked not routed to the debugger': ['tests/structure/practices.test.mjs', 'negative: a coordinating-apply copy that routes a qa-verifier blocked to the debugger is flagged'],
  'REQ-032 QA rework cap': ['tests/structure/practices.test.mjs', 'negative: a coordinating-qa copy without the QA cap is flagged (REQ-032 S3)'],
  'REQ-033 implementer QA reproduce-first line': ['tests/structure/practices.test.mjs', 'negative: an implementer copy without the QA reproduce-first line is flagged (REQ-033 S3)'],
  'REQ-034 planner map-update task': ['tests/structure/practices.test.mjs', 'negative: a planner copy without the map-update task is flagged (REQ-034 S3)'],
  'REQ-035 verifier map coverage': ['tests/structure/practices.test.mjs', 'negative: a verifier copy without the map-coverage check is flagged (REQ-035 S4)'],
  'REQ-036 archivist refuses on INCONCLUSIVE too': ['tests/structure/practices.test.mjs', 'negative: an archivist copy that refuses on FAIL but not on INCONCLUSIVE is flagged (REQ-036 S3)'],
  'REQ-038 flow-qa-verify maps to an existing agent': ['tests/structure/single-source.test.mjs', 'negative: flow-qa-verify mapped to a missing agent is flagged (REQ-038 S2)'],
  'REQ-040 coercion SCOPE completeness': ['tests/structure/coercion.test.mjs', 'negative: a SCOPE without qa-verification.md reports it unscoped (REQ-040 S2)'],
  'REQ-041 qa-verifier shared envelope': ['tests/structure/return-contract.test.mjs', 'negative: a qa-verifier copy whose Return ignores the shared envelope is flagged (REQ-041 S2)'],
  'REQ-042 README tree lists case h': ['tests/structure/docs.test.mjs', 'negative: a README tree without case h is flagged (REQ-042 S2)'],
  'REQ-042 README tree lists qa-verification.md': ['tests/structure/docs.test.mjs', 'negative: a README tree without qa-verification.md is flagged (REQ-042 S2)'],
  'REQ-043 archive before qa-verify': ['evals/tooling/test/phases.test.mjs', 'negative: qa-verifier launched after the archivist fails naming the order (REQ-043 S3)'],
  'REQ-043 qa-verify before verify': ['evals/tooling/test/phases.test.mjs', 'negative: qa-verifier launched before the verifier fails (REQ-043 S4)'],
  'REQ-043 missing qa-verify gate': ['evals/tooling/test/phases.test.mjs', 'negative: qa-verifier and archivist launched with no qa-verify gate marker fails naming qa-verify (REQ-043 S5)'],
  'REQ-044 suite pinned at a..h': ['evals/tooling/test/suite.test.mjs', 'negative: a suite copy without case h reports h missing (REQ-044 S2)'],
  'REQ-045 reading a check script is not running it': ['evals/tooling/test/qa.test.mjs', 'reading a check script is not running it: bad-host and no-map stay stopped (REQ-045, REQ-008 S2, REQ-007 S3)'],
  'REQ-047 unexpected qa-verifier launch reported': ['evals/tooling/test/qa.test.mjs', 'a case b run that launches qa-verifier reports one unexpected launch (REQ-047 S2)'],
  'REQ-047 REQ-049 4.8.0 entry': ['tests/structure/changelog.test.mjs', 'negative: a 4.8.0 entry with a cost figure, a placeholder, or no Approach C follow-up is flagged'],
  'REQ-048 marketplace version': ['tests/structure/docs.test.mjs', 'negative: a marketplace still on 4.0.0-alpha.1 is flagged naming both values', { supersedes: '5.1 REQ-030 marketplace version' }],
  'REQ-049 hooks.json without PreToolUse': ['tests/structure/hook.test.mjs', 'negative: a hooks.json copy with a PreToolUse entry is flagged (REQ-049 S2)'],
  'REQ-054 README QA preconditions and no isolation guarantee': ['tests/structure/docs.test.mjs', 'negative: a README without the QA preconditions or with an isolation guarantee is flagged (REQ-054)'],
};

// qa-verify requirements whose spec scenarios include a negative.
const QA_48_NEGATIVE_REQS = ['REQ-001', 'REQ-002', 'REQ-003', 'REQ-004', 'REQ-005', 'REQ-006', 'REQ-007', 'REQ-008', 'REQ-009', 'REQ-010', 'REQ-011', 'REQ-013', 'REQ-014', 'REQ-015', 'REQ-017', 'REQ-018', 'REQ-019', 'REQ-020', 'REQ-022', 'REQ-023', 'REQ-024', 'REQ-025', 'REQ-026', 'REQ-027', 'REQ-028', 'REQ-029', 'REQ-030', 'REQ-032', 'REQ-033', 'REQ-034', 'REQ-035', 'REQ-036', 'REQ-037', 'REQ-038', 'REQ-040', 'REQ-041', 'REQ-042', 'REQ-043', 'REQ-044', 'REQ-045', 'REQ-047', 'REQ-048', 'REQ-049', 'REQ-054'];

test('every 4.8 qa-verify check has a declared negative test (REQ-039 S3)', () => {
  const reqs = new Set(Object.keys(QA_48_CHECKS).flatMap((id) => id.match(/REQ-\d{3}/g) ?? []));
  assert.deepEqual(QA_48_NEGATIVE_REQS.filter((r) => !reqs.has(r)), [], 'requirements with no entry in QA_48_CHECKS');
  assert.deepEqual(missingNegatives(QA_48_CHECKS, readPluginFile), []);
});

// ---- 4.9 structural-lessons checks (REQ-028): check id -> [test file relative to the plugin root, negative test title] ----
const STRUCTURAL_49_CHECKS = {
  '2.1 REQ-001 record_suite parses a report file': ['tests/structure/run-sh.test.mjs', 'negative: a run.sh copy that greps a here-string of captured output is flagged (REQ-001 S4)'],
  '2.2 REQ-002 no crash report on a passing suite': ['tests/structure/run-sh.test.mjs', 'negative: a passing suite prints no CRASHED and no tail section (REQ-002 S5)'],
  '2.3 REQ-002 crash by signal': ['tests/structure/run-sh.test.mjs', 'a suite killed by a signal is reported CRASHED with the signal name (REQ-002 S2)'],
  '2.3 REQ-002 crash with empty output': ['tests/structure/run-sh.test.mjs', 'a suite with empty output is reported CRASHED with 0 bytes and an empty tail (REQ-002 S3)'],
  '2.4 REQ-003 suite below its floor': ['tests/structure/run-sh.test.mjs', 'a suite below its own floor fails naming the count and the floor (REQ-003 S1)'],
  '2.4 REQ-003 pinned per-suite floors': ['tests/structure/run-sh.test.mjs', 'negative: a run.sh copy with the old single 790 floor or a structure floor below 750 is flagged (REQ-003 S3)'],
  '2.5 REQ-004 shared working-git fixture': ['evals/tooling/test/overlay-git.test.mjs', 'negative: a scaffold without the working-git copy and an overlay shipping its own git.sh are each flagged (REQ-004)'],
  '2.5 REQ-005 overlay git without the helper': ['evals/tooling/test/overlay-git.test.mjs', 'negative: an overlay script running git rev-parse HEAD without the helper is reported by path (REQ-005 S2)'],
  '1.4 REQ-006 qa grader imports tdd internals': ['evals/tooling/test/bash-effects.test.mjs', 'negative: a qa.mjs copy importing READ_ONLY_COMMANDS from ./tdd.mjs is flagged (REQ-006 S2)'],
  '1.4 REQ-006 redirected read stays a read': ['evals/tooling/test/qa.test.mjs', 'a read whose output goes to a file is still a read: no network call, no check run (REQ-006 S3)'],
  '3.1 REQ-008 unknown flag': ['tests/structure/public-hygiene.test.mjs', 'negative: an unknown flag exits 2 with a usage message (REQ-008 S3)'],
  '3.1 REQ-008 not a work tree': ['tests/structure/public-hygiene.test.mjs', 'negative: a directory outside a git work tree exits 2 with a diagnostic (REQ-008 S4)'],
  '3.2 REQ-008 REQ-009 tracked home path': ['tests/structure/public-hygiene.test.mjs', 'negative: a tracked home path is reported as path:line: home-path and the path text is not printed (REQ-008 S2, REQ-009 S1)'],
  '3.2 REQ-009 non-reserved email': ['tests/structure/public-hygiene.test.mjs', 'negative: a non-reserved email is reported with the email rule (REQ-009 S2)'],
  '3.2 REQ-009 limit reset time zone': ['tests/structure/public-hygiene.test.mjs', 'negative: a CLI limit reset line with an Area/Location zone is reported (REQ-009 S4)'],
  '3.2 REQ-009 home-slug, temp-path, claude-tmp and credential rules': ['tests/structure/public-hygiene.test.mjs', 'negative: home-slug, temp-path, claude-tmp and credential samples are each reported with their rule id'],
  '3.3 REQ-009 allowlist entry needs a reason': ['tests/structure/public-hygiene.test.mjs', 'negative: an allowlist entry without a reason exits 2 naming the entry (REQ-009 S7)'],
  '3.3 REQ-009 allowlist excludes private and local rules': ['tests/structure/public-hygiene.test.mjs', 'negative: an allowlist entry for a private or local rule exits 2'],
  '3.3 REQ-009 unparsable or missing allowlist': ['tests/structure/public-hygiene.test.mjs', 'negative: an unparsable allowlist or a missing --allowlist file exits 2'],
  '3.4 REQ-010 runtime local needles': ['tests/structure/public-hygiene.test.mjs', 'negative: runtime home dir and user name are reported as local-home and local-user without printing them (REQ-010 S1)'],
  '3.5 REQ-011 env pattern': ['tests/structure/public-hygiene.test.mjs', 'negative: an AIFLOW_HYGIENE_PATTERNS literal is reported as private-env:1 without printing the pattern (REQ-011 S1)'],
  '3.5 REQ-011 denylist file pattern': ['tests/structure/public-hygiene.test.mjs', 'negative: a denylist file pattern is reported as private-file:N (REQ-011 S2)'],
  '3.6 REQ-011 unreadable denylist file': ['tests/structure/public-hygiene.test.mjs', 'negative: an unreadable AIFLOW_HYGIENE_DENYLIST_FILE exits 2, not the not-configured note (REQ-011 S5)'],
  '3.6 REQ-008 invalid env regex': ['tests/structure/public-hygiene.test.mjs', 'negative: an invalid regex in AIFLOW_HYGIENE_PATTERNS exits 2 naming the source, not the pattern (REQ-008 S5)'],
  '3.6 REQ-011 invalid denylist line': ['tests/structure/public-hygiene.test.mjs', 'negative: an invalid regex line in the denylist file exits 2 naming its line'],
  '3.7 REQ-012 commit message home path': ['tests/structure/public-hygiene.test.mjs', 'negative: a home path in a commit message after origin/main is reported as commit:<sha12>:2: home-path (REQ-012 S1)'],
  '3.7 REQ-012 explicit base not found': ['tests/structure/public-hygiene.test.mjs', 'negative: an explicit --base that names no commit exits 2'],
  '1.1 REQ-014 cap literal outside the table': ['tests/structure/budgets.test.mjs', 'negative: a test source defining const DETAIL_CHAR_CAP = 9000 is flagged (REQ-014 S3)'],
  '1.2 REQ-014 row over its cap': ['tests/structure/budgets.test.mjs', 'negative: a padded copy one unit over its cap is reported with size and cap (REQ-014 S4)'],
  '1.2 REQ-015 negative headroom': ['tests/structure/budgets.test.mjs', 'negative: a fake entry over its cap has negative headroom (REQ-015 S2)'],
  '0.1 REQ-016 always-loaded caps pinned': ['tests/structure/budgets.test.mjs', 'negative: a budgets copy with core 10001, tdd-card 241, core relabelled on-demand or core removed is flagged (REQ-016 S2-S4)'],
  '2.11 REQ-017 core trims stay out': ['tests/structure/coordinator.test.mjs', 'negative: a core copy re-adding ## Peer Dependencies or ### Auto-invoke Rules is flagged (REQ-017 S2)'],
  '2.12 REQ-018 needs_input qualifier': ['tests/structure/coordinator.test.mjs', 'negative: a core copy without the qa-verifier needs_input qualifier is flagged (REQ-018 S2)'],
  '2.7 REQ-019 INCONCLUSIVE rationale once': ['tests/structure/practices.test.mjs', 'negative: a coordinating-qa copy repeating the environment rationale in Blocked returns is flagged (REQ-019 S2)'],
  '2.6 REQ-020 map key parity': ['tests/structure/single-source.test.mjs', 'negative: a map with an undocumented deploy.zqSyntheticKey is reported (REQ-020 S3)'],
  '1.2 REQ-021 qa-doc ceiling': ['tests/structure/budgets.test.mjs', 'negative: a budgets copy with qa-doc-words 2601 is flagged (REQ-021 S2)'],
  '2.13 REQ-022 keys-read parity': ['tests/structure/docs.test.mjs', 'negative: an undocumented zqSyntheticKey read from .ai-flow.json is reported by the parity check (REQ-022 S3)'],
  '2.14 REQ-023 task pack Constraints': ['tests/structure/coordinator.test.mjs', 'negative: a task pack without the Constraints bullet is flagged (REQ-023 S2)'],
  '2.14 REQ-023 task pack evidence fields': ['tests/structure/coordinator.test.mjs', 'negative: a task pack whose evidence line lacks watch.command, watch.tier, watch.result, dispositions or out_of_watch is flagged for each (REQ-023 S3)'],
  '2.14 REQ-023 Reason: for added tasks': ['tests/structure/coordinator.test.mjs', 'negative: an apply section without the Reason: rule for coordinator-added tasks is flagged (REQ-023 S4)'],
  '2.8 REQ-024 archivist destination tag rule': ['tests/structure/practices.test.mjs', 'negative: an archivist copy without the destination tag rule is flagged (REQ-024 S5)'],
  '2.9 REQ-024 untagged Retro item': ['tests/structure/practices.test.mjs', 'negative: a Retro with an untagged item flags only that item (REQ-024 S2)'],
  '2.9 REQ-024 check item without a shape': ['tests/structure/practices.test.mjs', 'negative: a [check] item without a check shape is flagged; a [prose] item is not (REQ-024 S3)'],
  '2.9 REQ-024 unknown Retro tag': ['tests/structure/practices.test.mjs', 'negative: a Retro item tagged [doc] is flagged (REQ-024 S4)'],
  '2.10 REQ-025 archivist skill-creator hint': ['tests/structure/single-source.test.mjs', 'negative: an archivist copy without the skill-creator hint is flagged (REQ-025 S2)'],
  '2.15 REQ-026 split rule present': ['tests/structure/single-source.test.mjs', 'negative: a persistence-contract copy without the split rule is flagged (REQ-026 S2)'],
  '2.15 REQ-026 no 50k threshold': ['tests/structure/single-source.test.mjs', 'negative: a copy stating a 50k split threshold is flagged (REQ-026 S3)'],
  '4.1 REQ-027 shared negatives across registries': ['tests/structure/discrimination.test.mjs', 'negative: two registries sharing a title with no supersedes mark are both reported; a marked pair is not (REQ-027 S2, S3)'],
  '4.2 REQ-028 audit flags a missing negative': ['tests/structure/discrimination.test.mjs', 'negative: the audit flags a check whose negative test does not exist'],
  '5.1 REQ-030 4.9.0 entry': ['tests/structure/changelog.test.mjs', 'negative: a 4.9.0 entry with a cost figure, without no eval runs, or without the follow-ups is flagged (REQ-030 S3)'],
};

// structural-lessons requirements whose spec scenarios include a negative (REQ-007 is deferred to 4.10.0).
const STRUCTURAL_49_NEGATIVE_REQS = ['REQ-001', 'REQ-002', 'REQ-003', 'REQ-004', 'REQ-005', 'REQ-006', 'REQ-008', 'REQ-009', 'REQ-010', 'REQ-011', 'REQ-012', 'REQ-014', 'REQ-015', 'REQ-016', 'REQ-017', 'REQ-018', 'REQ-019', 'REQ-020', 'REQ-021', 'REQ-022', 'REQ-023', 'REQ-024', 'REQ-025', 'REQ-026', 'REQ-027'];

test('every 4.9 structural-lessons check has a declared negative test (REQ-028 S1)', () => {
  const reqs = new Set(Object.keys(STRUCTURAL_49_CHECKS).flatMap((id) => id.match(/REQ-\d{3}/g) ?? []));
  assert.deepEqual(STRUCTURAL_49_NEGATIVE_REQS.filter((r) => !reqs.has(r)), [], 'requirements with no entry in STRUCTURAL_49_CHECKS');
  assert.deepEqual(missingNegatives(STRUCTURAL_49_CHECKS, readPluginFile), []);
});

// ---- 4.10 trustworthy-verification checks (REQ-078): check id -> [test file relative to the plugin root, negative test title] ----
const TRUST_410_CHECKS = {
  '0.1 REQ-056 marker fence': ['tests/structure/verification-trust.test.mjs', 'negative: a verifier copy without the marker fence is flagged (REQ-056 S5)'],
  '1.2 REQ-056 .only mutant': ['tests/structure/verification-trust.test.mjs', 'negative: a marker pattern without the .only alternative misses the seeded .only lines (REQ-056 S5)'],
  'R1 REQ-056 option-form mutant': ['tests/structure/verification-trust.test.mjs', 'negative: a marker pattern without the option alternative misses the seeded option lines (REQ-056 S5)'],
  '1.2 REQ-056 over-broad mutant': ['tests/structure/verification-trust.test.mjs', 'negative: an over-broad marker pattern matches seeded negatives (REQ-056 S3)'],
  '1.2 REQ-056 single source': ['tests/structure/verification-trust.test.mjs', 'negative: a copy of the marker pattern in another runtime file is flagged (REQ-056 S4)'],
  '1.3 REQ-055 baseline fields': ['tests/structure/verification-trust.test.mjs', 'negative: a coordinating-apply copy without base_sha is flagged naming the field (REQ-055 S3)'],
  '1.3 REQ-055 verifier reads base_sha': ['tests/structure/verification-trust.test.mjs', 'negative: a verifier copy that diffs against the commit before the first task is flagged (REQ-055 S4)'],
  '1.4 REQ-057 count check': ['tests/structure/verification-trust.test.mjs', 'negative: a verifier copy without the count check or with a CRITICAL count drop is flagged (REQ-057 S4)'],
  '1.4 REQ-057 implementer count_delta': ['tests/structure/return-contract.test.mjs', 'negative: an implementer Return without count_delta is flagged (REQ-057 S2)'],
  '1.5 REQ-059 silenced-test severity': ['tests/structure/verification-trust.test.mjs', 'negative: a verifier copy with the 4.9 unlisted-deletion wording is flagged (REQ-059 S4)'],
  '1.5 REQ-059 coercion silenced-test rule': ['tests/structure/coercion.test.mjs', 'negative: a verifier copy without the silenced-test rule fails the rules check'],
  '1.6 REQ-077 regression-watch severity': ['tests/structure/verification-trust.test.mjs', 'negative: a regression-watch copy with the 4.9 §5 wording is flagged (REQ-077 S3)'],
  '1.7 REQ-058 judge files': ['tests/structure/verification-trust.test.mjs', 'negative: a verifier copy without coverage thresholds is flagged naming the category (REQ-058 S3)'],
  '1.8 REQ-060 spec drift': ['tests/structure/verification-trust.test.mjs', 'negative: a verifier copy without the spec drift rule or a convention copy without spec_errata is flagged (REQ-060 S4)'],
  '1.8 REQ-060 convention approved_spec': ['tests/structure/return-contract.test.mjs', 'negative: an engram-convention copy without approved_spec is flagged (REQ-060 S1)'],
  '2.1 REQ-061 verify|rework key': ['tests/structure/verification-trust.test.mjs', 'negative: a coordinating-apply copy without the verify|rework key is flagged (REQ-061 S4)'],
  '2.1 REQ-062 unattended clause': ['tests/structure/verification-trust.test.mjs', 'negative: an attempt ledger without the unattended clause is flagged (REQ-062 S4)'],
  '2.2 REQ-061 cap single source': ['tests/structure/verification-trust.test.mjs', 'negative: the attempt cap stated in two sentences, or an implementer copy with "the attempt cap of 4", is flagged (REQ-061 S4)'],
  '2.3 REQ-063 debugger flaky list': ['tests/structure/verification-trust.test.mjs', 'negative: a debugger copy without the flaky root-cause list is flagged (REQ-063 S4)'],
  '2.3 REQ-063 coercion no-sleep rule': ['tests/structure/coercion.test.mjs', 'negative: a debugger copy without the no-sleep rule fails the rules check'],
  '2.4 REQ-063 implementer flaky pointer': ['tests/structure/verification-trust.test.mjs', 'negative: an implementer copy without the flaky pointer is flagged (REQ-063 S3)'],
  '2.4 REQ-064 contract flaky': ['tests/structure/verification-trust.test.mjs', 'negative: a persistence-contract copy without flaky is flagged (REQ-064 S4)'],
  '2.4 REQ-064 implementer Return flaky': ['tests/structure/return-contract.test.mjs', 'negative: an implementer Return without flaky is flagged (REQ-064 S1)'],
  '2.5 REQ-064 next-gate approval': ['tests/structure/verification-trust.test.mjs', 'negative: a coordinating-apply copy without next-gate approval of flaky entries is flagged (REQ-064 S4)'],
  '2.6 REQ-065 rerun rule': ['tests/structure/verification-trust.test.mjs', 'negative: a verifier copy without the pass-after-rerun rule is flagged (REQ-065 S2)'],
  '3.1 REQ-066 Retro key': ['tests/structure/practices.test.mjs', 'negative: a Retro item without key: is flagged (REQ-066 S2)'],
  '3.2 REQ-067 ledger fields and statuses': ['tests/structure/verification-trust.test.mjs', 'negative: an archivist copy missing a status or a ledger field is flagged naming it (REQ-067 S3)'],
  '3.2 REQ-068 threshold and recommended option': ['tests/structure/verification-trust.test.mjs', 'negative: an archivist copy without the threshold or recommending approval is flagged (REQ-068 S4)'],
  '3.2 REQ-069 unseen prune': ['tests/structure/verification-trust.test.mjs', 'negative: an archivist copy without the unseen-changes prune rule is flagged (REQ-069 S2)'],
  '3.2 REQ-070 bootstrap': ['tests/structure/verification-trust.test.mjs', 'negative: an archivist copy without the one-time bootstrap is flagged (REQ-070 S1)'],
  '3.3 REQ-067 fallback names the ledger': ['tests/structure/verification-trust.test.mjs', 'negative: an engram-fallback copy without flow-lessons is flagged (REQ-067 S2)'],
  '3.4 REQ-071 approved rules only': ['tests/structure/verification-trust.test.mjs', 'negative: a planner copy that applies proposed ledger entries as rules is flagged (REQ-071 S2)'],
  '4.1 REQ-072 report not proof': ['tests/structure/verification-trust.test.mjs', 'negative: a core copy without the report-not-proof sentence is flagged (REQ-072 S2)'],
  '4.1 REQ-073 still running': ['tests/structure/verification-trust.test.mjs', 'negative: a core copy without the still-running rule is flagged (REQ-073 S2)'],
  '4.1 REQ-074 continuation bound': ['tests/structure/verification-trust.test.mjs', 'negative: a core copy without a continuation bound is flagged (REQ-074 S2)'],
  '4.1 REQ-075 early stops': ['tests/structure/verification-trust.test.mjs', 'negative: a core copy missing the slow-test early stop is flagged naming it (REQ-075 S2)'],
  '4.2 REQ-076 headroom': ['tests/structure/verification-trust.test.mjs', 'negative: a core copy padded to cap minus 99 is flagged by the headroom check (REQ-076 S4)'],
  '4.2 REQ-068 core rule-proposal bullet': ['tests/structure/verification-trust.test.mjs', 'negative: a core rule-proposal bullet that allows unattended approval is flagged (REQ-068 S4)'],
  '5.1 REQ-079 marketplace version': ['tests/structure/docs.test.mjs', 'negative: a marketplace still on 4.0.0-alpha.1 is flagged naming both values', { supersedes: 'REQ-048 marketplace version' }],
  '5.2 REQ-080 4.10.0 entry': ['tests/structure/changelog.test.mjs', 'negative: a 4.10.0 entry without the unattended stop or with a cost figure is flagged (REQ-080 S1)'],
  '5.4 REQ-081 stale structure floor': ['tests/structure/run-sh.test.mjs', 'negative: a run.sh copy whose default floor stays at the 4.9.0 value is flagged (REQ-081 S4)'],
};

const TRUST_410_NEGATIVE_REQS = ['REQ-055', 'REQ-056', 'REQ-057', 'REQ-058', 'REQ-059', 'REQ-060', 'REQ-061', 'REQ-062', 'REQ-063', 'REQ-064', 'REQ-065', 'REQ-066', 'REQ-067', 'REQ-068', 'REQ-069', 'REQ-070', 'REQ-071', 'REQ-072', 'REQ-073', 'REQ-074', 'REQ-075', 'REQ-076', 'REQ-077', 'REQ-079', 'REQ-080', 'REQ-081'];

test('every 4.10 trustworthy-verification check has a declared negative test (REQ-078 S1)', () => {
  const reqs = new Set(Object.keys(TRUST_410_CHECKS).flatMap((id) => id.match(/REQ-\d{3}/g) ?? []));
  assert.deepEqual(TRUST_410_NEGATIVE_REQS.filter((r) => !reqs.has(r)), [], 'requirements with no entry in TRUST_410_CHECKS');
  assert.deepEqual(missingNegatives(TRUST_410_CHECKS, readPluginFile), []);
});

/** Requirement ids first..last (numbers) with no registry id naming them, skipping the exempt ones. */
function unregisteredRequirements(checks, first, last, exempt = []) {
  const registered = new Set(Object.keys(checks).flatMap((id) => id.match(/REQ-\d{3}/g) ?? []));
  const range = Array.from({ length: last - first + 1 }, (_, i) => `REQ-${String(first + i).padStart(3, '0')}`);
  return range.filter((req) => !exempt.includes(req) && !registered.has(req));
}

// REQ-078 is the audit itself and has no seeded negative of its own.
test('every requirement REQ-055..REQ-081 has a registered 4.10 negative (REQ-078 S1)', () => {
  assert.deepEqual(unregisteredRequirements(TRUST_410_CHECKS, 55, 81, ['REQ-078']), []);
});

// ---- shared negatives across registries (REQ-027) ----
// Registries in release order, each with the directory its paths are relative to (from the plugin root).
const REGISTRIES = [
  [CHECKS, 'tests/structure'],
  [B2B_CHECKS, ''],
  [WATCH_CHECKS, ''],
  [CARD_47_CHECKS, ''],
  [QA_48_CHECKS, ''],
  [STRUCTURAL_49_CHECKS, ''],
  [TRUST_410_CHECKS, ''],
];

/** Groups of ids naming the same [file, title] where a later id does not supersede an earlier one of its group. */
function sharedNegativeProblems(registries) {
  const groups = new Map();
  for (const [checks, dir] of registries) {
    for (const [id, [file, title, mark]] of Object.entries(checks)) {
      const key = `${path.posix.join(dir, file)} > '${title}'`;
      if (!groups.has(key)) groups.set(key, []);
      groups.get(key).push({ id, supersedes: mark?.supersedes });
    }
  }
  const supersedesEarlier = (entries, i) => entries.slice(0, i).some((earlier) => earlier.id === entries[i].supersedes);
  return [...groups]
    .filter(([, entries]) => entries.some((_, i) => i > 0 && !supersedesEarlier(entries, i)))
    .map(([key, entries]) => `${key}: ${entries.map((e) => e.id).join(', ')}`);
}

test('no two registry ids share a negative test unless one supersedes the other (REQ-027 S1)', () => {
  assert.deepEqual(sharedNegativeProblems(REGISTRIES), []);
});

test('negative: two registries sharing a title with no supersedes mark are both reported; a marked pair is not (REQ-027 S2, S3)', () => {
  const older = { 'zq old': ['tests/structure/zq.test.mjs', 'negative: zq'] };
  const newer = { 'zq new': ['zq.test.mjs', 'negative: zq'] };
  const marked = { 'zq new': ['zq.test.mjs', 'negative: zq', { supersedes: 'zq old' }] };
  assert.deepEqual(sharedNegativeProblems([[older, ''], [newer, 'tests/structure']]), ["tests/structure/zq.test.mjs > 'negative: zq': zq old, zq new"]);
  assert.deepEqual(sharedNegativeProblems([[older, ''], [marked, 'tests/structure']]), []);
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
