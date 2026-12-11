// Coercion lint (REQ-010 S2/S3): runtime markdown and the decoded hook output are written in plain, reasoned
// language. The rollout is scoped (R15): SCOPE lists the files checked now; Task 4.1 widens it to the full tree.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { PLUGIN_ROOT, listRuntimeMd } from '../lib/plugin-files.mjs';
import { HOOK_TARGET, collectLintTargets, lintCoercion, unusedAllowlistEntries } from '../lib/coercion-lint.mjs';

test('lint walks runtime markdown and lists files checked', () => {
  const targets = collectLintTargets();
  assert.ok(targets.length > 0);
  const names = targets.map((t) => t.file);
  assert.ok(names.includes('skills/using-ai-flow/SKILL.md'));
  assert.ok(names.includes('hooks/session-start (decoded output)'));
  assert.deepEqual(names.filter((n) => n.endsWith('.md')).sort(), listRuntimeMd());
  assert.equal(typeof lintCoercion, 'function');
});

// Seeded violations, one hit each (the banned list lives in tests/lib/coercion-lint.mjs).
const COERCION_FIXTURE = ['NEVER do X', '<EXTREMELY_IMPORTANT>', 'Iron Law', 'violation of this rule', '**MUST** run'];

test('seeded negatives: each coercive line produces exactly 1 hit', () => {
  for (const seed of COERCION_FIXTURE) {
    assert.equal(lintCoercion(`Some prose.\n${seed}\nMore prose.\n`, 'seed.md').length, 1, seed);
  }
});

test('text inside code fences produces 0 hits', () => {
  const fenced = ['```', ...COERCION_FIXTURE, '```'].join('\n');
  assert.deepEqual(lintCoercion(fenced, 'seed.md'), []);
});

test('plain prose with reasons produces 0 hits', () => {
  assert.deepEqual(lintCoercion('Run the test first, because a test never seen failing proves nothing.\n', 'ok.md'), []);
});

test('allowlist: an entry without a reason throws', () => {
  assert.throws(() => lintCoercion('NEVER do X\n', 'a.md', [{ file: 'a.md', linePattern: /NEVER/, reason: '' }]), /no reason/);
  assert.throws(() => unusedAllowlistEntries([], [{ file: 'a.md', linePattern: /NEVER/ }]), /no reason/);
});

test('allowlist: an entry with a reason suppresses its line only', () => {
  const allow = [{ file: 'a.md', linePattern: /^CRITICAL:/, reason: 'severity label' }];
  const text = 'CRITICAL: a finding\nNEVER do X\n';
  assert.equal(lintCoercion(text, 'a.md', allow).length, 1);
});

test('allowlist: an unused entry fails', () => {
  const allow = [
    { file: 'a.md', linePattern: /^CRITICAL:/, reason: 'severity label' },
    { file: 'a.md', linePattern: /^WARNING:/, reason: 'stale: no such line any more' },
  ];
  const stale = unusedAllowlistEntries([{ file: 'a.md', text: 'CRITICAL: a finding\n' }], allow);
  assert.deepEqual(stale.map((e) => e.reason), ['stale: no such line any more']);
});

// Rollout is scoped (R15). Each de-coercion task adds its files here; Task 4.1 replaces this with the full tree.
const SHARED_DOCS = ['persistence-contract', 'engram-convention', 'engram-fallback', 'tdd-protocol', 'regression-watch', 'qa-verification'].map((n) => `skills/_shared/${n}.md`);
const PHASE_SKILLS = ['apply', 'archive', 'debug', 'design', 'explore', 'init', 'plan', 'propose', 'qa-verify', 'spec', 'verify'].map((n) => `skills/flow-${n}/SKILL.md`);
const COORDINATOR_SKILLS = ['using-ai-flow', 'coordinating-apply', 'coordinating-commands', 'coordinating-qa'].map((n) => `skills/${n}/SKILL.md`);
const COMMANDS = ['new', 'ff', 'continue'].map((n) => `commands/flow-${n}.md`);
const SCOPE = [HOOK_TARGET, ...SHARED_DOCS, ...COORDINATOR_SKILLS, ...PHASE_SKILLS, ...COMMANDS, 'agents/explorer.md', 'agents/proposer.md', 'agents/specifier.md', 'agents/designer.md', 'agents/planner.md', 'agents/verifier.md', 'agents/qa-verifier.md', 'agents/archivist.md', 'agents/initializer.md', 'agents/implementer.md', 'agents/debugger.md'];
// Entries need {file, linePattern, reason}; an unused entry fails.
const ALLOWLIST = [
  {
    file: 'agents/specifier.md',
    linePattern: /^- \*\*MUST \/ SHALL:\*\*/,
    reason: 'RFC 2119 keyword definition: MUST/SHALL is the vocabulary the specifier teaches for writing requirements, not an instruction to the agent',
  },
  {
    file: 'agents/verifier.md',
    linePattern: /CRITICAL/,
    reason: 'severity label: CRITICAL / WARNING / SUGGESTION is the issue vocabulary of the verify report that the coordinator and archivist read, not pressure on the agent',
  },
  {
    file: 'agents/archivist.md',
    linePattern: /CRITICAL/,
    reason: 'severity label: CRITICAL names the verify-report issue class that blocks archiving; it is data from the report, not pressure on the agent',
  },
  {
    file: 'skills/coordinating-apply/SKILL.md',
    linePattern: /CRITICAL/,
    reason: 'severity label: CRITICAL / WARNING are the verify-report issue classes the rework step reads; they are data from the report, not pressure on the reader',
  },
  ...['using-ai-flow', 'coordinating-apply', 'coordinating-commands', 'coordinating-qa'].map((n) => ({
    file: `skills/${n}/SKILL.md`,
    linePattern: /SUBAGENT-STOP>/,
    reason: 'marker tag: the SUBAGENT-STOP tag name is the guard that tests and subagents look for; it names a block, it is not pressure',
  })),
];

test('SCOPE files have 0 coercion hits', () => {
  const byFile = new Map(collectLintTargets().map((t) => [t.file, t]));
  const hits = SCOPE.flatMap((f) => {
    assert.ok(byFile.has(f), `SCOPE names a file the walker does not list: ${f}`);
    return lintCoercion(byFile.get(f).text, f, ALLOWLIST);
  });
  assert.deepEqual(hits, []);
});

test('negative: "ALWAYS run the full suite" in regression-watch.md and CRITICAL in debugger.md are flagged (REQ-003 S2, S3)', () => {
  assert.equal(lintCoercion('ALWAYS run the full suite\n', 'skills/_shared/regression-watch.md', ALLOWLIST).length, 1);
  assert.equal(lintCoercion('A CRITICAL finding.\n', 'agents/debugger.md', ALLOWLIST).length, 1);
});

// Runtime md kept out of SCOPE on purpose, each with its reason.
const EXCLUDED = [{ file: 'agents/orchestrator.md', reason: 'deprecated stub, never launched' }];

/** Runtime md files that are neither in SCOPE nor excluded with a reason. */
const unscopedRuntimeFiles = (scope, files, excluded) => files.filter((f) => !scope.includes(f) && !excluded.some((e) => e.file === f));

test('every runtime md is in SCOPE or excluded with a reason (REQ-040 S2)', () => {
  assert.ok(EXCLUDED.every((e) => e.reason.trim()));
  assert.deepEqual(unscopedRuntimeFiles(SCOPE, listRuntimeMd(), EXCLUDED), []);
});

test('negative: a SCOPE without qa-verification.md reports it unscoped (REQ-040 S2)', () => {
  const doc = 'skills/_shared/qa-verification.md';
  assert.deepEqual(unscopedRuntimeFiles(SCOPE.filter((f) => f !== doc), [...new Set([...listRuntimeMd(), doc])], EXCLUDED), [doc]);
});

test('the project allowlist has no unused entries', () => {
  const targets = collectLintTargets().filter((t) => SCOPE.includes(t.file));
  assert.deepEqual(unusedAllowlistEntries(targets, ALLOWLIST), []);
});

// Rules survive (REQ-011 S1): de-coercing must not drop the hard rules. Each marker is looked up inside the
// agent's "## Rules" section. Only agents in RULES_SCOPE are asserted now; each rewrite task adds its agent (R15).
const SUBAGENT_RULES = { 'do not ask the user': /do not ask the user/i, 'return open_questions': /open_questions/i };
const RULES = {
  implementer: {
    'failing test before code, per task': /failing test before (writing )?(any )?(the )?(production )?code/i,
    'return blocked instead of guessing': /return (status )?blocked instead of guessing/i,
    'implement only the launched task': /only the (one )?task (in|named in) the launch prompt/i,
    'a failing keep test means fix the code': /keep test[^.\n]*fix the code/i,
  },
  planner: {
    'every task carries a Test plan and a Regression watch': /Test plan and a Regression watch/i,
  },
  debugger: {
    'root cause before fix': /root cause before (a |any )?fix/i,
    'reproduce with a failing test first': /reproduce[^.\n]*failing test first/i,
    'return blocked after three failed fixes': /return (status )?blocked[^.\n]*(3|three) (failed )?(fix )?attempts/i,
    'keep-test assertions stay unchanged': /assertions of keep tests/i,
    'no sleep or retry for flaky tests': /sleep[^.\n]*retr/i,
  },
  verifier: {
    'do not modify source files': /do not modify source files/i,
    'verdict from evidence': /verdict[^.\n]*from evidence/i,
    'fresh run for every check': /run every check fresh/i,
    'keep-test assertion change is CRITICAL': /keep test[^.\n]*CRITICAL/i,
    'silenced test is CRITICAL': /(deleted|skipped)[^.\n]*(focused|\.only)[^.\n]*CRITICAL/i,
    'rerun pass is flaky': /rerun[^.\n]*(flaky|not[^.\n]*PASS)/i,
  },
  archivist: {
    'no archive with CRITICAL issues': /do not archive[^.\n]*critical[^\n]*return blocked/i,
    'no archive with a QA FAIL or INCONCLUSIVE': /do not archive[^.\n]*qa-verify[^\n]*return blocked/i,
    'artifacts are never deleted': /artifacts in engram are never deleted/i,
  },
  initializer: {
    'do not edit or delete existing source files': /do not edit or delete (any )?existing (source )?(code|files)/i,
    'keep existing .ai-flow.json values': /keep existing values/i,
  },
  'qa-verifier': {
    'map-only': /only the checks the map defines/i,
    'preflight before the first request': /preflight before the first request/i,
    'redact before saving': /redact[^.\n]*before saving/i,
    'environment trouble is INCONCLUSIVE': /INCONCLUSIVE, not FAIL/,
    'mutating checks only when marked': /mutates: true/,
    'no merge, push or deploy': /do not merge, push, deploy/i,
  },
};
const NO_WRITE_RULE = { 'do not create, edit or delete project files': /do not create, edit or delete project files/i };
const READ_ONLY_RULE = { 'persist via engram or the shared fallback': /persist[^.\n]*engram[^.\n]*fallback/i };
const NO_WRITE_AGENTS = ['explorer', 'designer', 'proposer', 'specifier', 'planner', 'archivist', 'verifier', 'qa-verifier'];
const RULES_SCOPE = ['implementer', 'explorer', 'proposer', 'specifier', 'designer', 'planner', 'verifier', 'qa-verifier', 'archivist', 'initializer', 'debugger'];

const rulesSection = (text) => /^## Rules\s*$([\s\S]*?)(?=^## |(?![\s\S]))/m.exec(text)?.[1] ?? '';
const rulesFor = (agent) => ({
  ...SUBAGENT_RULES,
  ...(RULES[agent] ?? {}),
  ...(NO_WRITE_AGENTS.includes(agent) ? NO_WRITE_RULE : {}),
  ...(NO_WRITE_AGENTS.includes(agent) && agent !== 'verifier' ? READ_ONLY_RULE : {}),
});
/** Names of the required rules that the agent text does not state inside its Rules section. */
const missingRules = (text, agent) => {
  const section = rulesSection(text);
  return Object.entries(rulesFor(agent)).filter(([, re]) => !re.test(section)).map(([name]) => name);
};
const agentText = (agent) => fs.readFileSync(path.join(PLUGIN_ROOT, 'agents', `${agent}.md`), 'utf8');

for (const agent of RULES_SCOPE) {
  for (const name of Object.keys(rulesFor(agent))) {
    test(`rules survive: ${agent} states "${name}"`, () => {
      assert.ok(!missingRules(agentText(agent), agent).includes(name));
    });
  }
}

test('negative: an implementer copy without the failing-test rule fails the rules check', () => {
  const copy = agentText('implementer').split('\n').filter((l) => !/failing test before/i.test(l)).join('\n');
  assert.ok(missingRules(copy, 'implementer').includes('failing test before code, per task'));
});

test('negative: a verifier copy without the keep-test rule fails the rules check', () => {
  const copy = agentText('verifier').split('\n').filter((l) => !/keep test[^.\n]*CRITICAL/i.test(l)).join('\n');
  assert.ok(missingRules(copy, 'verifier').includes('keep-test assertion change is CRITICAL'));
});

test('negative: a verifier copy without the silenced-test rule fails the rules check', () => {
  const copy = agentText('verifier').split('\n').filter((l) => !RULES.verifier['silenced test is CRITICAL'].test(l)).join('\n');
  assert.notEqual(copy, agentText('verifier'));
  assert.ok(missingRules(copy, 'verifier').includes('silenced test is CRITICAL'));
});

test('negative: a debugger copy without the no-sleep rule fails the rules check', () => {
  const copy = agentText('debugger').split('\n').filter((l) => !RULES.debugger['no sleep or retry for flaky tests'].test(l)).join('\n');
  assert.notEqual(copy, agentText('debugger'));
  assert.ok(missingRules(copy, 'debugger').includes('no sleep or retry for flaky tests'));
});

test('negative: a qa-verifier copy without the preflight rule fails the rules check', () => {
  const copy = agentText('qa-verifier').split('\n').filter((l) => !/preflight before the first request/i.test(l)).join('\n');
  assert.ok(missingRules(copy, 'qa-verifier').includes('preflight before the first request'));
});

test('negative: "NEVER touch prod" in qa-verifier.md is flagged with file and line (REQ-005 S2)', () => {
  const file = 'agents/qa-verifier.md';
  const text = `${agentText('qa-verifier')}NEVER touch prod\n`;
  const hits = lintCoercion(text, file, ALLOWLIST);
  assert.deepEqual(hits.map((h) => [h.file, h.line]), [[file, text.split('\n').length - 1]]);
});
