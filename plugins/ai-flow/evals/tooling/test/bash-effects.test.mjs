// What a Bash command does to the files it names: reads them, runs them as scripts, or writes them. The TDD and
// QA graders share these answers, so they are tested here once, apart from either grader.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { hasHiddenCommand, isReading, runsScript, splitSegments, writeTargets } from '../lib/bash-effects.mjs';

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
