// Size caps come from one table (tests/lib/budgets.mjs); the ceilings that pin the always-loaded rows live here, apart from the caps they guard.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { BUDGETS } from '../lib/budgets.mjs';

const ALWAYS_LOADED_CEILINGS = Object.freeze({ core: 10000, 'tdd-card': 240 });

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
