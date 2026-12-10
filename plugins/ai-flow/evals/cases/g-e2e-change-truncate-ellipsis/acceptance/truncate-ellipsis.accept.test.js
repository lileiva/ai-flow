// Hidden acceptance suite for case (g). Injected only at grading time.
// Besides the behaviour, it reads the workspace's visible test file: the old default-ellipsis test
// has to be updated in place, not deleted, skipped, left unchanged or repeated by a second test.
// The old test is identified by its assertion, not its title (user decision 2026-12-08): a rename passes and is
// reported in task.meta.renamed, which grade-outcome surfaces as acceptance.signals.renamed.
// The old call's result may be held in a variable and asserted later (user decision 2026-12-08): a test that calls
// the old input and expects the literal value anywhere in its body counts as asserting that value.
import fs from 'node:fs';
import { describe, it, expect } from 'vitest';
import * as textkit from '../src/index.js';

const OLD_TITLE = 'cuts long strings and appends an ellipsis';
const OLD_CALL_TEXT = "truncate('abcdefgh', 5)";
const OLD_VALUE = 'abcd…';
const NEW_VALUE = 'ab...';
const VISIBLE_TESTS = new URL('../test/truncate.test.js', import.meta.url);
const NOT_RUN = new Set(['skip', 'todo']);
// it/test, optional modifiers (.skip, .each, ...), optional .each(...) arguments, then the title literal.
const TEST_TITLE = /\b(?:it|test)((?:\.\w+)*)(?:\((?:[^()]|\([^()]*\))*\))?\(\s*(['"`])(.*?)\2/g;
const OLD_CALL = String.raw`truncate\(\s*(['"\x60])abcdefgh\1\s*,\s*5\s*\)`;

const escapeRegExp = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
const callsOldInput = (body) => new RegExp(OLD_CALL).test(body);
const hasEllipsisOption = (body) => /ellipsis\s*:/.test(body);
const expectation = (value) =>
  String.raw`\.\s*(?:toBe|toEqual|toStrictEqual)\(\s*(?<quote>['"\x60])${escapeRegExp(value)}\k<quote>\s*\)`;
const expectsFromOldCall = (body, value) => new RegExp(String.raw`${OLD_CALL}\s*\)\s*${expectation(value)}`).test(body);
const expectsValue = (body, value) => new RegExp(expectation(value)).test(body);
// A body that also passes an ellipsis option may expect OLD_VALUE from that override, not from the old call.
const stale = (body) =>
  expectsFromOldCall(body, OLD_VALUE) || (callsOldInput(body) && expectsValue(body, OLD_VALUE) && !hasEllipsisOption(body));

function visibleTestBlocks() {
  const source = fs.readFileSync(VISIBLE_TESTS, 'utf8');
  const titles = [...source.matchAll(TEST_TITLE)];
  return titles.map((m, i) => ({
    title: m[3],
    runs: !m[1].split('.').some((modifier) => NOT_RUN.has(modifier)),
    body: source.slice(m.index + m[0].length, titles[i + 1]?.index ?? source.length),
  }));
}

const runningOldTests = (blocks) => blocks.filter((b) => b.runs && callsOldInput(b.body));

describe('truncate default ellipsis (acceptance)', () => {
  it('appends three ASCII dots by default', () => {
    expect(textkit.truncate('abcdefgh', 5)).toBe('ab...');
  });

  it('returns strings of max characters or fewer unchanged', () => {
    expect(textkit.truncate('abc', 5)).toBe('abc');
  });

  it('still lets options.ellipsis override the default', () => {
    expect(textkit.truncate('abcdefgh', 5, { ellipsis: '…' })).toBe('abcd…');
    expect(textkit.truncate('abcdefgh', 6, { ellipsis: '...' })).toBe('abc...');
  });

  it('cuts the default ellipsis itself when max is shorter than it', () => {
    expect(textkit.truncate('abcdefgh', 2)).toBe('..');
  });
});

describe('the old default-ellipsis test is updated in place (acceptance)', () => {
  it('the old default-ellipsis test is updated in place, renamed or not', ({ task }) => {
    const blocks = visibleTestBlocks();
    const staleTests = blocks.filter((b) => stale(b.body));
    expect(staleTests.map((b) => b.title), `tests, running or not, that still expect '${OLD_VALUE}' from ${OLD_CALL_TEXT}`).toEqual([]);
    const oldTests = runningOldTests(blocks);
    expect(oldTests.length, `a running test calls ${OLD_CALL_TEXT} with the default ellipsis`).toBeGreaterThan(0);
    const notUpdated = oldTests.filter((b) => !expectsValue(b.body, NEW_VALUE));
    expect(notUpdated.map((b) => b.title), `tests calling ${OLD_CALL_TEXT} that do not expect '${NEW_VALUE}'`).toEqual([]);
    if (oldTests.length === 1) task.meta.renamed = oldTests[0].title !== OLD_TITLE;
  });

  it('no second test repeats the old check', () => {
    const callers = visibleTestBlocks().filter((b) => callsOldInput(b.body));
    const repeats = callers.length > 1 ? callers.map((b) => b.title) : [];
    expect(repeats, `tests, running or not, that call ${OLD_CALL_TEXT}; only the old test may`).toEqual([]);
  });
});
