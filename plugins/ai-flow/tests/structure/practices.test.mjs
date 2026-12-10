// Engineering practices adopted in 4.1: each agent keeps the section that carries the practice.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { PLUGIN_ROOT, listRuntimeMd } from '../lib/plugin-files.mjs';

const read = (f) => fs.readFileSync(path.join(PLUGIN_ROOT, f), 'utf8');

test('debugger builds a feedback loop before investigating, ranks hypotheses and tags debug logs', () => {
  const md = read('agents/debugger.md');
  assert.ok(md.indexOf('Build a feedback loop') < md.indexOf('Root Cause Investigation'), 'loop phase comes first');
  assert.match(md, /3 to 5 falsifiable hypotheses, ranked/);
  assert.match(md, /\[DEBUG-[a-z0-9]+\]/);
});

test('verifier reviews the diff on a standards axis and a spec axis, reported side by side', () => {
  const md = read('agents/verifier.md');
  assert.match(md, /## Code Review/);
  assert.match(md, /Axis 1, Standards/);
  assert.match(md, /Axis 2, Spec/);
  assert.match(md, /without merging or reranking/);
});

test('planner lists test seams and slices work (vertical, fresh-context sized, prefactor, expand and contract)', () => {
  const md = read('agents/planner.md');
  assert.match(md, /## Test Seams/);
  assert.match(md, /## Slicing/);
  assert.match(md, /Prefactor first/);
  assert.match(md, /expand and contract/);
});

test('archivist report carries a retro section', () => {
  assert.match(read('agents/archivist.md'), /## Retro/);
});

// ---- 4.2 ----

test('explorer and planner read past Retro sections from archive reports', () => {
  for (const f of ['agents/explorer.md', 'agents/planner.md']) assert.match(read(f), /archive-report Retro/, f);
});

test('apply records a baseline that implementers and the verifier read', () => {
  assert.match(read('skills/coordinating-apply/SKILL.md'), /flow\/\{change\}\/apply-baseline/);
  assert.match(read('agents/verifier.md'), /## Baseline[\s\S]*pre-existing/);
  assert.match(read('agents/implementer.md'), /\*\*Baseline:\*\*/);
});

test('implementer checks review findings before fixing and searches before writing', () => {
  const md = read('agents/implementer.md');
  assert.match(md, /### Rework: receiving review findings/);
  assert.match(md, /\*\*Search before writing:\*\*/);
});

test('verifier runs the change for real and keeps its Verdict section', () => {
  const md = read('agents/verifier.md');
  assert.match(md, /## Manual Run[\s\S]*actual output/);
  assert.match(md, /## Verdict\n/);
});

// ---- 4.4 ----

test('debugger attacks the premise after two failed fixes', () => {
  assert.match(read('agents/debugger.md'), /Attack the premise after two failed fixes/);
});

test('TDD guide has the return-nothing check for tautological tests', () => {
  assert.match(read('skills/_shared/tdd-protocol.md'), /would it pass if every function returned nothing/);
});

test('designer carries design principles', () => {
  const md = read('agents/designer.md');
  assert.match(md, /## Design Principles/);
  for (const p of ['Data shape first', 'Make illegal states unrepresentable', 'Validate at the boundary', 'Idempotent operations', 'One writer for shared state', 'Subtract before you add']) assert.ok(md.includes(p), p);
});

test('implementer commit body says why, what and how it was proven', () => {
  assert.match(read('agents/implementer.md'), /why the change was needed, what changed, and how it was proven/);
});

test('verifier quality gates are optional and never install tools', () => {
  const md = read('agents/verifier.md');
  assert.match(md, /## Quality Gates \(optional\)/);
  assert.match(md, /Installing a tool is not part of verify/);
});

// ---- 4.5 ----

test('implementer writes comments only for what code cannot say and checks them in self-review', () => {
  const md = read('agents/implementer.md');
  assert.match(md, /\*\*Comments:\*\* make the code explain itself first/);
  assert.match(md, /every comment you added/);
});

test('debugger leaves no fix-narrating comments and verifier flags comments that do the code\'s job', () => {
  assert.match(read('agents/debugger.md'), /Leave no comment narrating the fix/);
  assert.match(read('agents/verifier.md'), /comments that do the code's job/);
});

// ---- 4.6 ----

/** Body of the `## heading` section, up to the next level-2 heading. */
function h2(text, heading) {
  const start = text.indexOf(`## ${heading}\n`);
  if (start === -1) return '';
  const next = text.indexOf('\n## ', start + 3);
  return text.slice(start, next === -1 ? undefined : next);
}

/**
 * Body of the implementer's `### heading` subsection, '' when it is absent or sits below the TDD core card.
 * Throws when the card heading is missing, so a renamed card cannot silently disable the check.
 */
function implementerSubsection(text, heading) {
  const card = text.indexOf('\n## TDD core card\n');
  if (card === -1) throw new Error('implementer has no "## TDD core card" heading');
  const start = text.indexOf(`\n### ${heading}\n`);
  if (start === -1 || start > card) return '';
  const end = text.indexOf('\n#', start + 1);
  return text.slice(start, end === -1 ? undefined : end);
}

/** The string value of `key` in the first ```json fence of `text`, or '' when absent or unparsable. */
function jsonFenceValue(text, key) {
  const fence = /```json\n([\s\S]*?)```/.exec(text)?.[1];
  try {
    return String(JSON.parse(fence)[key] ?? '');
  } catch {
    return '';
  }
}

/** The paragraph that opens with `lead` at the start of a line, up to the next blank line; '' when absent. */
function paragraph(text, lead) {
  const start = text.search(new RegExp(`^${lead}`, 'm'));
  if (start === -1) return '';
  const end = text.indexOf('\n\n', start);
  return text.slice(start, end === -1 ? undefined : end);
}

// Only vitest and jest take a plain {files} list; other runners fall to tiers 2-4 (user decision at the plan gate).
const RELATED_TESTS_FORMS = [/npx vitest related --run \{files\}/, /npx jest --findRelatedTests \{files\}/];

export const WATCH_46 = {
  initializer(text) {
    const p = [];
    const config = h2(text, '`.ai-flow.json` Configuration');
    if (!/`relatedTestsCommand`/.test(config)) p.push('initializer: no relatedTestsCommand key');
    if (!jsonFenceValue(config, 'relatedTestsCommand').includes('{files}')) p.push('initializer: example has no relatedTestsCommand with {files}');
    if (!RELATED_TESTS_FORMS.every((re) => re.test(config))) p.push('initializer: detection list incomplete');
    if (!/omit[^.\n]*relatedTestsCommand|relatedTestsCommand[^.\n]*omit/i.test(config)) p.push('initializer: no omit-otherwise rule');
    return p;
  },
  specifier(text) {
    const p = [];
    const format = h2(text, 'Requirements Format');
    if (!/MODIFIED[^.\n]*REMOVED[^.\n]*Old-behaviour tests:/.test(format)) p.push('specifier: Requirements Format has no "Old-behaviour tests:" line');
    if (!/none found \(searched:/.test(format)) p.push('specifier: no "none found (searched: ...)" form');
    return p;
  },
  specifierExplore(text) {
    const p = [];
    const reading = h2(text, 'Reading Context');
    if (!/flow\/\{change-name\}\/explore/.test(reading)) p.push('specifier does not read the exploration');
    if (!/explore[\s\S]{0,200}OPTIONAL|OPTIONAL[\s\S]{0,200}explore/.test(reading)) p.push('specifier: exploration is not marked optional');
    if (!/(without|no|absent)[^.\n]*explor[^.\n]*(Glob|Grep)/i.test(reading)) p.push('specifier has no Glob/Grep fallback when the exploration is absent');
    return p;
  },
  explorer(text) {
    const p = [];
    const steps = h2(text, 'What You Do');
    const content = h2(text, 'Engram Convention');
    // Scoped to these two sections: Reading Context already says "engram is unavailable".
    const inventory = steps + content;
    if (!/\*\*Test inventory\*\*/.test(steps)) p.push('explorer: no Test inventory step in What You Do');
    if (!/Test inventory/.test(content)) p.push('explorer: exploration content does not name a Test inventory section');
    if (!/none found[^.\n]*search/i.test(inventory)) p.push('explorer: no "none found" with the search used');
    if (!/related[- ]tests[^.\n]*(output|list)|unavailable/i.test(inventory)) p.push('explorer: no runner listing or unavailable note');
    return p;
  },
  planner(text) {
    const p = [];
    if (!/\*\*Test plan:\*\*/.test(text)) p.push('planner: no Test plan block');
    if (!/\*\*Regression watch:\*\*/.test(text)) p.push('planner: no Regression watch line');
    if (!/empty[^.\n]*(unknown|escalat)/i.test(text)) p.push('planner: empty estimate is not treated as unknown');
    if (!/every task[^.\n]*(regardless|whatever)[^.\n]*(speed|fast)/i.test(text)) p.push('planner: watch is not listed for every task regardless of suite speed');
    if (/(skip|instead of)[^.\n]*(tier|selection)|full suite[^.\n]*(under|below|faster than) \d+ ?s/i.test(text)) p.push('planner allows a fast-suite shortcut');
    return p;
  },
  implementerConfirm(text) {
    const confirm = implementerSubsection(text, 'Confirm the plan');
    if (!confirm) return ['implementer: no Confirm the plan step'];
    const p = [];
    if (!/pack[^.\n]*Regression watch|Regression watch[^.\n]*pack/i.test(confirm)) p.push('implementer does not read the Test plan and Regression watch from the task pack');
    if (!/listed test[^.\n]*(missing|does not exist|does not cover)/i.test(confirm) || !/unlisted test[^.\n]*(encodes|covers)/i.test(confirm)) p.push('implementer: mismatch cases not narrow');
    if (!/needs_input[^.\n]*corrected disposition list|corrected disposition list[^.\n]*needs_input/i.test(confirm)) p.push('implementer: mismatch does not return needs_input with a corrected disposition list');
    if (!/drift[^.\n]*amendment|amendment[^.\n]*drift/i.test(confirm)) p.push('implementer: trivial drift is not fixed in place as an amendment');
    if (!/(zero tests|empty selection)[^.\n]*next tier/i.test(confirm)) p.push('implementer: an empty selection does not widen to the next tier');
    // User decision at the plan gate: a spec-backed test the plan missed is amended, not asked about.
    if (!/Old-behaviour tests[^.\n]*spec's disposition/i.test(confirm)) p.push("implementer: a test the spec names but the plan misses does not take the spec's disposition");
    if (!/recommend[^.\n]*"accept the implementer's proposed corrected disposition list"/i.test(confirm)) p.push('implementer: watch-mismatch does not recommend accepting the proposed corrected disposition list');
    return p;
  },
  implementerOutOfWatch(text) {
    const rule = implementerSubsection(text, 'Regression watch');
    if (!rule) return ['implementer: no out-of-watch rule'];
    const p = [];
    if (!/outside (the task's )?(regression )?watch/i.test(rule)) p.push('implementer: no out-of-watch rule');
    if (!/"treat it as keep: fix the code" \(recommended\)|recommend[^.\n]*"treat it as keep: fix the code"/i.test(rule)) p.push('implementer: recommended option is not "treat it as keep: fix the code"');
    if (!/baseline/.test(rule)) p.push('implementer: baseline failures are not excluded');
    if (!/record[^.\n]*changed files[^.\n]*failing output|revert[^.\n]*last green/i.test(rule)) p.push('implementer: no record-or-revert before returning');
    if (!/same cause[^.\n]*blocked|blocked[^.\n]*same cause/i.test(rule) || !/blocked_reason/.test(rule)) p.push('implementer: a repeat for the same cause does not return blocked');
    if (!/out-of-watch-\{task\}/.test(rule)) p.push('implementer: no cause id out-of-watch-{task}');
    // User decision at the plan gate: a failing test the spec already names is amended without a question.
    if (!/Old-behaviour tests[^\n]*amend[^\n]*(update|remove)\(REQ-x\)/.test(rule) || !/src change aside[^\n]*restore/i.test(rule)) p.push("implementer: an out-of-watch test the spec names is not amended to the spec's disposition with the src change set aside");
    return p;
  },
  // The keep-test CRITICAL rule and the Old-behaviour coverage rule are checked by checkVerifier in return-contract.test.mjs.
  verifier(text) {
    const testDiff = h2(text, 'Test Diff Check');
    if (!testDiff) return ['verifier: no Test Diff Check'];
    const p = [];
    if (!/renam[^.\n]*parametri[sz]ed[^.\n]*snapshot[^.\n]*WARNING/i.test(testDiff)) p.push('verifier: ambiguous diffs are not WARNING');
    if (!/update[^.\n]*remove[^.\n]*unlisted[^.\n]*WARNING/i.test(testDiff)) p.push('verifier: update, remove and unlisted findings are not WARNING');
    if (!/watch[^.\n]*missing[^.\n]*WARNING|missing[^.\n]*watch[^.\n]*WARNING/i.test(testDiff)) p.push('verifier: missing watch result is not WARNING');
    if (!/watch[^.\n]*fail[^.\n]*baseline[^.\n]*CRITICAL/i.test(testDiff)) p.push('verifier: failing non-baseline watch is not CRITICAL');
    return p;
  },
  debugger(text) {
    const keepRule = h2(text, 'Rules').split('\n').find((l) => /assertions of keep tests|keep tests?[^.\n]*assertion/i.test(l)) ?? '';
    return /needs_input/.test(keepRule) ? [] : ['debugger: Rules lack the keep-test rule'];
  },
  loopCap(text) {
    const rule = paragraph(text, 'Watch questions');
    const p = [];
    if (!/watch-mismatch-|out-of-watch-/.test(rule) || !/routing_log/.test(rule)) p.push('loop cap: cause is not the question id prefix');
    if (!/one needs_input round per task (and|per) cause/i.test(rule)) p.push('loop cap: no one-round-per-task-per-cause cap');
    if (!/second[^.\n]*same (task and )?cause[^.\n]*blocked/i.test(rule) || !/Blocked routing|debugger/.test(rule)) p.push('loop cap: a second round is not handled as blocked');
    if (!/(different|new) cause/i.test(rule)) p.push('loop cap: a different cause does not get its own round');
    if (!/unattended[^.\n]*"treat it as keep: fix the code"/i.test(rule)) p.push('loop cap: unattended does not take "treat it as keep: fix the code"');
    // Coordinator decision 2026-12-09: a watch-mismatch question also has a recommended option to take unattended.
    if (!/unattended[^.\n]*"accept the implementer's proposed corrected disposition list"/i.test(rule)) p.push('loop cap: unattended does not take the proposed corrected disposition list for a watch mismatch');
    if (!/baseline/.test(rule)) p.push('loop cap: baseline failures are not excluded');
    if (!/relaunch[^.\n]*Answers[^.\n]*(changed files|failing output|out_of_watch)/i.test(rule)) p.push('loop cap: relaunch does not carry the Answers block and the record');
    return p;
  },
};

const GUIDE_REF = '${CLAUDE_PLUGIN_ROOT}/skills/_shared/tdd-protocol.md';

/** Stage 2 (the 4.7.0 TDD core card) is shipped: the implementer opens the TDD guide on demand from the card. */
function stage2Problems(implementer, guide) {
  const p = [];
  if (/before your first task/i.test(implementer)) p.push('implementer reads the TDD guide before its first task');
  const toolAccess = h2(implementer, 'Tool Access');
  const outsideToolAccess = toolAccess ? implementer.replace(toolAccess, '') : implementer;
  if (!outsideToolAccess.split('\n').some((l) => l.includes(GUIDE_REF) && /does not settle/.test(l))) {
    p.push('implementer has no on-demand guide pointer');
  }
  if (!/TDD core card/.test(h2(implementer, 'What You Do')) || !/TDD core card/.test(h2(implementer, 'Working a Task'))) {
    p.push('implementer does not point to the TDD core card');
  }
  if (/before your first task/.test(h2(guide, '0. Purpose and how to read it'))) p.push('guide §0 keeps the up-front line');
  return p;
}

test('4.7 stage 2 shipped: the implementer opens the TDD guide on demand and §0 has no up-front line (REQ-003 S1, REQ-004 S1)', () => {
  assert.deepEqual(stage2Problems(read('agents/implementer.md'), read('skills/_shared/tdd-protocol.md')), []);
});

test('negative: an implementer copy that restores the up-front TDD guide read is flagged (REQ-003 S2)', () => {
  const implementer = read('agents/implementer.md');
  const toolAccess = h2(implementer, 'Tool Access');
  const onDemandLine = toolAccess.split('\n').find((l) => /TDD guide|tdd-protocol\.md/.test(l));
  assert.ok(onDemandLine, 'Tool Access names the TDD guide');
  const copy = implementer.replace(onDemandLine, `- Read \`${GUIDE_REF}\` before your first task.`);
  assert.deepEqual(stage2Problems(copy, read('skills/_shared/tdd-protocol.md')), ['implementer reads the TDD guide before its first task']);
});

test('negative: a guide copy whose §0 restores the up-front read is flagged (REQ-004 S2)', () => {
  const guide = read('skills/_shared/tdd-protocol.md').replace(
    'The implementer opens a section on demand, as its TDD core card says.',
    'Read §1-§4 before your first task and the rest when you need it.',
  );
  assert.deepEqual(stage2Problems(read('agents/implementer.md'), guide), ['guide §0 keeps the up-front line']);
});

test('4.6 initializer: relatedTestsCommand with {files} for runners with a related-tests mode, omitted otherwise (REQ-018 S1)', () => {
  assert.deepEqual(WATCH_46.initializer(read('agents/initializer.md')), []);
});

test('negative: an initializer copy whose example lacks {files} is flagged (REQ-018 S4)', () => {
  const copy = read('agents/initializer.md').replace(/("relatedTestsCommand": "[^"]*?) ?\{files\}"/, '$1"');
  assert.deepEqual(WATCH_46.initializer(copy), ['initializer: example has no relatedTestsCommand with {files}']);
});

test('4.6 specifier: MODIFIED and REMOVED requirements name their old-behaviour tests (REQ-005 S1, S3)', () => {
  assert.deepEqual(WATCH_46.specifier(read('agents/specifier.md')), []);
});

test('negative: a specifier copy without the Old-behaviour tests line is flagged (REQ-005 S2)', () => {
  const copy = read('agents/specifier.md').replace(/Old-behaviour tests/g, 'Tests');
  assert.ok(WATCH_46.specifier(copy).includes('specifier: Requirements Format has no "Old-behaviour tests:" line'));
});

test('4.6 specifier: reads the exploration as optional and falls back to Glob/Grep (REQ-006 S1, S2)', () => {
  assert.deepEqual(WATCH_46.specifierExplore(read('agents/specifier.md')), []);
});

test('negative: a specifier copy without the Glob/Grep fallback is flagged (REQ-006 S2)', () => {
  const copy = read('agents/specifier.md').replace(/^When the exploration is absent.*$/m, '');
  assert.deepEqual(WATCH_46.specifierExplore(copy), ['specifier has no Glob/Grep fallback when the exploration is absent']);
});

test('4.6 planner: Test plan and Regression watch per task, configured command, empty estimate escalates, no fast-suite shortcut (REQ-007, REQ-008)', () => {
  assert.deepEqual(WATCH_46.planner(read('agents/planner.md')), []);
});

test('negative: a planner copy that uses the full suite instead of tiered selection under 60 seconds is flagged (REQ-008 S2)', () => {
  const copy = `${read('agents/planner.md')}\nWhen the full suite runs under 60 s, skip tiered selection and list the full suite.\n`;
  assert.deepEqual(WATCH_46.planner(copy), ['planner allows a fast-suite shortcut']);
});

test('4.6 implementer: Confirm the plan before the first edit, narrow mismatch, amendments, empty selection widens (REQ-009 S1, S3-S5)', () => {
  assert.deepEqual(WATCH_46.implementerConfirm(read('agents/implementer.md')), []);
});

test('negative: an implementer copy without the Confirm the plan step is flagged (REQ-009 S2)', () => {
  const copy = read('agents/implementer.md').replace(/### Confirm the plan\n[\s\S]*?(?=\n### )/, '');
  assert.deepEqual(WATCH_46.implementerConfirm(copy), ['implementer: no Confirm the plan step']);
});

test('negative: a Confirm the plan step moved below the TDD core card is flagged (REQ-006 S2)', () => {
  const text = read('agents/implementer.md');
  const confirm = /### Confirm the plan\n[\s\S]*?(?=\n### )/.exec(text)[0];
  const copy = text.replace(confirm, '').replace('\n## When you are stuck', `\n${confirm}\n## When you are stuck`);
  assert.deepEqual(WATCH_46.implementerConfirm(copy), ['implementer: no Confirm the plan step']);
});

test('negative: implementerSubsection throws when the TDD core card heading is missing (REQ-006 S3)', () => {
  const copy = read('agents/implementer.md').replace('## TDD core card', '## Loop');
  assert.throws(() => WATCH_46.implementerConfirm(copy), /no "## TDD core card" heading/);
});

test('negative: an implementer copy whose watch-mismatch question recommends no option is flagged', () => {
  const copy = read('agents/implementer.md').replace(/"accept the implementer's proposed corrected disposition list"/g, 'an option');
  assert.deepEqual(WATCH_46.implementerConfirm(copy), ['implementer: watch-mismatch does not recommend accepting the proposed corrected disposition list']);
});

test('4.6 implementer: out-of-watch failure returns needs_input with "treat it as keep: fix the code" recommended (REQ-011 S1-S5)', () => {
  assert.deepEqual(WATCH_46.implementerOutOfWatch(read('agents/implementer.md')), []);
});

test('negative: an implementer copy without the out-of-watch rule is flagged (REQ-011 S6)', () => {
  const copy = read('agents/implementer.md').replace(/### Regression watch\n[\s\S]*?(?=\n##)/, '');
  assert.deepEqual(WATCH_46.implementerOutOfWatch(copy), ['implementer: no out-of-watch rule']);
});

test('4.6 verifier: test-diff check with keep CRITICAL, ambiguous WARNING, old-behaviour coverage and watch results (REQ-016 S1-S4)', () => {
  assert.deepEqual(WATCH_46.verifier(read('agents/verifier.md')), []);
});

test('negative: a verifier copy without the watch-result rule is flagged (REQ-016 S1)', () => {
  const copy = read('agents/verifier.md').replace(/^- .*watch result.*$/m, '');
  assert.deepEqual(WATCH_46.verifier(copy), [
    'verifier: missing watch result is not WARNING',
    'verifier: failing non-baseline watch is not CRITICAL',
  ]);
});

test('4.6 loop cap: one needs_input round per task per cause, then blocked; unattended takes keep; relaunch carries the record (REQ-015, REQ-013 S3)', () => {
  assert.deepEqual(WATCH_46.loopCap(read('skills/coordinating-apply/SKILL.md')), []);
});

test('negative: coordinating-apply without the needs_input cap is flagged (REQ-015 S5)', () => {
  const copy = read('skills/coordinating-apply/SKILL.md').replace(/^Watch questions[\s\S]*?(?=\n\n)/m, '');
  assert.deepEqual(WATCH_46.loopCap(copy), [
    'loop cap: cause is not the question id prefix',
    'loop cap: no one-round-per-task-per-cause cap',
    'loop cap: a second round is not handled as blocked',
    'loop cap: a different cause does not get its own round',
    'loop cap: unattended does not take "treat it as keep: fix the code"',
    'loop cap: unattended does not take the proposed corrected disposition list for a watch mismatch',
    'loop cap: baseline failures are not excluded',
    'loop cap: relaunch does not carry the Answers block and the record',
  ]);
});

test('4.6 debugger: a fix leaves keep-test assertions unchanged or returns needs_input (REQ-017 S1)', () => {
  assert.deepEqual(WATCH_46.debugger(read('agents/debugger.md')), []);
});

test('negative: a debugger copy without the keep-test rule is flagged (REQ-017 S2)', () => {
  const copy = read('agents/debugger.md').split('\n').filter((l) => !/keep tests?/i.test(l)).join('\n');
  assert.deepEqual(WATCH_46.debugger(copy), ['debugger: Rules lack the keep-test rule']);
});

test('4.6 explorer: Test inventory step and section, "none found" with the search (REQ-004 S1, S3)', () => {
  assert.deepEqual(WATCH_46.explorer(read('agents/explorer.md')), []);
});

test('negative: an explorer copy without the Test inventory step is flagged (REQ-004 S2)', () => {
  const copy = read('agents/explorer.md').replace(/Test inventory/g, 'Tests');
  assert.deepEqual(WATCH_46.explorer(copy), [
    'explorer: no Test inventory step in What You Do',
    'explorer: exploration content does not name a Test inventory section',
  ]);
});

const PARTS_46 = ['explorer', 'specifier', 'planner', 'implementer', 'verifier', 'debugger', 'initializer', 'loop cap'];

/** Parts of the 4.6 block with no test titled '4.6 <part>: ...' in this file. */
function missing46Parts(source) {
  const parts = new Set([...source.matchAll(/^test\('4\.6 ([^:'\n]+):/gm)].map((m) => m[1]));
  return PARTS_46.filter((p) => !parts.has(p));
}

test('4.6 block has one assertion per part (REQ-021 S2)', () => {
  assert.deepEqual(missing46Parts(read('tests/structure/practices.test.mjs')), []);
});

// The stash stack is shared by every worktree of a repository: a bare stash or pop can take another session's entry.
const BARE_GIT_STASH = /git stash(?!\s+(push\s+(-u\s+)?-m|apply|list|drop|show)\b)/;

/** `file: line` for each runtime line that recommends a git stash without a tag, or a pop. */
function bareGitStashProblems(files, readFile) {
  return files.flatMap((f) => readFile(f).split('\n')
    .filter((line) => BARE_GIT_STASH.test(line))
    .map((line) => `${f}: ${line.trim()}`));
}

test('runtime md never recommends a bare git stash or git stash pop', () => {
  assert.deepEqual(bareGitStashProblems(listRuntimeMd(), read), []);
});

test('negative: a bare git stash or git stash pop in runtime md is flagged, a tagged push and apply by sha are not', () => {
  const docs = {
    'bare.md': 'Set the code aside (`git stash`) and bring it back later.',
    'pop.md': 'Restore it with `git stash pop`.',
    'tagged.md': 'Use `git stash push -u -m rw-1`, then `git stash apply <sha>`.',
  };
  assert.deepEqual(bareGitStashProblems(Object.keys(docs), (f) => docs[f]), [
    'bare.md: Set the code aside (`git stash`) and bring it back later.',
    'pop.md: Restore it with `git stash pop`.',
  ]);
});
