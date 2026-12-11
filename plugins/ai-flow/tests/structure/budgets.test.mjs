// Size caps come from one table (tests/lib/budgets.mjs); the ceilings that pin the always-loaded rows live here, apart from the caps they guard.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { BUDGETS, headroom, readPluginFile } from '../lib/budgets.mjs';

const ALWAYS_LOADED_CEILINGS = Object.freeze({
  core: 10000,
  'tdd-card': 240,
  'hook-context-deps-present': 900,
  'hook-context-deps-missing': 2400,
});

const QA_DOC_WORDS_CEILING = 2600;

/** Always-loaded rows must match the pinned set and stay at or below their ceilings. */
export function alwaysLoadedProblems(rows, ceilings) {
  const always = rows.filter((r) => r.load === 'always');
  const problems = [];
  for (const id of Object.keys(ceilings)) {
    const row = always.find((r) => r.id === id);
    if (!row) problems.push(`${id}: missing always-loaded row`);
    else if (row.cap > ceilings[id]) problems.push(`${id}: cap ${row.cap} above ceiling ${ceilings[id]}`);
  }
  for (const row of always) if (!(row.id in ceilings)) problems.push(`${row.id}: always-loaded row without a pinned ceiling`);
  return problems;
}

test('always-loaded caps are pinned: core 10000 chars, tdd-card 240 words (REQ-016 S1)', () => {
  assert.deepEqual(alwaysLoadedProblems(BUDGETS, ALWAYS_LOADED_CEILINGS), []);
});

test('negative: a budgets copy with core 10001, tdd-card 241, core relabelled on-demand or core removed is flagged (REQ-016 S2-S4)', () => {
  const withRow = (id, change) => BUDGETS.map((r) => (r.id === id ? { ...r, ...change } : r));
  const check = (rows) => alwaysLoadedProblems(rows, ALWAYS_LOADED_CEILINGS);
  assert.deepEqual(check(withRow('core', { cap: 10001 })), ['core: cap 10001 above ceiling 10000']);
  assert.deepEqual(check(withRow('tdd-card', { cap: 241 })), ['tdd-card: cap 241 above ceiling 240']);
  assert.deepEqual(check(withRow('core', { load: 'on-demand' })), ['core: missing always-loaded row']);
  assert.deepEqual(check(BUDGETS.filter((r) => r.id !== 'core')), ['core: missing always-loaded row']);
  const unpinned = { id: 'zq-row', file: 'zq.md', measure: 'file', unit: 'chars', cap: 1, load: 'always' };
  assert.deepEqual(check([...BUDGETS, unpinned]), ['zq-row: always-loaded row without a pinned ceiling']);
});

const CAP_CONSTANT = /^\s*(?:export\s+)?const\s+(\w*(?:_CAP|_BUDGET|MAX_WORDS))\s*=\s*[\d{]/gm;

/** Cap constants a test source defines for itself instead of reading them from the budgets table. */
export function capLiteralProblems(sourceText, fileName) {
  return [...sourceText.matchAll(CAP_CONSTANT)].map((m) => `${fileName}: ${m[1]}`);
}

test('cap constants live only in tests/lib/budgets.mjs (REQ-014 S2)', () => {
  const dir = path.dirname(fileURLToPath(import.meta.url));
  const sources = fs.readdirSync(dir).filter((f) => f.endsWith('.mjs') && f !== 'budgets.test.mjs').sort();
  const problems = sources.flatMap((f) => capLiteralProblems(fs.readFileSync(path.join(dir, f), 'utf8'), f));
  assert.deepEqual(problems, []);
});

test('negative: a test source defining const DETAIL_CHAR_CAP = 9000 is flagged (REQ-014 S3)', () => {
  const source = "import { test } from 'node:test';\nconst DETAIL_CHAR_CAP = 9000;\n";
  assert.deepEqual(capLiteralProblems(source, 'zq.test.mjs'), ['zq.test.mjs: DETAIL_CHAR_CAP']);
});

// Hook-context rows are measured by hook.test.mjs, which runs the hook with and without its dependencies.
const STATICALLY_MEASURED = new Set(['file', 'section', 'body']);
const staticRows = (rows) => rows.filter((r) => STATICALLY_MEASURED.has(r.measure));

/** Rows whose measured size is above their cap, with the size and the cap. */
export function withinCapProblems(rows, readText) {
  return rows
    .map((r) => headroom(r, readText(r.file)))
    .filter((h) => h.left < 0)
    .map((h) => `${h.id}: ${h.used} ${h.unit} over cap ${h.cap}`);
}

/** The qa-verification word cap may rise to the ceiling only. */
export function qaDocCeilingProblems(rows) {
  const row = rows.find((r) => r.id === 'qa-doc-words');
  if (!row) return ['qa-doc-words: missing row'];
  return row.cap > QA_DOC_WORDS_CEILING ? [`qa-doc-words: cap ${row.cap} above ceiling ${QA_DOC_WORDS_CEILING}`] : [];
}

test('every budgets row is within its cap (REQ-014 S1)', () => {
  assert.deepEqual(withinCapProblems(staticRows(BUDGETS), readPluginFile), []);
});

test('negative: a padded copy one unit over its cap is reported with size and cap (REQ-014 S4)', () => {
  const row = BUDGETS.find((r) => r.id === 'detail-commands');
  const real = readPluginFile(row.file);
  const padded = real + 'x'.repeat(row.cap - real.length + 1);
  const readPadded = (file) => (file === row.file ? padded : readPluginFile(file));
  assert.deepEqual(withinCapProblems([row], readPadded), ['detail-commands: 8001 chars over cap 8000']);
});

test('headroom diagnostic: one row per budget entry with cap minus size (REQ-015 S1)', (t) => {
  const rows = staticRows(BUDGETS).map((r) => headroom(r, readPluginFile(r.file)));
  for (const h of rows) t.diagnostic(`${h.id}: ${h.used}/${h.cap} ${h.unit} (${h.left} left)`);
  assert.equal(rows.length, staticRows(BUDGETS).length);
  for (const h of rows) assert.equal(h.left, h.cap - h.used, `headroom of ${h.id}`);
});

test('negative: a fake entry over its cap has negative headroom (REQ-015 S2)', () => {
  const fake = { id: 'zq', file: 'zq.md', measure: 'file', unit: 'chars', cap: 10, load: 'on-demand' };
  assert.deepEqual(headroom(fake, 'x'.repeat(12)), { id: 'zq', used: 12, cap: 10, unit: 'chars', left: -2 });
  assert.deepEqual(withinCapProblems([fake], () => 'x'.repeat(12)), ['zq: 12 chars over cap 10']);
});

test('negative: a budgets copy with qa-doc-words 2601 is flagged (REQ-021 S2)', () => {
  assert.deepEqual(qaDocCeilingProblems(BUDGETS), []);
  const raised = BUDGETS.map((r) => (r.id === 'qa-doc-words' ? { ...r, cap: QA_DOC_WORDS_CEILING + 1 } : r));
  assert.deepEqual(qaDocCeilingProblems(raised), ['qa-doc-words: cap 2601 above ceiling 2600']);
});
