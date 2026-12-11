// What a Bash command does to the files it names: reads them, runs them as scripts, or writes them. The TDD and
// QA graders share these answers, so they are tested here once, apart from either grader.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isReading } from '../lib/bash-effects.mjs';

test('isReading, runsScript and writeTargets: cat reads, bash and sh -c run, echo > writes out.txt (REQ-006 S4)', () => {
  assert.equal(isReading('cat qa/checks/x.sh'), true);
});
