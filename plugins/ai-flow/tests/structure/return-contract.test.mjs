// Implementer return contract and per-task loop (REQ-009 S1/S4, REQ-005 S2, design D-7/D-8).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { PLUGIN_ROOT } from '../lib/plugin-files.mjs';
import { cap, sectionText as section } from '../lib/budgets.mjs';

const IMPLEMENTER = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/implementer.md'), 'utf8');

const EVIDENCE_FIELDS = [
  'task', 'mode', 'test_files', 'red.command', 'red.failing', 'red.after_test_write',
  'red_before_impl', 'green.summary', 'na_reason', 'verify_command', 'dispositions',
  'watch.command', 'watch.tier', 'watch.result', 'out_of_watch', 'count_delta', 'flaky',
];

const TEMP_COPY_WITHOUT_GIT = /temp(orary)? copy[^.\n]*git|git[^.\n]*temp(orary)? copy/i;

const CARD = 'TDD core card';
const CARD_WORD_LIMIT = cap('tdd-card');

export function checkImplementer(text) {
  const p = [];
  const ret = section(text, 'Return Contract');
  for (const f of EVIDENCE_FIELDS) if (!ret.includes(f)) p.push(`Return Contract missing tdd_evidence field ${f}`);
  if (!/both modes/i.test(ret)) p.push('watch fields are not required in both modes');
  const card = section(text, CARD);
  const words = card.trim().split(/\s+/).filter(Boolean).length;
  if (!card.trim()) p.push(`no ${CARD}`);
  if (words > CARD_WORD_LIMIT) p.push(`${CARD} has ${words} words (max ${CARD_WORD_LIMIT})`);
  if (!/before creating any production file, stub or export/i.test(card)) p.push('card lacks the failing-test-first rule');
  if (!/own Bash call/i.test(card)) p.push('card lacks the separate Bash call rule');
  if (!/invert the expectation or stash the implementation/i.test(card)) p.push('card lacks the passing-test proof rule');
  if (!TEMP_COPY_WITHOUT_GIT.test(card)) p.push('card lacks the temp-copy restore when git is unavailable');
  if (!/update\(REQ-x\)[^.\n]*expectation first/i.test(card)) p.push('card lacks the update-first rule');
  if (!/keep test[^.\n]*fix the code/i.test(card)) p.push('card lacks the keep-means-fix-code rule');
  if (!/remove\(REQ-x\)/.test(card)) p.push('card lacks the remove-deletes rule');
  if (!/regression watch/i.test(card)) p.push('card lacks the watch-at-every-GREEN rule');
  if (!/import, syntax or setup error is not red/i.test(card)) p.push('card lacks the wrong-reason rule');
  if (!/RED: <command> -> "<failing assertion line>"; GREEN: <n>\/<n> pass/.test(card)) p.push('card lacks the evidence format');
  if (!/tdd-protocol\.md`[^\n]*§11/.test(card)) p.push('card lacks the guide trigger for §11');
  if (!/Test plan/.test(section(text, 'Working a Task'))) p.push('implementer does not read the task Test plan');
  if (/Batch Scoping/i.test(text)) p.push('multi-task Batch Scoping section present');
  if (!/the one task in the launch prompt/i.test(text)) p.push('scope is not "the one task in the launch prompt"');
  if (!/blocked_reason/.test(text) || !/3 failed fix attempts/i.test(text)) p.push('no blocked return after 3 failed fix attempts');
  const stripped = text.replace(/the coordinator launches[^.\n]*/gi, '');
  if (/launch.*debugger|flow-debug/i.test(stripped)) p.push('implementer launches or escalates to the debugger itself');
  return p;
}

test('implementer Return section names every tdd_evidence field (REQ-009 S1)', () => {
  const ret = section(IMPLEMENTER, 'Return Contract');
  for (const f of EVIDENCE_FIELDS) assert.ok(ret.includes(f), `missing ${f}`);
  assert.deepEqual(checkImplementer(IMPLEMENTER).filter((m) => /both modes/.test(m)), []);
});

test('negative: an implementer Return without watch.tier is flagged (REQ-012 S2)', () => {
  const bad = IMPLEMENTER.replace(/watch\.tier/g, 'watch');
  assert.ok(checkImplementer(bad).includes('Return Contract missing tdd_evidence field watch.tier'));
});

test('negative: an implementer Return without count_delta is flagged (REQ-057 S2)', () => {
  const bad = IMPLEMENTER.replace(/count_delta/g, 'delta');
  assert.notEqual(bad, IMPLEMENTER);
  assert.deepEqual(checkImplementer(bad), ['Return Contract missing tdd_evidence field count_delta']);
});

test('negative: an implementer Return without flaky is flagged (REQ-064 S1)', () => {
  const ret = section(IMPLEMENTER, 'Return Contract');
  const bad = IMPLEMENTER.replace(ret, ret.replace(/flaky/g, 'unstable'));
  assert.notEqual(bad, IMPLEMENTER);
  assert.deepEqual(checkImplementer(bad), ['Return Contract missing tdd_evidence field flaky']);
});

test('implementer has a TDD core card of at most 240 words with its rules (REQ-001 S1)', () => {
  const problems = checkImplementer(IMPLEMENTER).filter((m) => /card/.test(m));
  assert.deepEqual(problems, []);
});

test('implementer has no Per-task loop heading (REQ-001 S2)', () => {
  assert.doesNotMatch(IMPLEMENTER, /^## Per-task loop/m);
});

test('negative: an implementer copy without the TDD core card heading is flagged (REQ-001 S6)', () => {
  const bad = IMPLEMENTER.replace(/^## TDD core card\s*$/m, '## Loop');
  assert.ok(checkImplementer(bad).includes('no TDD core card'));
});

/** The implementer with only its card body passed through `edit`. */
const withCard = (edit) => {
  const card = section(IMPLEMENTER, CARD);
  return IMPLEMENTER.replace(card, () => edit(card));
};

test('negative: a card copy without the wrong-reason rule is flagged (REQ-001 S5)', () => {
  const bad = withCard((card) => card.replace(/An import, syntax or setup error is not red yet/i, 'Any failure counts'));
  assert.ok(checkImplementer(bad).includes('card lacks the wrong-reason rule'));
});

test('negative: a card copy without the evidence format line is flagged (REQ-002 S2)', () => {
  const bad = withCard((card) => card.replace(/`RED: [^`]*`/, 'the RED and GREEN output'));
  assert.ok(checkImplementer(bad).includes('card lacks the evidence format'));
});

test('negative: a card copy whose guide pointer drops §11 is flagged (REQ-002 S4)', () => {
  const bad = withCard((card) => card.replace(/ \(§11\)/g, ''));
  assert.ok(checkImplementer(bad).includes('card lacks the guide trigger for §11'));
});

test('implementer scope is the one task in the launch prompt (REQ-005 S2)', () => {
  assert.deepEqual(checkImplementer(IMPLEMENTER).filter((m) => /scope|Batch Scoping/.test(m)), []);
});

test('implementer returns blocked after 3 failed attempts and never launches the debugger (REQ-009 S4)', () => {
  assert.deepEqual(checkImplementer(IMPLEMENTER).filter((m) => /blocked|debugger/.test(m)), []);
});

test('negative: a copy without the failing-test rule fails the card check', () => {
  const bad = IMPLEMENTER.replace(/before creating any production file, stub or export/gi, 'eventually');
  assert.ok(checkImplementer(bad).some((m) => /failing-test-first/.test(m)));
});

test('implementer reads the task Test plan while working a task (REQ-002 S1)', () => {
  assert.deepEqual(checkImplementer(IMPLEMENTER).filter((m) => /Test plan/.test(m)), []);
});

test('negative: a card copy without the update-first line is flagged (REQ-010 S2)', () => {
  const bad = IMPLEMENTER.replace(/update\(REQ-x\)[^.\n]*expectation first/gi, 'For an updated test, edit it');
  assert.ok(checkImplementer(bad).includes('card lacks the update-first rule'));
});

test('negative: a card copy without the regression watch is flagged (REQ-010 S1)', () => {
  const bad = withCard((card) => card.replace(/regression watch/gi, 'tests'));
  assert.ok(checkImplementer(bad).includes('card lacks the watch-at-every-GREEN rule'));
});

test('negative: a card copy above 240 words is flagged (REQ-010 S3)', () => {
  const padding = Array.from({ length: 60 }, () => 'word').join(' ');
  const bad = IMPLEMENTER.replace(/^## TDD core card\s*$/m, `## TDD core card\n\n${padding}\n`);
  assert.ok(checkImplementer(bad).some((m) => /TDD core card has \d+ words \(max 240\)/.test(m)));
});

test('negative: a card copy whose only way to set the implementation aside is git stash is flagged', () => {
  const card = section(IMPLEMENTER, CARD);
  const gitOnly = card.replace(/ \(a temp(orary)? copy[^)]*\)/i, '');
  assert.ok(gitOnly !== card, 'the card has no temp-copy parenthetical to remove');
  const bad = IMPLEMENTER.replace(card, () => gitOnly);
  assert.ok(checkImplementer(bad).includes('card lacks the temp-copy restore when git is unavailable'));
});

test('negative: a copy that escalates to the debugger itself is reported', () => {
  const bad = IMPLEMENTER + '\nIf stuck, launch the debugger.\n';
  assert.ok(checkImplementer(bad).some((m) => /debugger/.test(m)));
});

export function evidenceSaveProblems(text) {
  const p = [];
  const tracking = section(text, 'Progress Tracking');
  if (!/flow\/\{change-name\}\/apply-evidence-\{task_id\}/.test(tracking)) p.push('implementer does not save tdd_evidence to apply-evidence-{task_id}');
  if (!/JSON/.test(tracking) || !/verbatim/i.test(tracking)) p.push('apply-evidence is not the tdd_evidence JSON verbatim');
  if (!/dispositions/.test(tracking)) p.push('apply-evidence does not keep the dispositions');
  return p;
}

test('implementer saves its tdd_evidence JSON verbatim to apply-evidence-{task_id} (REQ-012 S1)', () => {
  assert.deepEqual(evidenceSaveProblems(IMPLEMENTER), []);
});

test('negative: an implementer copy that saves a prose summary to apply-evidence is flagged (REQ-012 S1)', () => {
  const prose = [
    'After each task, update:',
    '```',
    'Topic key: flow/{change-name}/apply-progress',
    'Content: Task {batch.number}: {status}, Batch {n}: {state}, Overall: {n}/{total} complete',
    '```',
    '',
    'Also save a short summary to flow/{change-name}/apply-evidence-{task_id}.',
    '',
  ].join('\n');
  const tracking = section(IMPLEMENTER, 'Progress Tracking');
  const bad = IMPLEMENTER.replace(tracking, () => `\n\n${prose}\n`);
  assert.deepEqual(evidenceSaveProblems(bad), [
    'apply-evidence is not the tdd_evidence JSON verbatim',
    'apply-evidence does not keep the dispositions',
  ]);
});

// ---- Envelope v2 (REQ-017 S1, REQ-005 S1, REQ-004 S2; design D-10/D-11; plan R3) ----

const ENVELOPE_FIELDS = ['status', 'executive_summary', 'artifacts', 'next_recommended', 'risks', 'open_questions', 'blocked_reason', 'evidence'];
const STATUS_ENUM = ['ok', 'partial', 'needs_input', 'blocked', 'error'];
const OPEN_QUESTION_FIELDS = ['id', 'question', 'why', 'options', 'recommended', 'blocking'];
const STATE_FIELDS = ['gates', 'pending_questions', 'routing_log', 'approved_spec', 'spec_errata', 'attempts'];
const QA_VERIFY_STATE_FIELDS = ['deployed_sha', 'deploy_run', 'rounds', 'verdict'];

const CONTRACT = fs.readFileSync(path.join(PLUGIN_ROOT, 'skills/_shared/persistence-contract.md'), 'utf8');
const CONVENTION = fs.readFileSync(path.join(PLUGIN_ROOT, 'skills/_shared/engram-convention.md'), 'utf8');

/** The names on the line "Envelope fields: `a`, `b`, ..." of a doc. */
const envelopeFieldList = (text) => {
  const line = text.split('\n').find((l) => /^Envelope fields:/.test(l));
  return line ? [...line.matchAll(/`([a-z_]+)`/g)].map((m) => m[1]) : [];
};

export function checkContract(text) {
  const p = [];
  const got = envelopeFieldList(text);
  if (JSON.stringify(got) !== JSON.stringify(ENVELOPE_FIELDS)) p.push(`persistence-contract envelope fields are [${got}]`);
  if (!new RegExp(`status\\W+${STATUS_ENUM.join('\\W+')}`).test(text)) p.push('status enum is not ok | partial | needs_input | blocked | error');
  if (/\bwarning\b[^\n]*\bfailed\b|"ok \| warning/.test(text)) p.push('stale status enum (warning/failed)');
  for (const f of OPEN_QUESTION_FIELDS) if (!new RegExp(`\\b${f}\\b`).test(text)) p.push(`open_questions shape lacks ${f}`);
  if (!/blocked_reason[^\n]*(required|must)[^\n]*blocked|blocked[^\n]*blocked_reason[^\n]*required/i.test(text)) p.push('blocked_reason is not required when status is blocked');
  if (!/evidence\.tdd_evidence/.test(text)) p.push('tdd_evidence location is not fixed at evidence.tdd_evidence');
  if (!/not (in )?(a )?(markdown|prose)|never[^\n]*(markdown|prose)/i.test(text)) p.push('does not forbid tdd_evidence in prose or a markdown block');
  if (/AskUserQuestion/.test(text)) p.push('mentions AskUserQuestion (subagents never ask the user)');
  return p;
}

export function checkConvention(text) {
  const p = [];
  const got = envelopeFieldList(text);
  if (JSON.stringify(got) !== JSON.stringify(ENVELOPE_FIELDS)) p.push(`engram-convention envelope fields are [${got}]`);
  for (const f of STATE_FIELDS) if (!text.includes(f)) p.push(`state section lacks ${f}`);
  for (const w of ['coordinator', 'proposer', 'archivist']) if (!new RegExp(`\\b${w}\\b`).test(text)) p.push(`state writers lack the ${w}`);
  const qaVerify = text.match(/`qa_verify`[^\n]*/)?.[0] ?? '';
  for (const f of QA_VERIFY_STATE_FIELDS) if (!new RegExp(`\\b${f}\\b`).test(qaVerify)) p.push(`state lacks qa_verify.${f}`);
  if (!/`awaiting-qa-deploy`/.test(text)) p.push('state lacks current_phase awaiting-qa-deploy');
  if (!/`ready-in-qa`/.test(text)) p.push('state lacks status ready-in-qa');
  if (!/gates[^\n]*`qa-verify`/.test(text)) p.push('state lacks gate qa-verify');
  return p;
}

test('persistence-contract defines the v2 envelope with a single tdd_evidence location (REQ-017 S1, REQ-005 S1)', () => {
  assert.deepEqual(checkContract(CONTRACT), []);
});

test('engram-convention lists the same envelope fields as persistence-contract (REQ-017 S1)', () => {
  assert.deepEqual(envelopeFieldList(CONVENTION), envelopeFieldList(CONTRACT));
  assert.deepEqual(envelopeFieldList(CONVENTION), ENVELOPE_FIELDS);
});

test('engram-convention state adds gates, pending_questions, routing_log and keeps the writers (REQ-004 S2)', () => {
  assert.deepEqual(checkConvention(CONVENTION), []);
});

test('negative: an engram-convention copy without qa_verify.rounds is flagged naming the field (REQ-027 S2)', () => {
  const bad = CONVENTION.replace(/`qa_verify`[^\n]*/, (line) => line.replace(/\brounds\b/g, 'tries'));
  assert.deepEqual(checkConvention(bad), ['state lacks qa_verify.rounds']);
});

test('negative: an engram-convention copy without approved_spec is flagged (REQ-060 S1)', () => {
  const bad = CONVENTION.replace(/approved_spec/g, 'spec_ok');
  assert.notEqual(bad, CONVENTION);
  assert.deepEqual(checkConvention(bad), ['state section lacks approved_spec']);
});

test('persistence-contract gives subagents no AskUserQuestion instruction (REQ-005 S1)', () => {
  assert.ok(!/AskUserQuestion/.test(CONTRACT));
});

test('the implementer example puts tdd_evidence at evidence.tdd_evidence, matching the contract', () => {
  assert.match(IMPLEMENTER, /evidence\.tdd_evidence/);
});

test('negative: a contract without blocked_reason fails', () => {
  const bad = CONTRACT.replace(/blocked_reason/g, 'blocked_note');
  assert.ok(checkContract(bad).some((m) => /blocked_reason|envelope fields/.test(m)));
});

// Explorer: question rounds go through open_questions (REQ-004 S1/S2, REQ-017 S1, REQ-021 S1, design D-6).
const EXPLORER = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/explorer.md'), 'utf8');

export function checkExplorer(text) {
  const p = [];
  const ret = section(text, 'Return Contract');
  if (/AskUserQuestion/.test(text)) p.push('mentions AskUserQuestion (subagents never ask the user)');
  if (!/open_questions/.test(ret) || !/persistence-contract\.md/.test(ret)) p.push('Return section lacks open_questions or the shared envelope');
  if (!/needs_input/.test(text) || !/blocking/.test(text)) p.push('no needs_input return with blocking questions');
  if (!/quick scan/i.test(text)) p.push('questions do not follow a quick scan');
  if (!/recommended option/i.test(text)) p.push('no rule to proceed on the recommended option');
  if (!/readiness/i.test(text) || !/non-blocking|blocking[^\n]*false/i.test(text)) p.push('readiness question is not returned as an open question');
  if (!/flow\/\{change-name\}\/brainstorm/.test(text)) p.push('brainstorm topic key missing');
  return p;
}

test('return contract: agents/explorer.md mentions open_questions and the shared envelope (REQ-004 S2, REQ-017 S1)', () => {
  assert.deepEqual(checkExplorer(EXPLORER).filter((m) => /Return section/.test(m)), []);
});

test('explorer returns approaches + a readiness question as open_questions (REQ-004 S1, REQ-021 S1)', () => {
  assert.deepEqual(checkExplorer(EXPLORER), []);
});

test('negative: an explorer copy that says "use AskUserQuestion" is flagged (REQ-004 S1)', () => {
  const bad = `${EXPLORER}\nUse AskUserQuestion to ask the user.\n`;
  assert.ok(checkExplorer(bad).some((m) => /AskUserQuestion/.test(m)));
});

// Proposer: blocking questions come back before anything is written (REQ-004 S1/S2, REQ-017 S1, REQ-021 S1, design D-6).
const PROPOSER = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/proposer.md'), 'utf8');

export function checkProposer(text) {
  const p = [];
  const ret = section(text, 'Return Contract');
  if (/AskUserQuestion/.test(text)) p.push('mentions AskUserQuestion (subagents never ask the user)');
  if (!/open_questions/.test(ret) || !/persistence-contract\.md/.test(ret)) p.push('Return section lacks open_questions or the shared envelope');
  if (!/needs_input/.test(text) || !/blocking/.test(text)) p.push('no needs_input return with blocking questions');
  if (!/before writing/i.test(text)) p.push('questions are not returned before writing the proposal');
  if (!/recommended option/i.test(text)) p.push('no rule to proceed on the recommended option');
  if (!/brainstorm[\s\S]{0,200}OPTIONAL|OPTIONAL[\s\S]{0,200}brainstorm/.test(text)) p.push('brainstorm is not optional');
  return p;
}

test('return contract: agents/proposer.md mentions open_questions and the shared envelope (REQ-004 S2, REQ-017 S1)', () => {
  assert.deepEqual(checkProposer(PROPOSER).filter((m) => /Return section/.test(m)), []);
});

test('proposer returns needs_input before writing when a question is blocking (REQ-004 S1, REQ-021 S1)', () => {
  assert.deepEqual(checkProposer(PROPOSER), []);
});

test('negative: a proposer copy that says "use AskUserQuestion" is flagged (REQ-004 S1)', () => {
  const bad = `${PROPOSER}\nUse AskUserQuestion to ask the user.\n`;
  assert.ok(checkProposer(bad).some((m) => /AskUserQuestion/.test(m)));
});

// Specifier and designer: envelope v2, no questions to the user, no instruction to ask (REQ-004 S2, REQ-017 S1, REQ-011).
const SPECIFIER = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/specifier.md'), 'utf8');
const DESIGNER = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/designer.md'), 'utf8');

export function checkSpecDesign(text, agent) {
  const p = [];
  const ret = section(text, 'Return Contract');
  if (/AskUserQuestion/.test(text)) p.push('mentions AskUserQuestion (subagents never ask the user)');
  if (!/open_questions/.test(ret) || !/persistence-contract\.md/.test(ret)) p.push('Return section lacks open_questions or the shared envelope');
  if (!/needs_input/.test(text) || !/blocking/.test(text)) p.push('no needs_input return with blocking questions');
  if (agent === 'specifier') {
    if (!/RFC 2119/.test(text) || !/MUST \/ SHALL/.test(text)) p.push('RFC 2119 format guidance dropped');
    if (!/blocked_reason/.test(text)) p.push('unapproved proposal does not return blocked with blocked_reason');
  }
  return p;
}

for (const [agent, text] of [['specifier', SPECIFIER], ['designer', DESIGNER]]) {
  test(`return contract: agents/${agent}.md mentions open_questions and the shared envelope (REQ-004 S2, REQ-017 S1)`, () => {
    assert.deepEqual(checkSpecDesign(text, agent).filter((m) => /Return section/.test(m)), []);
  });

  test(`${agent} returns needs_input for blocking questions and never asks the user (REQ-004 S1/S2, REQ-011)`, () => {
    assert.deepEqual(checkSpecDesign(text, agent), []);
  });

  test(`negative: a ${agent} copy that says "use AskUserQuestion" is flagged (REQ-004 S1)`, () => {
    assert.ok(checkSpecDesign(`${text}\nUse AskUserQuestion to ask the user.\n`, agent).some((m) => /AskUserQuestion/.test(m)));
  });
}

test('negative: a specifier copy without the RFC 2119 guidance is flagged (REQ-010 allowlist)', () => {
  const bad = SPECIFIER.replace(/RFC 2119/g, 'keyword').replace(/MUST \/ SHALL/g, 'must');
  assert.ok(checkSpecDesign(bad, 'specifier').some((m) => /RFC 2119/.test(m)));
});

// Planner: per-task RED spec, no src mutation, envelope v2 (REQ-009, REQ-004 S2, REQ-011, REQ-017 S1).
const PLANNER = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/planner.md'), 'utf8');
const TEST_PLAN_FORMS = [/\bkeep\b/, /update\(REQ-x\)/, /remove\(REQ-x\)/, /create\(REQ-x\)/];

/** Text from the start marker up to the end marker (or the end of the text). */
const between = (text, start, end) => {
  const from = text.indexOf(start);
  if (from < 0) return '';
  const to = text.indexOf(end, from + start.length);
  return text.slice(from, to < 0 ? undefined : to);
};

export function checkPlanner(text) {
  const p = [];
  const ret = section(text, 'Return Contract');
  if (/AskUserQuestion/.test(text)) p.push('mentions AskUserQuestion (subagents never ask the user)');
  if (!/open_questions/.test(ret) || !/persistence-contract\.md/.test(ret)) p.push('Return section lacks open_questions or the shared envelope');
  if (!/needs_input/.test(text) || !/blocking/.test(text)) p.push('no needs_input return with blocking questions');
  if (!/each task (must |has to )?(name|state|carr)[^.\n]*test file[^.\n]*test command[^.\n]*expected (RED|failure)/i.test(text)) p.push('task format does not require test file, test command and expected RED message per task');
  if (/temporarily break|mutation check|break (the )?(src|production|code)/i.test(text)) p.push('mentions breaking src to prove a test (mutation by editing src)');
  const proveRedRule = text.split('\n').find((l) => /invert the expectation or stash the implementation/i.test(l)) ?? '';
  if (!TEMP_COPY_WITHOUT_GIT.test(proveRedRule)) p.push('planner prove-RED rule lacks the temp-copy fallback when git is unavailable');
  if (!/Old-behaviour tests/.test(text)) p.push('planner does not take update/remove from the spec Old-behaviour tests lines');
  if (!/cite[^.\n]*MODIFIED or REMOVED/i.test(text)) p.push('update/remove do not cite a MODIFIED or REMOVED requirement');
  const reading = section(text, 'Reading Context');
  if (!/flow\/\{change-name\}\/explore/.test(reading) || !/explor[\s\S]{0,200}OPTIONAL|OPTIONAL[\s\S]{0,200}explor/.test(reading)) {
    p.push('planner does not read the exploration as optional');
  }
  const configuredCommand = text.split('\n').some((l) => l.includes('`relatedTestsCommand`') && l.includes('`.ai-flow.json`') && /\{files\}/.test(l));
  if (!configuredCommand) p.push('planner does not take the tier-1 command from relatedTestsCommand');
  const templates = {
    Standard: between(text, '### Standard Task', '### Task With Tracer'),
    Tracer: between(text, '### Task With Tracer', '## Test Seams'),
  };
  for (const [name, body] of Object.entries(templates)) {
    const hasBlock = /\*\*Test plan:\*\*/.test(body) && TEST_PLAN_FORMS.every((form) => form.test(body));
    if (!hasBlock) p.push(`${name} template lacks the Test plan block`);
    const watch = body.match(/^\*\*Regression watch:\*\*.*$/m)?.[0] ?? '';
    if (![/tier/, /command|files/, /Grep estimate/, /escalation/].every((re) => re.test(watch))) p.push(`${name} template lacks the Regression watch line`);
  }
  if (!/TDD n\/a[^\n]*Test plan|Test plan[^\n]*TDD n\/a/.test(text)) p.push('TDD n/a tasks do not carry a Test plan');
  for (const h of ['Connected Pairs Registry', 'How It Works', 'Registry Format', 'When a Task Has a Tracer Sub-Step']) {
    if (!new RegExp(`^#+ ${h}`, 'm').test(text)) p.push(`Connected Pairs heading missing: ${h}`);
  }
  return p;
}

test('return contract: agents/planner.md mentions open_questions and the shared envelope (REQ-004 S2, REQ-017 S1)', () => {
  assert.deepEqual(checkPlanner(PLANNER).filter((m) => /Return section/.test(m)), []);
});

test('planner requires test file, command and expected RED per task, and never mutates src (REQ-009, REQ-011)', () => {
  assert.deepEqual(checkPlanner(PLANNER), []);
});

test('negative: a planner copy that says "use AskUserQuestion" is flagged (REQ-004 S1)', () => {
  assert.ok(checkPlanner(`${PLANNER}\nUse AskUserQuestion to ask the user.\n`).some((m) => /AskUserQuestion/.test(m)));
});

test('negative: a planner copy that says "temporarily break the src" is flagged (REQ-011, D-8(3))', () => {
  assert.ok(checkPlanner(`${PLANNER}\nTo prove the test, temporarily break the src.\n`).some((m) => /breaking src/.test(m)));
});

test('negative: a planner copy without the temp-copy fallback is flagged', () => {
  const bad = PLANNER.replace(/ \(a temp(orary)? copy[^)]*\)/i, '');
  assert.ok(bad !== PLANNER, 'the planner has no temp-copy parenthetical to remove');
  assert.ok(checkPlanner(bad).includes('planner prove-RED rule lacks the temp-copy fallback when git is unavailable'));
});

test('negative: a planner copy without the per-task RED spec is flagged (REQ-009)', () => {
  const bad = PLANNER.replace(/test file[^.\n]*test command[^.\n]*expected (RED|failure)/gi, 'a test');
  assert.ok(checkPlanner(bad).some((m) => /per task/.test(m)));
});

test('negative: a planner copy that does not cite MODIFIED or REMOVED requirements for update/remove is flagged (REQ-007 S3)', () => {
  const bad = PLANNER.replace(/[^.\n]*Old-behaviour tests[^.\n]*\.?/g, '').replace(/[^.\n]*cite[^.\n]*MODIFIED or REMOVED[^.\n]*\.?/gi, '');
  const problems = checkPlanner(bad);
  assert.ok(problems.includes('planner does not take update/remove from the spec Old-behaviour tests lines'));
  assert.ok(problems.includes('update/remove do not cite a MODIFIED or REMOVED requirement'));
});

test('negative: a planner copy whose Standard template lacks the Test plan block is flagged (REQ-007 S2)', () => {
  const start = PLANNER.indexOf('### Standard Task');
  const end = PLANNER.indexOf('### Task With Tracer');
  const standard = PLANNER.slice(start, end).replace(/\*\*Test plan:\*\*[\s\S]*?\n(?=\*\*TDD Steps)/, '');
  const problems = checkPlanner(PLANNER.slice(0, start) + standard + PLANNER.slice(end));
  assert.ok(problems.includes('Standard template lacks the Test plan block'));
  assert.ok(!problems.includes('Tracer template lacks the Test plan block'));
});

test('negative: a planner copy without the Regression watch line is flagged (REQ-008 S1)', () => {
  const start = PLANNER.indexOf('### Standard Task');
  const end = PLANNER.indexOf('### Task With Tracer');
  const standard = PLANNER.slice(start, end).replace(/^\*\*Regression watch:\*\*.*\n/m, '');
  const problems = checkPlanner(PLANNER.slice(0, start) + standard + PLANNER.slice(end));
  assert.ok(problems.includes('Standard template lacks the Regression watch line'));
  assert.ok(!problems.includes('Tracer template lacks the Regression watch line'));
});

test('negative: a planner copy without the Connected Pairs headings is flagged', () => {
  assert.ok(checkPlanner(PLANNER.replace(/^## Connected Pairs Registry/m, '## Pairs')).some((m) => /Connected Pairs heading/.test(m)));
});

// Verifier: reads tdd_evidence per task, evidence-based verdict, envelope v2 (REQ-009 S3, REQ-011, REQ-004 S2, REQ-017 S1).
const VERIFIER = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/verifier.md'), 'utf8');

export function checkVerifier(text) {
  const p = [];
  const ret = section(text, 'Return Contract');
  if (/AskUserQuestion/.test(text)) p.push('mentions AskUserQuestion (subagents never ask the user)');
  if (!/open_questions/.test(ret) || !/persistence-contract\.md/.test(ret)) p.push('Return section lacks open_questions or the shared envelope');
  if (!/needs_input/.test(text) || !/blocking/.test(text)) p.push('no needs_input return with blocking questions');
  if (!/tdd_evidence/.test(text) || !/apply-evidence-\{task_id\}/.test(text)) p.push('does not read tdd_evidence per task from apply-evidence-{task_id}');
  if (!/tasks? (that )?(is |are )?missing (its |their )?tdd_evidence|missing tdd_evidence/i.test(text)) p.push('does not report tasks missing tdd_evidence');
  if (!/commands/.test(ret) || !/exit/.test(ret) || !/tdd_evidence_checked/.test(ret)) p.push('Return section lacks evidence {commands[{cmd, exit}], tdd_evidence_checked}');
  if (!/evidence/.test(ret)) p.push('Return section lacks evidence');
  if (!/dispositions[^\n]*apply-evidence-\{task_id\}|apply-evidence-\{task_id\}[^\n]*dispositions/.test(text)) p.push('test diff does not read dispositions from apply-evidence-{task_id}');
  const testDiff = section(text, 'Test Diff Check');
  if (!/^## Test Diff Check/m.test(text)) p.push('no Test Diff Check section');
  if (!/keep test[^.\n]*(assertion|deleted)[^.\n]*CRITICAL/i.test(testDiff)) p.push('keep-test assertion change is not CRITICAL');
  if (!/Old-behaviour tests/.test(testDiff)) p.push('MODIFIED/REMOVED requirements are not checked against their old-behaviour tests');
  if (!/amend/i.test(testDiff)) p.push('amended dispositions are not used');
  if (!/mem_get_observation/.test(testDiff) || !/preview/i.test(testDiff)) p.push('apply-evidence is not fetched in full');
  if (!/git diff[^.\n]*yourself|yourself[^.\n]*git diff/i.test(testDiff)) p.push('verifier does not run git diff itself');
  if (!/unavailable/.test(testDiff) || !/error|reason/i.test(testDiff) || !/fall(s|ing)? back[^.\n]*dispositions|dispositions[^.\n]*fall(s|ing)? back/i.test(testDiff)) p.push('no recorded fallback when git is unusable');
  if (!/test_diff/.test(ret)) p.push('Return section lacks evidence.test_diff');
  return p;
}

test('return contract: agents/verifier.md mentions open_questions and the shared envelope (REQ-004 S2, REQ-017 S1)', () => {
  assert.deepEqual(checkVerifier(VERIFIER).filter((m) => /Return section/.test(m)), []);
});

test('verifier reads tdd_evidence per task and reports tasks missing it (REQ-009 S3, REQ-011)', () => {
  assert.deepEqual(checkVerifier(VERIFIER), []);
});

test('negative: a verifier copy that says "use AskUserQuestion" is flagged (REQ-004 S1)', () => {
  assert.ok(checkVerifier(`${VERIFIER}\nUse AskUserQuestion to ask the user.\n`).some((m) => /AskUserQuestion/.test(m)));
});

test('negative: a verifier copy that does not read tdd_evidence is flagged (REQ-009 S3)', () => {
  const bad = VERIFIER.replace(/apply-evidence-\{task_id\}/g, 'apply-progress');
  assert.ok(checkVerifier(bad).some((m) => /per task/.test(m)));
});

test('negative: a verifier copy without tdd_evidence_checked in Return is flagged (REQ-009 S3)', () => {
  assert.ok(checkVerifier(VERIFIER.replace(/tdd_evidence_checked/g, 'checked')).some((m) => /tdd_evidence_checked/.test(m)));
});

test('negative: a verifier copy without the Test Diff Check is flagged (REQ-016 S5)', () => {
  const problems = checkVerifier(VERIFIER.replace(/^## Test Diff Check\s*$[\s\S]*?(?=^## )/m, ''));
  assert.ok(problems.includes('no Test Diff Check section'));
  assert.ok(problems.includes('keep-test assertion change is not CRITICAL'));
});

test('negative: a verifier copy that reads apply-evidence from search previews and takes git state from other evidence is flagged (REQ-016 S1)', () => {
  const testDiff = section(VERIFIER, 'Test Diff Check');
  const withoutGitAndFetchRules = testDiff.replace(/[^.\n]*(mem_get_observation|yourself|unavailable)[^\n]*?\.(?=\s|$)/g, '');
  const problems = checkVerifier(VERIFIER.replace(testDiff, withoutGitAndFetchRules));
  for (const problem of ['apply-evidence is not fetched in full', 'verifier does not run git diff itself', 'no recorded fallback when git is unusable']) {
    assert.ok(problems.includes(problem), `missing problem: ${problem}`);
  }
});

// Archivist and initializer: envelope v2, no questions to the user (REQ-004 S2, REQ-010, REQ-011, REQ-017 S1).
const ARCHIVIST = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/archivist.md'), 'utf8');
const INITIALIZER = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/initializer.md'), 'utf8');

export function checkEnvelopeAgent(text) {
  const p = [];
  const ret = section(text, 'Return Contract');
  if (/AskUserQuestion/.test(text)) p.push('mentions AskUserQuestion (subagents never ask the user)');
  if (!/open_questions/.test(ret) || !/persistence-contract\.md/.test(ret)) p.push('Return section lacks open_questions or the shared envelope');
  if (!/needs_input/.test(text) || !/blocking/.test(text)) p.push('no needs_input return with blocking questions');
  return p;
}

for (const [name, text] of [['archivist', ARCHIVIST], ['initializer', INITIALIZER], ['implementer', IMPLEMENTER]]) {
  test(`return contract: agents/${name}.md mentions open_questions and the shared envelope (REQ-004 S2, REQ-017 S1)`, () => {
    assert.deepEqual(checkEnvelopeAgent(text), []);
  });
  test(`negative: a ${name} copy that says "use AskUserQuestion" is flagged (REQ-004 S1)`, () => {
    assert.ok(checkEnvelopeAgent(`${text}\nUse AskUserQuestion to ask the user.\n`).some((m) => /AskUserQuestion/.test(m)));
  });
  test(`negative: a ${name} copy whose Return ignores the shared envelope is flagged (REQ-017 S1)`, () => {
    assert.ok(checkEnvelopeAgent(text.replace(/persistence-contract\.md/g, 'x.md')).some((m) => /Return section/.test(m)));
  });
}

test('archivist returns blocked with blocked_reason when the change has CRITICAL issues (REQ-011)', () => {
  assert.match(ARCHIVIST, /blocked_reason/);
});

test('initializer does not claim a no-write rule: it writes .ai-flow.json (REQ-011)', () => {
  assert.doesNotMatch(section(INITIALIZER, 'Rules'), /do not create, edit or delete project files/i);
  assert.match(section(INITIALIZER, 'Rules'), /\.ai-flow\.json/);
});

// Debugger: launched by the coordinator with a task id, blocked evidence and the apply-progress key; returns blocked, never escalated
// (REQ-005 supports S3/S4, REQ-010, REQ-011, REQ-017 S1).
const DEBUGGER = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/debugger.md'), 'utf8');

export function checkDebugger(text) {
  const p = checkEnvelopeAgent(text);
  const inputs = section(text, 'Inputs');
  for (const [label, re] of [['task id', /task id/i], ['blocked evidence', /blocked evidence|evidence/i], ['apply-progress key', /apply-progress/]]) {
    if (!re.test(inputs)) p.push(`Inputs section does not name the ${label}`);
  }
  const ret = section(text, 'Return Contract');
  if (!/blocked_reason/.test(ret) || !/escalat/i.test(text)) p.push('Return does not map escalation to status blocked with blocked_reason');
  if (/"status":[^\n]*escalated/.test(ret)) p.push('Return still offers status escalated');
  if (/\b(launch|spawn|start|invoke|delegate to)\b[^.\n]*\b(agent|implementer|subagent)\b/i.test(text.replace(/the coordinator launches[^.\n]*/gi, ''))) p.push('instructs the agent to launch other agents');
  return p;
}

test('return contract: agents/debugger.md mentions open_questions, the shared envelope, its inputs and blocked mapping (REQ-005, REQ-017 S1)', () => {
  assert.deepEqual(checkDebugger(DEBUGGER), []);
});
test('negative: a debugger copy that says "use AskUserQuestion" is flagged (REQ-004 S1)', () => {
  assert.ok(checkDebugger(`${DEBUGGER}\nUse AskUserQuestion to ask the user.\n`).some((m) => /AskUserQuestion/.test(m)));
});
test('negative: a debugger copy whose Return ignores the shared envelope is flagged (REQ-017 S1)', () => {
  assert.ok(checkDebugger(DEBUGGER.replace(/persistence-contract\.md/g, 'x.md')).some((m) => /Return section/.test(m)));
});
test('negative: a debugger copy without the apply-progress key in Inputs is flagged (REQ-005)', () => {
  assert.ok(checkDebugger(DEBUGGER.replace(/apply-progress/g, 'progress')).some((m) => /apply-progress key/.test(m)));
});
test('negative: a debugger copy that returns status escalated is flagged (REQ-005)', () => {
  assert.ok(checkDebugger(DEBUGGER.replace('"status": "ok"', '"status": "ok | escalated"')).some((m) => /escalated/.test(m)));
});
test('negative: a debugger copy that tells it to launch another agent is flagged (REQ-005)', () => {
  assert.ok(checkDebugger(`${DEBUGGER}\nLaunch the implementer agent when the fix is done.\n`).some((m) => /launch other agents/.test(m)));
});

// Implementer de-coercion pass (REQ-010, REQ-011): the description must match the tools allowlist it now has.
test('implementer description does not claim full tool access; it has a tools allowlist (REQ-001, REQ-011)', () => {
  const desc = /^description:\s*(.*)$/m.exec(IMPLEMENTER)?.[1] ?? '';
  assert.doesNotMatch(desc, /full tool access/i);
  assert.match(IMPLEMENTER, /^tools:\s*\S+/m);
});
test('implementer body does not claim full tool access (REQ-011)', () => {
  assert.doesNotMatch(IMPLEMENTER, /full tool access/i);
});

// qa-verifier: shared envelope with the QA evidence, no questions to the user (REQ-018 S1/S2, REQ-019 S3, REQ-041).
const QA_VERIFIER = fs.readFileSync(path.join(PLUGIN_ROOT, 'agents/qa-verifier.md'), 'utf8');
const QA_EVIDENCE_SHAPE = {
  deploy: ['sha', 'run_url', 'status'],
  preflight: ['result', 'violations'],
  'checks[]': ['feature', 'criterion', 'command', 'exit', 'verdict', 'retries'],
  redaction_applied: [],
  verdict: [],
  round: [],
};

/** The `evidence` object of the first json fence in the text, or null when there is none or it does not parse. */
const exampleEvidence = (text) => {
  const fence = /```json\n([\s\S]*?)\n```/.exec(text)?.[1];
  try {
    return fence ? JSON.parse(fence).evidence ?? null : null;
  } catch {
    return null;
  }
};

/** Dotted names of the QA evidence fields the Return example lacks. */
const missingQaEvidence = (evidence) => Object.entries(QA_EVIDENCE_SHAPE).flatMap(([field, subFields]) => {
  const key = field.replace('[]', '');
  const value = field.endsWith('[]') ? evidence[key]?.[0] : evidence[key];
  if (value === undefined) return [field];
  return subFields.filter((s) => value?.[s] === undefined).map((s) => `${field}.${s}`);
});

export function checkQaVerifier(text) {
  const p = [];
  const ret = section(text, 'Return Contract');
  if (/AskUserQuestion/.test(text)) p.push('mentions AskUserQuestion (subagents never ask the user)');
  if (!/open_questions/.test(ret) || !/persistence-contract\.md/.test(ret)) p.push('Return section lacks open_questions or the shared envelope');
  if (!/needs_input/.test(text) || !/blocking/.test(text)) p.push('no needs_input return with blocking questions');
  if (!/blocked_reason/.test(text)) p.push('no blocked_reason');
  const evidence = exampleEvidence(ret);
  if (!evidence) p.push('Return has no json example with an evidence object');
  else for (const f of missingQaEvidence(evidence)) p.push(`Return evidence lacks ${f}`);
  if (!/flow\/\{change-name\}\/qa-verify-report/.test(text)) p.push('no qa-verify-report topic key');
  return p;
}

test('qa-verifier returns the shared envelope with deploy, preflight, checks, redaction_applied, verdict and round (REQ-018 S1, REQ-041 S1)', () => {
  assert.deepEqual(checkQaVerifier(QA_VERIFIER), []);
});

test('negative: a qa-verifier copy without checks[].exit or redaction_applied is flagged naming the field (REQ-018 S2)', () => {
  const problems = checkQaVerifier(QA_VERIFIER.replace(/"exit": [^,}]*,\s*/, '').replace(/"redaction_applied": [^,}]*,\s*/, ''));
  assert.ok(problems.includes('Return evidence lacks checks[].exit'), problems.join('; '));
  assert.ok(problems.includes('Return evidence lacks redaction_applied'), problems.join('; '));
});

test('negative: a qa-verifier copy that says "use AskUserQuestion" is flagged (REQ-019 S3, REQ-041 S2)', () => {
  assert.ok(checkQaVerifier(`${QA_VERIFIER}\nUse AskUserQuestion to ask the user.\n`).includes('mentions AskUserQuestion (subagents never ask the user)'));
});

test('negative: a qa-verifier copy whose Return ignores the shared envelope is flagged (REQ-041 S2)', () => {
  assert.ok(checkQaVerifier(QA_VERIFIER.replace(/persistence-contract\.md/g, 'x.md')).includes('Return section lacks open_questions or the shared envelope'));
});
