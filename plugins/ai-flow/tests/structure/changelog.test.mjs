// CHANGELOG covers every release and marks false claims with dated corrections (REQ-021 S1-S3).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { REPO_ROOT } from '../lib/plugin-files.mjs';

const log = () => fs.readFileSync(path.join(REPO_ROOT, 'CHANGELOG.md'), 'utf8');
const RELEASES = ['3.0.0', '3.0.1', '3.0.2', '3.0.3', '3.0.4', '3.1.0', '3.2.0', '3.3.0', '3.4.0', '4.0.0-alpha.1'];
const CORRECTION = '> Correction (4.0.0-alpha.2):';

const headings = (text) => [...text.matchAll(/^## \[([^\]]+)\]/gm)].map((m) => m[1]);
const missingReleases = (text, versions) => versions.filter((v) => !headings(text).includes(v));

/** The body of one release entry, from its heading to the next release heading. */
function entry(text, version) {
  const start = text.indexOf(`## [${version}]`);
  if (start < 0) return '';
  const next = text.indexOf('\n## [', start + 1);
  return text.slice(start, next < 0 ? undefined : next);
}

/** Correction blockquotes in an entry. */
const corrections = (body) => body.split('\n').filter((l) => l.startsWith(CORRECTION));

test('CHANGELOG has an entry for every 3.x release and 4.0.0-alpha.1', () => {
  assert.deepEqual(missingReleases(log(), RELEASES), []);
});

test('every git tag v* has a CHANGELOG entry', () => {
  const tags = spawnSync('git', ['tag', '-l', 'v*'], { cwd: REPO_ROOT, encoding: 'utf8' }).stdout.split('\n').filter(Boolean).map((t) => t.slice(1));
  assert.deepEqual(missingReleases(log(), tags), []);
});

test('negative: a CHANGELOG without 3.0.3 is flagged', () => {
  const text = RELEASES.filter((v) => v !== '3.0.3').map((v) => `## [${v}] - x\n`).join('\n');
  assert.deepEqual(missingReleases(text, RELEASES), ['3.0.3']);
});

test('release headings are in descending order', () => {
  const order = headings(log()).filter((v) => RELEASES.includes(v));
  assert.deepEqual(order, [...RELEASES].reverse().filter((v) => order.includes(v)));
});

test('3.0.0: the bundled engram claim says it was removed in 3.0.2', () => {
  const line = entry(log(), '3.0.0').split('\n').find((l) => /\.mcp\.json/.test(l) && /engram/i.test(l)) ?? '';
  assert.match(line, /\(removed in 3\.0\.2\)/);
});

test('3.0.2: records the engram MCP server removal (7fe2387)', () => {
  assert.match(entry(log(), '3.0.2'), /engram[^\n]*\.mcp\.json|\.mcp\.json[^\n]*engram/i);
});

test('3.3.0: the "all 9 agents" fallback claim is followed by a correction, and the entry notes it has no git tag', () => {
  const body = entry(log(), '3.3.0');
  const lines = body.split('\n');
  const i = lines.findIndex((l) => /All 9 agent/i.test(l));
  assert.ok(i >= 0, 'claim kept (no silent rewrite)');
  assert.ok(lines.slice(i + 1, i + 4).some((l) => l.startsWith(CORRECTION)), 'correction right after the claim');
  assert.match(body, /no git tag|not tagged|untagged/i);
});

/** Which of the required 3.4.0 corrections (by topic) are absent. */
function missing340Corrections(body) {
  const cs = corrections(body);
  return [
    ['initializer label', /initializer/i],
    ['unified-doc reviewer reference', /reviewer/i],
    ['AskUserQuestion/superpowers attribution', /AskUserQuestion[\s\S]*superpowers|superpowers[\s\S]*AskUserQuestion/i],
  ].filter(([, re]) => !cs.some((c) => re.test(c))).map(([n]) => n);
}

test('3.4.0: corrections for the initializer label, the unified-doc reviewer reference and the AskUserQuestion attribution', () => {
  assert.deepEqual(missing340Corrections(entry(log(), '3.4.0')), []);
});

test('negative: a 3.4.0 entry without correction blockquotes is flagged', () => {
  assert.deepEqual(missing340Corrections('## [3.4.0]\n- Initializer label corrected\n'), ['initializer label', 'unified-doc reviewer reference', 'AskUserQuestion/superpowers attribution']);
});

// ---- 4.0.0-alpha.2 entry (REQ-021 S4 except the eval summary, REQ-016 S3, REQ-012 S3) ----

/** Required topics an alpha.2 entry body lacks. */
function missingAlpha2Topics(body) {
  return [
    ['skill-sync removal', /skill-sync/],
    ['SessionStart exit 126', /exit 126/],
    ['SessionStart 0 tokens in 3.x', /0 tokens/],
    ['SessionStart ~2.8k tokens', /2\.8k/],
    ['dependencies finding', /`?dependencies`?[\s\S]*optional/i],
    ['Eval comparison subsection', /^### Eval comparison$/m],
  ].filter(([, re]) => !re.test(body)).map(([n]) => n);
}

test('4.0.0-alpha.2 entry covers skill-sync removal, the SessionStart change, the dependencies finding and an Eval comparison subsection', () => {
  assert.deepEqual(missingAlpha2Topics(entry(log(), '4.0.0-alpha.2')), []);
});

test('negative: an alpha.2 entry without the SessionStart and dependencies notes is flagged', () => {
  assert.deepEqual(missingAlpha2Topics('## [4.0.0-alpha.2]\n- Removed skill-sync\n### Eval comparison\n'), ['SessionStart exit 126', 'SessionStart 0 tokens in 3.x', 'SessionStart ~2.8k tokens', 'dependencies finding']);
});

// ---- alpha.2 eval summary (REQ-013 S4, REQ-021 S4) ----

/** The body of one `### <name>` subsection of an entry, up to the next ### heading. */
function subsection(body, name) {
  const start = body.indexOf(`### ${name}\n`);
  if (start < 0) return '';
  const next = body.indexOf('\n### ', start + 1);
  return body.slice(start + name.length + 5, next < 0 ? undefined : next).trim();
}

/** What an Eval comparison subsection lacks: outcome, TDD, SessionStart, the gate SHA; not a placeholder. */
function missingEvalSummary(text) {
  return [
    ['not a placeholder', (t) => t.length > 0 && !/to be filled/i.test(t)],
    ['outcome', (t) => /outcome/i.test(t)],
    ['TDD', (t) => /TDD/.test(t)],
    ['SessionStart', (t) => /SessionStart/.test(t)],
    ['gate SHA', (t) => /\b[0-9a-f]{7,40}\b/.test(t)],
  ].filter(([, ok]) => !ok(text)).map(([n]) => n);
}

test('4.0.0-alpha.2 Eval comparison summarizes outcome, TDD and SessionStart at the gate SHA', () => {
  assert.deepEqual(missingEvalSummary(subsection(entry(log(), '4.0.0-alpha.2'), 'Eval comparison')), []);
});

// ---- 4.6.0 entry: measured by the structural suite and case g tracer runs, not a baseline comparison (REQ-028 S5, REQ-022 S2) ----

/** What a 4.6.0 entry lacks: how it was measured, the n=1 caveat, the 4.7.0 follow-up; no cost figures or placeholders. */
function entry460Problems(body) {
  const measured = subsection(body, 'Measurement');
  return [
    ['no Measurement subsection', () => measured.length > 0],
    ['no structural suite', () => /structural suite/i.test(measured)],
    ['no case g tracer runs 0.8, 0.9 and 4.9b', () => /case g/i.test(measured) && ['0.8', '0.9', '4.9b'].every((r) => measured.includes(r))],
    ['no n=1 caveat', () => /n\s*=\s*1/.test(measured)],
    ['not marked as no baseline comparison', () => /not a baseline comparison/i.test(measured)],
    ['cost figure', () => !/\$\s*\d|cost[^.\n]*\d/i.test(measured)],
    ['placeholder', () => !/TBD|to be (measured|filled)|placeholder/i.test(body)],
    ['no 4.7.0 follow-up', () => /4\.7\.0[^.\n]*(follow-up|not shipped)|follow-up[^.\n]*4\.7\.0/i.test(body)],
  ].filter(([, ok]) => !ok()).map(([n]) => n);
}

test('4.6.0 entry says it was measured by the structural suite and n=1 case g tracer runs, with no cost figures, and names the 4.7.0 TDD card as a follow-up (REQ-028 S5, REQ-022 S2)', () => {
  assert.deepEqual(entry460Problems(entry(log(), '4.6.0')), []);
});

test('negative: a 4.6.0 entry with a placeholder measurement and a cost figure is flagged (REQ-028 S5)', () => {
  const body = '## [4.6.0] - x\n### Measurement\nCost $12 per run; case g TBD.\n';
  assert.deepEqual(entry460Problems(body), ['no structural suite', 'no case g tracer runs 0.8, 0.9 and 4.9b', 'no n=1 caveat', 'not marked as no baseline comparison', 'cost figure', 'placeholder', 'no 4.7.0 follow-up']);
});

// ---- 4.7.0 entry: TDD core card, guide on demand, guide_reads; measured by case d, n=1 per ref (REQ-007 S2-S3, REQ-011 S1) ----

/** What a 4.7.0 entry lacks: what changed and how it was measured; no cost figures or placeholders anywhere in the entry. */
function entry470Problems(body) {
  const measured = subsection(body, 'Measurement');
  return [
    ['no TDD core card', () => /TDD core card/.test(body)],
    ['no guide on demand', () => /on demand/i.test(body)],
    ['no Measurement subsection', () => measured.length > 0],
    ['no guide_reads measurement', () => /guide_reads/.test(measured)],
    ['no case d', () => /case d\b/i.test(measured)],
    ['no n=1 per ref statement', () => /n=1 per ref/.test(measured)],
    ['not marked as no baseline comparison', () => /not a baseline comparison/i.test(measured)],
    ['cost figure', () => !/\$\s*\d|cost[^.\n]*\d/i.test(body)],
    ['placeholder', () => !/TBD|to be (measured|filled)|placeholder/i.test(body)],
  ].filter(([, ok]) => !ok()).map(([n]) => n);
}

test('4.7.0 entry states the TDD core card, guide on demand and guide_reads, measured as case d n=1 per ref with no cost figures (REQ-007 S2-S3)', () => {
  assert.deepEqual(entry470Problems(entry(log(), '4.7.0')), []);
});

test('negative: a 4.7.0 entry with a cost figure and no n=1 statement is flagged (REQ-007 S3)', () => {
  const body = '## [4.7.0] - x\n- TDD core card; the guide opens on demand.\n### Measurement\nguide_reads 2 -> 0 on case d; cost $3 per run.\n';
  assert.deepEqual(entry470Problems(body), ['no n=1 per ref statement', 'not marked as no baseline comparison', 'cost figure']);
});

// ---- 4.8.0 entry: qa-verify, measured by case h n=1 on the branch; Approach C and the real-backend tracer are follow-ups (REQ-047 S4, REQ-049 S1) ----

/** What a 4.8.0 entry lacks: what shipped, how it was measured, the follow-ups; no cost figures or placeholders anywhere in the entry. */
function entry480Problems(body) {
  const measured = subsection(body, 'Measurement');
  const followUps = subsection(body, 'Follow-ups');
  return [
    ['no Measurement subsection', () => measured.length > 0],
    ['measurement does not say how it was measured (case h, n=1, branch only)', () => /case h\b/i.test(measured) && /n\s*=\s*1/.test(measured) && /branch/i.test(measured)],
    ['cost figure in the entry', () => !/\$\s*\d|cost[^.\n]*\d/i.test(body)],
    ['placeholder', () => !/TBD|to be (measured|filled)|placeholder/i.test(body)],
    ['no qa-verify phase', () => /qa-verify phase/i.test(body)],
    ['no coordinating-qa', () => /coordinating-qa/.test(body)],
    ['no fifth gate', () => /fifth gate/i.test(body)],
    ['no maxRounds', () => /maxRounds/.test(body)],
    ['Approach C (PreToolUse hook + qa-probe) is not a follow-up', () => /Approach C/.test(followUps) && /PreToolUse/.test(followUps) && /qa-probe/.test(followUps)],
    ['the real-backend tracer is not a follow-up', () => /real[- ]backend/i.test(followUps) && /tracer/i.test(followUps)],
  ].filter(([, ok]) => !ok()).map(([n]) => n);
}

test('4.8.0 entry names the qa-verify phase, coordinating-qa, the fifth gate and maxRounds, says how it was measured with no cost figures, and records Approach C and the real-backend tracer as follow-ups (REQ-047 S4, REQ-049 S1)', () => {
  assert.deepEqual(entry480Problems(entry(log(), '4.8.0')), []);
});

test('negative: a 4.8.0 entry with a cost figure, a placeholder, or no Approach C follow-up is flagged', () => {
  const body = '## [4.8.0] - x\n- qa-verify phase, coordinating-qa, fifth gate, maxRounds.\n### Measurement\ncase h, n=1 on the branch; cost $4 per run; a-g TBD.\n### Follow-ups\n- the real-backend tracer.\n';
  assert.deepEqual(entry480Problems(body), ['cost figure in the entry', 'placeholder', 'Approach C (PreToolUse hook + qa-probe) is not a follow-up']);
});

// ---- 4.9.0 entry: structural guards, measured by the structural and evals tooling suites with no eval runs (REQ-030 S2, S3) ----

const GUARDS_490 = [
  ['run.sh diagnostics', /run\.sh[^\n]*(CRASHED|crash diagnostics)/i],
  ['run.sh per-suite floors', /run\.sh[^\n]*floors?/i],
  ['working-git fixture', /working-git\.sh/],
  ['bash-effects', /bash-effects\.mjs/],
  ['public-hygiene CLI', /public-hygiene\.mjs/],
  ['budgets table and pinned caps', /budgets table[\s\S]*always-loaded cap/i],
  ['core trims', /core trims?/i],
  ['Retro destination tags', /Retro destination tags?/i],
  ['engram split rule', /45k[^\n]*split|split[^\n]*45k/i],
];

/** What a 4.9.0 entry lacks: the guards it shipped, how it was measured, the 4.10.0 follow-ups; no cost figures or placeholders. */
function entry490Problems(body) {
  if (!body) return ['no 4.9.0 entry'];
  const measured = subsection(body, 'Measurement');
  const followUps = subsection(body, 'Follow-ups');
  return [
    ...GUARDS_490.map(([name, re]) => [`no ${name}`, () => re.test(body)]),
    ['measurement does not name the structural and evals tooling suites', () => /structur/i.test(measured) && /evals tooling/i.test(measured)],
    ['no "no eval runs"', () => /no eval runs/i.test(measured)],
    ['cost figure in the entry', () => !/\$\s*\d|cost[^.\n]*\d/i.test(body)],
    ['placeholder', () => !/TBD|to be (measured|filled)|placeholder/i.test(body)],
    ['no 4.10.0 follow-ups (trend metric, engram size hook)', () => /4\.10\.0/.test(followUps) && /trend/i.test(followUps) && /size hook/i.test(followUps)],
  ].filter(([, ok]) => !ok()).map(([n]) => n);
}

test('4.9.0 entry names the structural guards, says it was measured by the structural and evals tooling suites with no eval runs and no cost figures, and lists the 4.10.0 follow-ups (REQ-030 S2)', () => {
  assert.deepEqual(entry490Problems(entry(log(), '4.9.0')), []);
});

test('negative: a 4.9.0 entry with a cost figure, without no eval runs, or without the follow-ups is flagged (REQ-030 S3)', () => {
  const guards = 'run.sh crash diagnostics and per-suite floors; working-git.sh; bash-effects.mjs; public-hygiene.mjs; budgets table with an always-loaded cap guard; core trims; Retro destination tags; split above 45k.';
  const body = `## [4.9.0] - x\n- ${guards}\n### Measurement\nThe structural and evals tooling suites passed; cost $2 per run.\n### Follow-ups\n- a later release.\n`;
  assert.deepEqual(entry490Problems(body), ['no "no eval runs"', 'cost figure in the entry', 'no 4.10.0 follow-ups (trend metric, engram size hook)']);
  assert.deepEqual(entry490Problems(''), ['no 4.9.0 entry']);
});

// ---- 4.10.0 entry: judge protection, attempt cap and flaky policy, lessons ledger, coordinator wording; no eval runs (REQ-080 S1) ----

const GUARDS_4100 = [
  ['marker fence or base_sha', /marker[^\n]*(fence|command)|base_sha/i],
  ['attempt cap', /attempt cap/i],
  ['flaky policy', /flaky/i],
  ['lessons ledger', /flow-lessons|lessons ledger/i],
  ['coordinator wording', /Handling returns|report, not proof/i],
];

/** What a 4.10.0 entry lacks: the four items, the unattended stop, how it was measured, the 4.11 follow-ups; no cost figures or placeholders. */
function entry4100Problems(body) {
  if (!body) return ['no 4.10.0 entry'];
  const measured = subsection(body, 'Measurement');
  const followUps = subsection(body, 'Follow-ups');
  return [
    ...GUARDS_4100.map(([name, re]) => [`no ${name}`, () => re.test(body)]),
    ['no unattended stop at the attempt cap', () => /unattended[^\n]*attempt cap|attempt cap[^\n]*unattended/i.test(body)],
    ['measurement does not name the structural and evals tooling suites', () => /structur/i.test(measured) && /evals tooling/i.test(measured)],
    ['no "no eval runs"', () => /no eval runs/i.test(measured)],
    ['cost figure in the entry', () => !/\$\s*\d|cost[^.\n]*\d/i.test(body)],
    ['placeholder', () => !/TBD|to be (measured|filled)|placeholder/i.test(body)],
    ['no 4.11 follow-ups', () => /4\.11/.test(followUps)],
  ].filter(([, ok]) => !ok()).map(([n]) => n);
}

test('4.10.0 entry names judge protection, the attempt cap and flaky policy, the lessons ledger, coordinator wording and the unattended stop, measured with no eval runs (REQ-080 S1)', () => {
  assert.deepEqual(entry4100Problems(entry(log(), '4.10.0')), []);
});

test('negative: a 4.10.0 entry without the unattended stop or with a cost figure is flagged (REQ-080 S1)', () => {
  const items = 'marker fence over base_sha; the attempt cap; flaky tests; the lessons ledger flow-lessons; Handling returns wording.';
  const body = `## [4.10.0] - x\n- ${items}\n### Measurement\nThe structural and evals tooling suites passed, no eval runs; cost $2 per run.\n### Follow-ups\n- 4.11: parallel apply.\n`;
  assert.deepEqual(entry4100Problems(body), ['no unattended stop at the attempt cap', 'cost figure in the entry']);
  assert.deepEqual(entry4100Problems(''), ['no 4.10.0 entry']);
});

test('negative: the placeholder Eval comparison is flagged', () => {
  assert.deepEqual(missingEvalSummary('To be filled after the alpha.2 gate.'), ['not a placeholder', 'outcome', 'TDD', 'SessionStart', 'gate SHA']);
});
