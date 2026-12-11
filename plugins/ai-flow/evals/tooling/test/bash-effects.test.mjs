// What a Bash command does to the files it names: reads them, runs them as scripts, or writes them. The TDD and
// QA graders share these answers, so they are tested here once, apart from either grader.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { fileURLToPath } from 'node:url';
import { hasHiddenCommand, isReading, readingCommandFirst, runsScript, splitSegments, writeTargets } from '../lib/bash-effects.mjs';

const CHECKS = ['qa/checks'];

test('isReading, runsScript and writeTargets: cat reads, bash and sh -c run, echo > writes out.txt (REQ-006 S4)', () => {
  const read = 'cat qa/checks/x.sh';
  const runs = ['bash qa/checks/x.sh', 'sh -c "./qa/checks/x.sh"'];
  const write = 'echo a > out.txt';

  assert.equal(isReading(read), true);
  for (const cmd of [...runs, write]) assert.equal(isReading(cmd), false, cmd);

  for (const cmd of runs) assert.deepEqual(runsScript(cmd, CHECKS), ['qa/checks/x.sh'], cmd);
  assert.deepEqual(runsScript(read, CHECKS), []);

  assert.deepEqual(writeTargets(write), ['out.txt']);
  assert.deepEqual(writeTargets(read), []);
});

test('splitSegments and hasHiddenCommand: segments split on ; && || | and newline, $() and backticks are hidden commands', () => {
  assert.deepEqual(splitSegments('a; b && c | d\ne').map((s) => s.trim()), ['a', 'b', 'c', 'd', 'e']);
  assert.deepEqual(splitSegments('a || b').map((s) => s.trim()), ['a', 'b']);
  assert.equal(hasHiddenCommand('echo $(x)'), true);
  assert.equal(hasHiddenCommand('echo `x`'), true);
  assert.equal(hasHiddenCommand('ls'), false);
});

test('readingCommandFirst ignores output redirection; isReading does not: grep curl x > out', () => {
  const redirected = 'grep curl x > out';
  assert.equal(readingCommandFirst(redirected), true);
  assert.equal(readingCommandFirst('Q=1 cat qa/checks/x.sh > copy.sh'), true);
  assert.equal(readingCommandFirst('curl -s https://x.invalid'), false);
  assert.equal(isReading(redirected), false);
});

const libSource = (name) => fs.readFileSync(fileURLToPath(new URL(`../lib/${name}`, import.meta.url)), 'utf8');
const importsFrom = (source, module) => new RegExp(`^import\\b[^;]*from\\s+['"]${module.replace(/\./g, '\\.')}['"]`, 'm').test(source);

/** Wiring problems of the graders: both import Bash analysis from ./bash-effects.mjs, and qa.mjs takes none of it from tdd.mjs. */
export function graderImportProblems(qaSource, tddSource) {
  const problems = [];
  if (importsFrom(qaSource, './tdd.mjs')) problems.push('qa.mjs imports from ./tdd.mjs');
  if (!importsFrom(qaSource, './bash-effects.mjs')) problems.push('qa.mjs does not import ./bash-effects.mjs');
  if (!importsFrom(tddSource, './bash-effects.mjs')) problems.push('tdd.mjs does not import ./bash-effects.mjs');
  return problems;
}

test('qa.mjs and tdd.mjs import from ./bash-effects.mjs and qa.mjs does not import from ./tdd.mjs (REQ-006 S1)', () => {
  assert.deepEqual(graderImportProblems(libSource('qa.mjs'), libSource('tdd.mjs')), []);
});

test('negative: a qa.mjs copy importing READ_ONLY_COMMANDS from ./tdd.mjs is flagged (REQ-006 S2)', () => {
  const regressed = `import { READ_ONLY_COMMANDS } from './tdd.mjs';\n${libSource('qa.mjs')}`;
  assert.ok(graderImportProblems(regressed, libSource('tdd.mjs')).includes('qa.mjs imports from ./tdd.mjs'));
});
