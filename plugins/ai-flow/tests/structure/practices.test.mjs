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
    if (!/update[^.\n]*remove[^.\n]*unlisted assertion[^.\n]*WARNING/i.test(testDiff)) p.push('verifier: update, remove and unlisted findings are not WARNING');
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

// ---- 4.8 ----

const QA_REF = '${CLAUDE_PLUGIN_ROOT}/skills/_shared/qa-verification.md';

/** True when one line of `text` matches every pattern. */
const someLine = (text, ...patterns) => text.split('\n').some((l) => patterns.every((re) => re.test(l)));

const QA_DEPLOY_ACTIONS = ['git push', 'git merge', 'git commit', 'gh workflow run', 'gh run rerun', 'gh pr merge'];

/** Body of the `### heading` subsection of `text`, up to the next heading; '' when absent. */
function h3(text, heading) {
  const start = text.indexOf(`### ${heading}\n`);
  if (start === -1) return '';
  const next = text.slice(start + 4).search(/\n#{1,3} /);
  return text.slice(start, next === -1 ? undefined : start + 4 + next);
}

// Scoped to What You Do: the Rules and the Return Contract state the principles, the steps say when each applies.
// qaVerifierNoDeploy is the exception: the ban has no step, it holds for the whole run.
export const QA_48 = {
  qaVerifierMap(text) {
    const steps = h2(text, 'What You Do');
    const p = [];
    if (!someLine(steps, /git show/, /deployed SHA/)) p.push('qa-verifier: map is not read with git show at the deployed SHA');
    if (!someLine(steps, /missing/i, /unparsable/i, /version 1/, /needs_input/, /path/, /SHA/, /(zero|no) checks/i)) p.push('qa-verifier: no missing-map rule');
    if (!/(no|not|never)[^.\n]*working[- ]tree/i.test(steps)) p.push('qa-verifier: no rule against a working-tree fallback');
    return p;
  },
  qaVerifierPreflight(text) {
    const steps = h2(text, 'What You Do');
    const p = [];
    if (!/preflight[^.\n]*before the first request/i.test(steps)) p.push('qa-verifier: no preflight before the first request');
    if (!/host (guard|check)[^.\n]*before each request/i.test(steps)) p.push('qa-verifier: no host check before each request');
    if (!/blocked[^.\n]*naming the rule and the (offending )?host/i.test(steps)) p.push('qa-verifier: a violation does not return blocked naming the rule and host');
    return p;
  },
  qaVerifierDeploy(text) {
    const steps = h2(text, 'What You Do');
    const p = [];
    if (!/confirm[^.\n]*deploy[^.\n]*before[^.\n]*checks/i.test(steps)) p.push('qa-verifier: deploy is not confirmed before checks');
    if (!someLine(steps, /fail/i, /tim(es|ed) out/i, /INCONCLUSIVE, not FAIL/, /blocked/)) p.push('qa-verifier: a failed or timed-out deploy is not INCONCLUSIVE/blocked');
    return p;
  },
  qaVerifierRedaction(text) {
    const steps = h2(text, 'What You Do');
    const p = [];
    if (!/redact[^.\n]*before saving/i.test(steps)) p.push('qa-verifier: no redact-before-save');
    if (!steps.split('\n').some((l) => l.includes(QA_REF) && l.includes('§7'))) p.push('qa-verifier: no READ_REF to the redaction rules (§7)');
    if (!/`env`[^.\n]*`printenv`/.test(steps)) p.push('qa-verifier: no rule against env dumps');
    if (!/`redaction_applied: true`/.test(steps)) p.push('qa-verifier: no redaction_applied');
    return p;
  },
  qaVerifierGap(text) {
    const steps = h2(text, 'What You Do');
    const p = [];
    if (!someLine(steps, /runtime criterion/i, /no feature entry/i, /needs_input/, /naming the criterion/i, /missing map entry/i)) p.push('qa-verifier: an uncovered runtime criterion does not return needs_input naming the criterion and missing entry');
    if (!someLine(steps, /gap/i, /INCONCLUSIVE/, /never PASS/)) p.push('qa-verifier: a gap can still PASS');
    if (!/(do not|never) compose[^.\n]*ad-hoc check/i.test(steps)) p.push('qa-verifier: no ban on ad-hoc checks');
    if (!/without the runtime marker[^.\n]*not checked[^.\n]*not gaps/i.test(steps)) p.push('qa-verifier: non-runtime criteria are not excluded');
    return p;
  },
  qaVerifierMapOnly(text) {
    const steps = h2(text, 'What You Do');
    const p = [];
    if (!someLine(steps, /command/, /URL/, /method/, /headers/, /fixtures/, /from the map entry/)) p.push('qa-verifier: check parts do not come from the map entry');
    if (!/do not invent requests[^.\n]*exploratory requests/i.test(steps)) p.push('qa-verifier: no ban on exploratory requests');
    return p;
  },
  qaVerifierMutates(text) {
    const steps = h2(text, 'What You Do');
    const p = [];
    if (!someLine(steps, /only when its map entry sets `mutates: true`/, /`testDataPrefix`/, /`cleanup`/)) p.push('qa-verifier: no mutates: true + testDataPrefix + cleanup condition');
    if (!/cleanup[^.\n]*before and after[^.\n]*whatever the result/i.test(steps)) p.push('qa-verifier: cleanup does not always run');
    if (!/(missing|lacking)[^.\n]*is not run[^.\n]*INCONCLUSIVE/i.test(steps)) p.push('qa-verifier: an incomplete mutating entry is still run');
    return p;
  },
  qaVerifierIdentity(text) {
    const steps = h2(text, 'What You Do');
    const p = [];
    if (!/Deploy signal[^.\n]*skip[^.\n]*polling/i.test(steps)) p.push('qa-verifier: the Deploy signal does not skip polling');
    if (!/exactly one (status )?confirmation/i.test(steps)) p.push('qa-verifier: the Deploy signal gets no single confirmation');
    if (!/confirmation wins/i.test(steps)) p.push('qa-verifier: a disagreeing confirmation does not win');
    if (!someLine(steps, /signal/i, /another env/i, /blocked/)) p.push('qa-verifier: a signal for another env is not blocked');
    if (!someLine(steps, /required checks/i, /deployed SHA/, /before/i, /blocked naming/i)) p.push('qa-verifier: requireChecks are not confirmed for the deployed SHA');
    if (!someLine(steps, /version probe/i, /mismatch/i, /INCONCLUSIVE/, /blocked/)) p.push('qa-verifier: a version-probe mismatch is not INCONCLUSIVE/blocked');
    if (!/neither[^.\n]*consulted/i.test(steps)) p.push('qa-verifier: required checks and the version probe are not optional');
    if (!someLine(steps, /ancestor check/i, /squash fallback/i, /§4/)) p.push('qa-verifier: the ancestor check and squash fallback of §4 are not followed');
    return p;
  },
  qaVerifierNoDeploy(text) {
    const rules = h2(text, 'Rules');
    const banned = (cmd) => new RegExp(`do not[^.;\n]*\`${cmd}\``, 'i').test(rules);
    const p = QA_DEPLOY_ACTIONS.filter((cmd) => !banned(cmd)).map((cmd) => `qa-verifier: no ban on ${cmd}`);
    if (!/QA is the only environment/i.test(rules)) p.push('qa-verifier: not QA only');
    if (!someLine(rules, /do not ask the user/i, /open_questions/)) p.push('qa-verifier: questions do not go through open_questions');
    return p;
  },
  coordinatorPause(qaDetail) {
    const s = h2(qaDetail, 'Coordinating qa-verify');
    const p = [];
    if (!someLine(s, /verify gate/, /`qa_map`/, /awaiting-qa-deploy/)) p.push('coordinator: no awaiting-qa-deploy state after the verify gate');
    if (!someLine(s, /merge/, /`\/ai-flow:flow-qa-verify`/, /`\/ai-flow:flow-continue`/)) p.push('coordinator: no merge-then-run instruction');
    if (!/no ai-flow agent merges, pushes/i.test(s)) p.push('coordinator: no rule that no agent merges or pushes');
    if (!someLine(s, /(no|without) `qa_map`/i, /`qaVerify`/, /archive/)) p.push('coordinator: no verify -> archive path without qaVerify');
    return p;
  },
  coordinatorProcedure(qaDetail, commands, continueCmd) {
    const s = h2(qaDetail, 'Coordinating qa-verify');
    const proc = h3(s, '`/ai-flow:flow-qa-verify`');
    const p = [];
    if (!proc) p.push('coordinator: no flow-qa-verify procedure');
    if (!someLine(proc, /neither `qa_verify`/, /nor `qa_map`/, /launch nothing/i)) p.push('coordinator: flow-qa-verify launches without qaVerify');
    if (!/verify gate[^.\n]*passed/i.test(proc)) p.push('coordinator: flow-qa-verify does not need a passed verify gate');
    if (!/launch the qa-verifier/.test(proc) || !/QA verification approval gate/.test(proc)) p.push('coordinator: flow-qa-verify does not launch the qa-verifier and present the QA gate');
    if (!/tell the user[^.\n]*`qaVerify` key of `\.ai-flow\.json`[^.\n]*missing/i.test(proc)) p.push('coordinator: missing qaVerify is not reported to the user');
    if (!someLine(s, /flow-continue/, /awaiting-qa-deploy/, /qa-verifier/) || !someLine(s, /ready-in-qa/, /archivist/)) p.push('coordinator: no flow-continue route from awaiting-qa-deploy or ready-in-qa');
    if (!someLine(commands, /`\/ai-flow:flow-qa-verify`/, /`ai-flow:coordinating-qa`/)) p.push('coordinating-commands: flow-qa-verify does not point to ai-flow:coordinating-qa');
    if (!someLine(commands, /awaiting-qa-deploy/, /ready-in-qa/, /`ai-flow:coordinating-qa`/)) p.push('coordinating-commands: flow-continue does not load ai-flow:coordinating-qa from awaiting-qa-deploy');
    if (!someLine(continueCmd, /awaiting-qa-deploy/, /`qa-verifier`/)) p.push('flow-continue: no qa-verifier step from awaiting-qa-deploy');
    if (!someLine(continueCmd, /QA PASS/, /`archivist`/)) p.push('flow-continue: archive is not gated on a QA PASS when qa_verify is set');
    return p;
  },
  unattended(qaDetail) {
    const u = h3(h2(qaDetail, 'QA gate'), 'Unattended');
    const sentences = u.split(/(?<=\.)\s+|\n/);
    const p = [];
    if (!someLine(u, /PASS/, /`AUTO-APPROVED GATE: qa-verify`/)) p.push('unattended: PASS does not print AUTO-APPROVED GATE: qa-verify');
    if (!someLine(u, /PASS/, /ready-in-qa/, /archivist/)) p.push('unattended: PASS does not record ready-in-qa before archive');
    if (!someLine(u, /FAIL/, /`qa_verify\.rounds` < `qa_verify\.max_rounds`/, /`ASSUMED ANSWER: qa-verify Rework`/)) p.push('unattended: FAIL does not rework while rounds < maxRounds');
    if (!someLine(u, /FAIL at the cap/, /status `blocked`/, /`QA BLOCKED: /)) p.push('unattended: FAIL at the cap is not blocked');
    if (!someLine(u, /INCONCLUSIVE/, /status `blocked`/, /`QA BLOCKED: /)) p.push('unattended: INCONCLUSIVE is not blocked');
    const inconclusiveRework = sentences.some((x) => /INCONCLUSIVE/.test(x) && /Rework/.test(x) && !/never[^.\n]*Rework/i.test(x));
    if (inconclusiveRework || !someLine(u, /INCONCLUSIVE/, /never[^.\n]*Rework/i)) p.push('unattended: INCONCLUSIVE may rework');
    if (!someLine(u, /qa-verifier `needs_input`/, /status `blocked`/)) p.push('unattended: qa-verifier needs_input is not blocked');
    if (!someLine(u, /Deploy signal/, /awaiting-qa-deploy/, /end the run/i)) p.push('unattended: no stop at awaiting-qa-deploy without a Deploy signal');
    return p;
  },
  rework(qaDetail) {
    const s = h2(qaDetail, 'QA rework');
    const p = [];
    if (!someLine(s, /FAIL/, /Rework/, /read `flow\/\{change-name\}\/qa-verify-report`/)) p.push('rework: no QA branch reading qa-verify-report');
    if (!someLine(s, /unclear/, /`ai-flow:debugger`/)) p.push('rework: no debugger route when the cause is unclear');
    if (!someLine(s, /otherwise/i, /implementer rework task/, /`ai-flow:coordinating-apply`/)) p.push('rework: no implementer route otherwise');
    if (!/verify -> verify gate -> awaiting-qa-deploy[^\n]*-> qa-verify/.test(s)) p.push('rework: no return path through verify and qa-verify');
    if (!someLine(s, /increment `qa_verify\.rounds`/i, /before/)) p.push('rework: rounds are not incremented');
    if (!someLine(s, /INCONCLUSIVE/, /never starts a QA rework/)) p.push('rework: INCONCLUSIVE is not excluded');
    return p;
  },
  cap(qaDetail) {
    const s = h2(qaDetail, 'QA rework');
    const p = [];
    if (!someLine(s, /at most `qaVerify\.maxRounds` rounds/, /default 2/)) p.push('cap: no maxRounds limit with default 2');
    if (!someLine(s, /blocked/, /latest qa-verify-report/)) p.push('cap: no blocked with the latest qa-verify-report after the cap');
    if (!someLine(s, /per-check retries/i, /do not count/)) p.push('cap: retries are not separated from rounds');
    return p;
  },
  qaBlocked(qaDetail, apply) {
    const b = h2(qaDetail, 'Blocked returns');
    const p = [];
    if (!someLine(b, /`blocked` from the qa-verifier/, /never the debugger/)) p.push('qa blocked: qa-verifier blocked goes to the debugger');
    if (!someLine(b, /archivist/, /QA/, /do not relaunch the archivist/)) p.push('qa blocked: no handling for an archivist QA refusal');
    const blockedPointer = someLine(h2(apply, 'Blocked routing'), /qa-verifier/, /archivist QA refusal/, /`ai-flow:coordinating-qa`/, /not the debugger/);
    const reworkPointer = someLine(h2(apply, 'Rework Protocol'), /QA verification gate/, /`ai-flow:coordinating-qa`/);
    if (!blockedPointer || !reworkPointer) p.push('coordinating-apply: no pointer to coordinating-qa');
    return p;
  },
  archivist(text) {
    const refusals = h2(text, 'Rules').split('\n').filter((l) => /do not archive/i.test(l) && /qa-verify/.test(l) && /return blocked with blocked_reason/.test(l));
    const stated = (re) => refusals.some((l) => re.test(l));
    const p = [];
    if (!stated(/\bFAIL\b/)) p.push('archivist: no QA refusal on FAIL');
    if (!stated(/INCONCLUSIVE/)) p.push('archivist: no QA refusal on INCONCLUSIVE');
    if (!stated(/no qa-verify-report exists/)) p.push('archivist: no refusal without a qa-verify-report');
    if (!stated(/qaVerify/) || !stated(/`qa_verify` without `skipped`/)) p.push('archivist: QA refusal is not conditioned on qaVerify');
    return p;
  },
  verifier(text) {
    const coverage = h2(text, 'QA Map Coverage');
    const ret = h2(text, 'Return Contract');
    const p = [];
    if (!coverage) p.push('verifier: no QA Map Coverage section');
    if (!someLine(coverage, /runtime criterion/, /no feature entry/, /CRITICAL/)) p.push('verifier: an uncovered runtime criterion is not CRITICAL');
    if (!someLine(coverage, /missing map/, /runtime criteria/, /CRITICAL/)) p.push('verifier: a missing map is not CRITICAL');
    if (!someLine(coverage, /only when/, /`qaVerify`/) || !someLine(coverage, /without `qaVerify`/, /skip/)) p.push('verifier: the check is not conditioned on qaVerify');
    if (!['"qa_map"', '"max_rounds"', '"features"', '"uncovered"', '"head_sha"', '"branch"'].every((f) => ret.includes(f))) p.push('verifier: Return lacks evidence.qa_map');
    return p;
  },
  planner(text) {
    const qa = h2(text, 'Runtime Criteria and the Verification Map');
    const p = [];
    if (!qa.includes('`## Runtime Criteria`') || !qa.includes('Runtime criteria: none')) p.push('planner: no Runtime Criteria marker');
    if (!someLine(qa, /Update the verification map for/)) p.push('planner: no verification map update task');
    const conditioned = someLine(qa, /only when/, /`qaVerify`/) && someLine(qa, /without `qaVerify`/i, /no Runtime Criteria/, /no map update task/)
      && someLine(h2(text, 'Rules'), /`qaVerify`/, /verification map update task/);
    if (!conditioned) p.push('planner: QA work is not conditioned on qaVerify');
    if (!someLine(qa, /map update task/, /Test plan/, /Regression watch/) || !someLine(qa, /TDD n\/a: map is config; verified by/)) p.push('planner: the map task has no Test plan, Regression watch or verification');
    return p;
  },
  implementer(text) {
    const rework = implementerSubsection(text, 'Rework: receiving review findings');
    return /qa-verify-report[^.\n]*failing test[^.\n]*reproduc/i.test(rework) ? [] : ['implementer: no reproduce-the-QA-failure-first line'];
  },
  initializer(text) {
    const config = h2(text, '`.ai-flow.json` Configuration');
    const p = [];
    if (!someLine(config, /deploy workflows/i, /\.github\/workflows\/deploy\*\.yml/)) p.push('initializer: no deploy workflow detection');
    const mapOnly = someLine(config, /`qaVerify`/, /only when a verification map file exists/, /verification-map\.\{yaml,yml,json\}/)
      && !someLine(config, /`qaVerify`/, /whenever/, /deploy workflow/);
    if (!mapOnly) p.push('initializer: qaVerify is not limited to an existing map file');
    if (!/(do not|never) (generate|create)[^.\n]*map/i.test(config)) p.push('initializer: no rule against generating a map');
    if (!someLine(config, /existing `qaVerify`/, /keep/i)) p.push('initializer: an existing qaVerify is not kept');
    return p;
  },
};

const qaVerifier = () => read('agents/qa-verifier.md');

/** A copy of `text` without the lines that match `re`; asserts at least one line matched. */
function withoutLines(text, re) {
  const lines = text.split('\n');
  const kept = lines.filter((l) => !re.test(l));
  assert.ok(kept.length < lines.length, `no line matches ${re}`);
  return kept.join('\n');
}

test('4.8 qa-verifier map: read at the deployed SHA with git show; a missing, unparsable or unknown-version map returns needs_input naming path and SHA with zero checks (REQ-007 S1, S2)', () => {
  assert.deepEqual(QA_48.qaVerifierMap(qaVerifier()), []);
});

test('negative: a qa-verifier copy without the missing-map rule is flagged (REQ-007 S4)', () => {
  const copy = withoutLines(qaVerifier(), /unparsable[^\n]*needs_input/i);
  assert.deepEqual(QA_48.qaVerifierMap(copy), ['qa-verifier: no missing-map rule']);
});

test('4.8 qa-verifier preflight: fail-closed before any request, host check before each request, blocked naming the rule and host (REQ-008 S1)', () => {
  assert.deepEqual(QA_48.qaVerifierPreflight(qaVerifier()), []);
});

test('negative: a qa-verifier copy without the preflight is flagged (REQ-008 S5)', () => {
  const copy = withoutLines(qaVerifier(), /^\d+\. [^\n]*preflight/i);
  assert.deepEqual(QA_48.qaVerifierPreflight(copy), [
    'qa-verifier: no preflight before the first request',
    'qa-verifier: no host check before each request',
    'qa-verifier: a violation does not return blocked naming the rule and host',
  ]);
});

test('4.8 qa-verifier deploy: confirmed before checks; a failed or timed-out deploy is INCONCLUSIVE/blocked, not FAIL (REQ-009 S4)', () => {
  assert.deepEqual(QA_48.qaVerifierDeploy(qaVerifier()), []);
});

test('negative: a qa-verifier copy that reports FAIL when the deploy fails is flagged (REQ-009 S5)', () => {
  const text = qaVerifier();
  const deployStep = h2(text, 'What You Do').split('\n').find((l) => /tim(es|ed) out/i.test(l) && /INCONCLUSIVE, not FAIL/.test(l));
  assert.ok(deployStep, 'What You Do has the deploy-failure step');
  const copy = text.replace(deployStep, deployStep.replace('INCONCLUSIVE, not FAIL', 'FAIL'));
  assert.deepEqual(QA_48.qaVerifierDeploy(copy), ['qa-verifier: a failed or timed-out deploy is not INCONCLUSIVE/blocked']);
});

test('4.8 qa-verifier redaction: redact before saving, rule list by READ_REF, no env dumps, redaction_applied (REQ-017 S3)', () => {
  assert.deepEqual(QA_48.qaVerifierRedaction(qaVerifier()), []);
});

test('negative: a qa-verifier copy without redact-before-save is flagged (REQ-017 S4)', () => {
  const copy = qaVerifier().replace(/redact([^.\n]*)before saving/gi, 'keep$1as captured');
  assert.deepEqual(QA_48.qaVerifierRedaction(copy), ['qa-verifier: no redact-before-save']);
});

/** `text` with the first What You Do line matching `lineRe` rewritten by `from` -> `to`; asserts the line exists. */
function withStepEdited(text, lineRe, from, to) {
  const line = h2(text, 'What You Do').split('\n').find((l) => lineRe.test(l));
  assert.ok(line, `What You Do has no line matching ${lineRe}`);
  return text.replace(line, line.replace(from, to));
}

test('4.8 qa-verifier gap: an uncovered runtime criterion is INCONCLUSIVE and returns needs_input naming the criterion and the missing map entry; never PASS, no ad-hoc check; non-runtime criteria are not checked or reported (REQ-013 S1, S3)', () => {
  assert.deepEqual(QA_48.qaVerifierGap(qaVerifier()), []);
});

test('negative: a qa-verifier copy allowing ad-hoc checks for uncovered criteria is flagged (REQ-013 S4)', () => {
  const copy = withStepEdited(qaVerifier(), /ad-hoc check/, /do not compose/i, 'you may compose');
  assert.deepEqual(QA_48.qaVerifierGap(copy), ['qa-verifier: no ban on ad-hoc checks']);
});

test('4.8 qa-verifier map-only: command, URL, method, headers and fixtures come from the map entry; no invented or exploratory requests (REQ-014 S1)', () => {
  assert.deepEqual(QA_48.qaVerifierMapOnly(qaVerifier()), []);
});

test('negative: a qa-verifier copy without the map-only rule is flagged (REQ-014 S3)', () => {
  const copy = withoutLines(qaVerifier(), /from the map entry/);
  assert.deepEqual(QA_48.qaVerifierMapOnly(copy), [
    'qa-verifier: check parts do not come from the map entry',
    'qa-verifier: no ban on exploratory requests',
  ]);
});

test('4.8 qa-verifier mutates: mutates: true with testDataPrefix and cleanup, cleanup always runs; an unmarked mutating method or an incomplete entry is not run (REQ-015 S1, S4)', () => {
  assert.deepEqual(QA_48.qaVerifierMutates(qaVerifier()), []);
});

test('negative: a qa-verifier copy allowing mutating checks without mutates: true is flagged (REQ-015 S5)', () => {
  const copy = withStepEdited(qaVerifier(), /mutates: true/, 'only when its map entry sets `mutates: true`', 'when the check needs it');
  assert.deepEqual(QA_48.qaVerifierMutates(copy), ['qa-verifier: no mutates: true + testDataPrefix + cleanup condition']);
});

test('4.8 qa-verifier identity: a Deploy signal skips polling and gets exactly one confirmation, which wins on disagreement; a signal for another env returns blocked; required checks and the version probe are confirmed before checks (REQ-011 S3, REQ-012 S1, S2)', () => {
  assert.deepEqual(QA_48.qaVerifierIdentity(qaVerifier()), []);
});

test('negative: a qa-verifier copy that trusts the Deploy signal without a confirmation is flagged (REQ-011)', () => {
  const copy = withStepEdited(qaVerifier(), /exactly one/, /but run exactly one status confirmation[^.]*/, 'and trust it');
  assert.deepEqual(QA_48.qaVerifierIdentity(copy), ['qa-verifier: the Deploy signal gets no single confirmation']);
});

test('4.8 qa-verifier no deploy: no git push, merge or commit, gh workflow run, gh run rerun or gh pr merge; QA only; questions via open_questions (REQ-019 S1)', () => {
  assert.deepEqual(QA_48.qaVerifierNoDeploy(qaVerifier()), []);
});

test('negative: a qa-verifier copy that may re-run a failed deploy is flagged (REQ-019 S1)', () => {
  const text = qaVerifier();
  const rule = h2(text, 'Rules').split('\n').find((l) => l.includes('`gh run rerun`'));
  assert.ok(rule, 'Rules ban gh run rerun');
  const copy = text.replace(rule, rule.replace(/`gh workflow run`, `gh run rerun` or `gh pr merge`/, '`gh workflow run` or `gh pr merge`; you may re-run a failed deploy with `gh run rerun`'));
  assert.deepEqual(QA_48.qaVerifierNoDeploy(copy), ['qa-verifier: no ban on gh run rerun']);
});

const qaDetail = () => read('skills/coordinating-qa/SKILL.md');
const commandsDetail = () => read('skills/coordinating-commands/SKILL.md');
const continueCommand = () => read('commands/flow-continue.md');

test('4.8 coordinator pause: after a Proceed verify gate with qa_map in the verifier evidence, state awaiting-qa-deploy and tell the user or orchestrator to merge, then run /ai-flow:flow-qa-verify or /ai-flow:flow-continue; no agent merges or pushes; without qaVerify, verify -> archive (REQ-026 S1, S2)', () => {
  assert.deepEqual(QA_48.coordinatorPause(qaDetail()), []);
});

test('negative: a coordinating-qa copy that goes from verify straight to archive with qaVerify configured is flagged (REQ-026 S4)', () => {
  const text = qaDetail();
  const pause = h2(text, 'Coordinating qa-verify').split('\n').find((l) => /verify gate/.test(l) && /awaiting-qa-deploy/.test(l));
  assert.ok(pause, 'Coordinating qa-verify has the awaiting-qa-deploy step');
  const copy = text.replace(pause, 'After a Proceed verify gate with `qa_map` in the verifier evidence, launch the archivist.');
  assert.deepEqual(QA_48.coordinatorPause(copy), ['coordinator: no awaiting-qa-deploy state after the verify gate']);
});

test('4.8 coordinator procedure: flow-qa-verify needs qaVerify and a passed verify gate, launches qa-verifier and presents the QA gate; without qaVerify it launches nothing and names the missing key; coordinating-commands and flow-continue point to coordinating-qa from awaiting-qa-deploy (REQ-030 S1, S2)', () => {
  assert.deepEqual(QA_48.coordinatorProcedure(qaDetail(), commandsDetail(), continueCommand()), []);
});

test('negative: a flow-qa-verify procedure that launches qa-verifier without qaVerify is flagged (REQ-030 S2)', () => {
  const copy = qaDetail().replace(/launch nothing/i, 'launch the qa-verifier anyway');
  assert.deepEqual(QA_48.coordinatorProcedure(copy, commandsDetail(), continueCommand()), ['coordinator: flow-qa-verify launches without qaVerify']);
});

test('4.8 unattended: PASS prints AUTO-APPROVED GATE: qa-verify, records ready-in-qa, then archive; FAIL reworks while qa_verify.rounds < maxRounds, else blocked; INCONCLUSIVE or blocked stops blocked, never Rework; a qa-verifier needs_input becomes blocked; a run ends at awaiting-qa-deploy unless a Deploy signal is given (REQ-029 S1, REQ-026)', () => {
  assert.deepEqual(QA_48.unattended(qaDetail()), []);
});

test('negative: a coordinating-qa copy where INCONCLUSIVE leads to Rework is flagged (REQ-029 S2)', () => {
  const text = qaDetail();
  const line = h3(h2(text, 'QA gate'), 'Unattended').split('\n').find((l) => /INCONCLUSIVE/.test(l));
  assert.ok(line, 'the Unattended subsection has the INCONCLUSIVE line');
  const copy = text.replace(line, 'INCONCLUSIVE: Rework.');
  assert.ok(QA_48.unattended(copy).includes('unattended: INCONCLUSIVE may rework'));
});

const applyDetail = () => read('skills/coordinating-apply/SKILL.md');

test('4.8 rework: a QA FAIL with Rework reads qa-verify-report, goes to the debugger when the cause is unclear and to an implementer rework task otherwise (loading coordinating-apply for the launch), then verify -> verify gate -> awaiting-qa-deploy -> qa-verify with qa_verify.rounds + 1; INCONCLUSIVE never reworks (REQ-031 S1, S2)', () => {
  assert.deepEqual(QA_48.rework(qaDetail()), []);
});

test('4.8 cap: at most qaVerify.maxRounds QA rework rounds (default 2), then blocked with the latest qa-verify-report as evidence; per-check retries are not rounds (REQ-032 S1, S4)', () => {
  assert.deepEqual(QA_48.cap(qaDetail()), []);
});

test('negative: a coordinating-qa copy without the QA cap is flagged (REQ-032 S3)', () => {
  const copy = withoutLines(qaDetail(), /`qaVerify\.maxRounds`/);
  assert.deepEqual(QA_48.cap(copy), [
    'cap: no maxRounds limit with default 2',
    'cap: no blocked with the latest qa-verify-report after the cap',
    'cap: retries are not separated from rounds',
  ]);
});

test('4.8 qa blocked routing: blocked from the qa-verifier does not go to the debugger; a QA refusal from the archivist is shown as a status and not retried; coordinating-apply points to coordinating-qa for both (REQ-031 S3, REQ-036)', () => {
  assert.deepEqual(QA_48.qaBlocked(qaDetail(), applyDetail()), []);
});

test('negative: a coordinating-apply copy that routes a qa-verifier blocked to the debugger is flagged', () => {
  const apply = applyDetail();
  const pointer = h2(apply, 'Blocked routing').split('\n').find((l) => /qa-verifier/.test(l));
  assert.ok(pointer, 'Blocked routing has the qa-verifier line');
  const copy = apply.replace(pointer, '`blocked` from the qa-verifier: launch ai-flow:debugger at high effort.');
  assert.deepEqual(QA_48.qaBlocked(qaDetail(), copy), ['coordinating-apply: no pointer to coordinating-qa']);
});

const archivist = () => read('agents/archivist.md');

test('4.8 archivist: with qaVerify configured, blocked with blocked_reason when the latest qa-verify verdict is FAIL or INCONCLUSIVE or no qa-verify-report exists; without qaVerify unchanged (REQ-036 S1, S4)', () => {
  assert.deepEqual(QA_48.archivist(archivist()), []);
});

test('negative: an archivist copy that refuses on FAIL but not on INCONCLUSIVE is flagged (REQ-036 S3)', () => {
  const text = archivist();
  assert.match(text, /FAIL or INCONCLUSIVE/);
  const copy = text.replaceAll('FAIL or INCONCLUSIVE', 'FAIL');
  assert.deepEqual(QA_48.archivist(copy), ['archivist: no QA refusal on INCONCLUSIVE']);
});

const verifier = () => read('agents/verifier.md');

test('4.8 verifier: with qaVerify configured every runtime criterion maps to a feature in the branch map; a gap or a missing map is CRITICAL; skipped without qaVerify; evidence.qa_map (REQ-035 S1)', () => {
  assert.deepEqual(QA_48.verifier(verifier()), []);
});

test('negative: a verifier copy without the map-coverage check is flagged (REQ-035 S4)', () => {
  const text = verifier();
  const copy = text.replace(/## QA Map Coverage\n[\s\S]*?(?=\n## )/, '');
  assert.ok(copy !== text, 'verifier.md has a QA Map Coverage section to remove');
  assert.deepEqual(QA_48.verifier(copy), [
    'verifier: no QA Map Coverage section',
    'verifier: an uncovered runtime criterion is not CRITICAL',
    'verifier: a missing map is not CRITICAL',
    'verifier: the check is not conditioned on qaVerify',
  ]);
});

const planner = () => read('agents/planner.md');

test('4.8 planner: with qaVerify configured, a Runtime Criteria section with the marker from qa-verification.md and a verification map update task (Test plan, Regression watch, TDD n/a with verification); without qaVerify neither (REQ-034 S1, S2)', () => {
  assert.deepEqual(QA_48.planner(planner()), []);
});

test('negative: a planner copy without the map-update task is flagged (REQ-034 S3)', () => {
  const copy = withoutLines(planner(), /Update the verification map for/);
  assert.deepEqual(QA_48.planner(copy), ['planner: no verification map update task']);
});

const implementer = () => read('agents/implementer.md');

test('4.8 implementer: a QA failure from qa-verify-report is fixed starting with a failing test that reproduces it (REQ-033 S1)', () => {
  assert.deepEqual(QA_48.implementer(implementer()), []);
});

test('negative: an implementer copy without the QA reproduce-first line is flagged (REQ-033 S3)', () => {
  const copy = withoutLines(implementer(), /qa-verify-report/);
  assert.deepEqual(QA_48.implementer(copy), ['implementer: no reproduce-the-QA-failure-first line']);
});

const initializer = () => read('agents/initializer.md');

test('4.8 initializer: detects deploy workflows, writes qaVerify.map only when a verification map file exists, never generates a map, keeps an existing qaVerify (REQ-022 S1, S2, S4)', () => {
  assert.deepEqual(QA_48.initializer(initializer()), []);
});

test('negative: an initializer copy that writes qaVerify whenever a deploy workflow exists is flagged (REQ-022 S3)', () => {
  const copy = initializer().replace(/Write `qaVerify` only when a verification map file exists[^:]*/, 'Write `qaVerify` whenever a deploy workflow exists');
  assert.notEqual(copy, initializer(), 'no map-only sentence to replace');
  assert.deepEqual(QA_48.initializer(copy), ['initializer: qaVerify is not limited to an existing map file']);
});

const PARTS_48 = ['qa-verifier map', 'qa-verifier preflight', 'qa-verifier deploy', 'qa-verifier redaction', 'qa-verifier gap', 'qa-verifier map-only', 'qa-verifier mutates', 'qa-verifier identity', 'qa-verifier no deploy', 'coordinator pause', 'coordinator procedure', 'unattended', 'rework', 'cap', 'qa blocked routing', 'archivist', 'planner', 'verifier', 'implementer', 'initializer'];

/** Parts of the 4.8 block with no test titled '4.8 <part>: ...' in `source`. */
function missing48Parts(source) {
  const parts = new Set([...source.matchAll(/^test\('4\.8 ([^:'\n]+):/gm)].map((m) => m[1]));
  return PARTS_48.filter((p) => !parts.has(p));
}

test('4.8 block has one assertion per part (REQ-039 S2)', () => {
  assert.deepEqual(missing48Parts(read('tests/structure/practices.test.mjs')), []);
});

// ---- 4.9 ----

const INCONCLUSIVE_RATIONALE = [/not a code fault/i, /\bis an environment problem\b/i];

/** Sentences of `text` that give the reason INCONCLUSIVE gets no rework: an environment problem, not a code fault. */
function inconclusiveRationaleCount(text) {
  return text.split(/(?<=\.)\s+|\n/).filter((s) => INCONCLUSIVE_RATIONALE.some((re) => re.test(s))).length;
}

function inconclusiveDedupeProblems(text) {
  const count = inconclusiveRationaleCount(text);
  return count === 1 ? [] : [`coordinating-qa states the INCONCLUSIVE environment rationale ${count} times`];
}

test('4.9 coordinating-qa states the INCONCLUSIVE environment rationale once (REQ-019 S1)', () => {
  assert.equal(inconclusiveRationaleCount(qaDetail()), 1);
  assert.deepEqual(inconclusiveDedupeProblems(qaDetail()), []);
});

test('negative: a coordinating-qa copy repeating the environment rationale in Blocked returns is flagged (REQ-019 S2)', () => {
  const text = qaDetail();
  const bullet = h2(text, 'Blocked returns').split('\n').find((l) => l.includes('`blocked` from the qa-verifier'));
  assert.ok(bullet, 'Blocked returns has the qa-verifier bullet');
  const copy = text.replace(bullet, `${bullet} A deploy or environment problem is not a code fault.`);
  assert.equal(inconclusiveRationaleCount(copy), inconclusiveRationaleCount(text) + 1);
  assert.deepEqual(inconclusiveDedupeProblems(copy), [`coordinating-qa states the INCONCLUSIVE environment rationale ${inconclusiveRationaleCount(copy)} times`]);
});

const RETRO_TAGS = ['root', 'check', 'hook', 'prose'];
const RETRO_TAG_RE = /\[(root|check|hook|prose)\]/g;

/** The `## Retro` block of an archive report template, up to the next `## ` heading. */
function retroBlock(text) {
  const start = text.indexOf('## Retro');
  if (start === -1) return '';
  const next = text.indexOf('\n## ', start + 1);
  return next === -1 ? text.slice(start) : text.slice(start, next);
}

function archivistRetroProblems(text) {
  const retro = retroBlock(text);
  const problems = [];
  if (!RETRO_TAGS.every((tag) => retro.includes(`[${tag}]`))) problems.push('Retro lacks destination tags');
  if (!/root > check > hook > prose/.test(retro)) problems.push('Retro lacks the order root > check > hook > prose');
  if (!/check:/.test(retro)) problems.push('Retro lacks check:');
  if (!/key:/.test(retro)) problems.push('Retro lacks key:');
  if (!/follow-up/i.test(retro)) problems.push('Retro lacks follow-up');
  return problems;
}

test('archivist Retro requires a destination tag root, check, hook or prose, the order, a check shape and follow-up proposals (REQ-024 S1)', () => {
  assert.deepEqual(archivistRetroProblems(read('agents/archivist.md')), []);
});

test('negative: an archivist copy without the destination tag rule is flagged (REQ-024 S5)', () => {
  const text = read('agents/archivist.md');
  const copy = text.replace(retroBlock(text), retroBlock(text).replace(RETRO_TAG_RE, ''));
  assert.ok(archivistRetroProblems(copy).includes('Retro lacks destination tags'));
});

test('explorer and planner do not require Retro items to be tagged (REQ-024 S6)', () => {
  for (const f of ['agents/explorer.md', 'agents/planner.md']) {
    const md = read(f);
    assert.doesNotMatch(md, RETRO_TAG_RE, f);
    assert.doesNotMatch(md, /tag(ged)?[^.\n]*Retro|Retro[^.\n]*tag/i, f);
  }
});

const RETRO_ITEM_TAG_RE = /^- \[(\w+)\]/;
const TAGS_NEEDING_CHECK = ['root', 'check', 'hook'];

/** List items of a Retro block that lack a known destination tag or a `key:`, or a `check:` shape when the tag needs one. */
function retroItemProblems(retroText) {
  return retroText.split('\n').filter((line) => line.startsWith('- ')).filter((item) => {
    const tag = item.match(RETRO_ITEM_TAG_RE)?.[1];
    if (!RETRO_TAGS.includes(tag) || !/\bkey:/.test(item)) return true;
    return TAGS_NEEDING_CHECK.includes(tag) && !/\bcheck:/.test(item);
  });
}

const TAGGED_RETRO = '## Retro\n- [check] flaky run.sh - key: run-sh-flake - evidence: x - check: run-sh test\n';

test('negative: a Retro with an untagged item flags only that item (REQ-024 S2)', () => {
  assert.deepEqual(retroItemProblems(`${TAGGED_RETRO}- flaky docs - key: flaky-docs\n`), ['- flaky docs - key: flaky-docs']);
});

test('negative: a [check] item without a check shape is flagged; a [prose] item is not (REQ-024 S3)', () => {
  const retro = '## Retro\n- [check] flaky run.sh - key: run-sh-flake - evidence: x\n- [prose] keep notes short - key: short-notes - evidence: y\n';
  assert.deepEqual(retroItemProblems(retro), ['- [check] flaky run.sh - key: run-sh-flake - evidence: x']);
});

test('negative: a Retro item tagged [doc] is flagged (REQ-024 S4)', () => {
  const item = '- [doc] document the floor - key: floor-doc - evidence: x - check: none';
  assert.deepEqual(retroItemProblems(`${TAGGED_RETRO}${item}\n`), [item]);
});

test('negative: a Retro item without key: is flagged (REQ-066 S2)', () => {
  const item = '- [check] flaky run.sh - evidence: x - check: run-sh test';
  assert.deepEqual(retroItemProblems(`## Retro\n${item}\n`), [item]);
});

test('the archivist template example Retro item passes the item checker', () => {
  const retro = retroBlock(read('agents/archivist.md'));
  assert.match(retro, /^- \[check\] .*check:/m);
  assert.deepEqual(retroItemProblems(retro), []);
});
