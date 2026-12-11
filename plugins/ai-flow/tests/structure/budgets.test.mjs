// Size caps come from one table (tests/lib/budgets.mjs); the ceilings that pin the always-loaded rows live here, apart from the caps they guard.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { BUDGETS } from '../lib/budgets.mjs';

const ALWAYS_LOADED_CEILINGS = Object.freeze({
  core: 10000,
  'tdd-card': 240,
  'hook-context-deps-present': 900,
  'hook-context-deps-missing': 2400,
});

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
