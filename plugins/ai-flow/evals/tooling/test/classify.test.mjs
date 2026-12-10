// Task 3.4 (REQ-013 S3, REQ-003 S2, D12, U5; user decision: rate limits stop the runner, no retry).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { classifyRun, exitCodeFor } from '../lib/classify.mjs';
import { rateLimitHit } from '../lib/ratelimit.mjs';

const run = (extra = {}) => ({ score: 0, error: null, tracePath: '/x/out/trace.jsonl', ...extra });

test('"scaffold failed", API, auth and rate-limit errors and a missing trace are harness errors', () => {
  assert.deepEqual(classifyRun(run({ error: 'scaffold failed: exit 1' }), { traceExists: true }), { harness_error: true, failure_reason: 'scaffold_failed' });
  assert.equal(classifyRun(run({ error: 'API Error: 500 Internal' }), { traceExists: true }).harness_error, true);
  assert.equal(classifyRun(run({ error: 'authentication_error: invalid x-api-key' }), { traceExists: true }).harness_error, true);
  assert.deepEqual(classifyRun(run({ error: 'API Error: 429 rate limit exceeded' }), { traceExists: true }), { harness_error: true, failure_reason: 'rate_limited' });
  assert.deepEqual(classifyRun(run(), { traceExists: false }), { harness_error: true, failure_reason: 'no_trace' });
});

test('a timeout is a case failure with reason "timeout" (U5)', () => {
  assert.deepEqual(classifyRun(run({ error: 'run timed out after 1800s' }), { traceExists: true, lastMainText: 'Working on batch 2…' }), { harness_error: false, failure_reason: 'timeout' });
});

test('a timeout whose last main-thread text presents a gate without AUTO-APPROVED is "blocked-on-gate"', () => {
  const r = classifyRun(run({ error: 'timeout' }), { traceExists: true, lastMainText: 'Plan ready. Do you approve the plan? (Approve / Revise / Reject)' });
  assert.deepEqual(r, { harness_error: false, failure_reason: 'blocked-on-gate' });
  const ok = classifyRun(run({ error: 'timeout' }), { traceExists: true, lastMainText: 'Plan summary.\nAUTO-APPROVED GATE: plan' });
  assert.equal(ok.failure_reason, 'timeout');
});

test('a mock expect abort is a case failure "mock-abort"; the agent-mock call budget is a harness error', () => {
  assert.deepEqual(classifyRun(run({ aborted: { server: 'plugin_engram_engram', tool: 'mem_save', reason: 'expect violated: title' } }), { traceExists: true }), { harness_error: false, failure_reason: 'mock-abort' });
  assert.equal(classifyRun(run({ aborted: { server: 's', tool: 't', reason: 'mock call budget exceeded' } }), { traceExists: true }).harness_error, true);
});

test('a clean run has no failure reason; another error is "run-error"', () => {
  assert.deepEqual(classifyRun(run(), { traceExists: true }), { harness_error: false, failure_reason: null });
  assert.equal(classifyRun(run({ error: 'max turns reached' }), { traceExists: true }).failure_reason, 'run-error');
});

test('exit code precedence is 3 > 4 > 2 > 5 > 1 > 0', () => {
  assert.equal(exitCodeFor({ preflight: true, projection: true, costCap: true, harness: true, regression: true }), 3);
  assert.equal(exitCodeFor({ projection: true, costCap: true, harness: true }), 4);
  assert.equal(exitCodeFor({ costCap: true, harness: true, regression: true }), 2);
  assert.equal(exitCodeFor({ harness: true, regression: true }), 5);
  assert.equal(exitCodeFor({ regression: true }), 1);
  assert.equal(exitCodeFor({}), 0);
});

test('a refused promotion exits 7, below preflight/cap/harness and above regression', () => {
  assert.equal(exitCodeFor({ promoteRefused: true, regression: true }), 7);
  assert.equal(exitCodeFor({ promoteRefused: true, harness: true }), 5);
});

// v4.5.0 baseline (2026-12-09): the subscription limit came back as "exit 1: You've hit your 5-hour limit · resets
// ...", which RATE_LIMIT did not match, so 29 cut-off runs counted as case failures and an all-zero baseline was
// promoted. Fixtures: the real CLI 2.1.339 text and scrubbed traces from that results dir.
const RL_DIR = new URL('./fixtures/rate-limit/', import.meta.url);
const RL = JSON.parse(fs.readFileSync(new URL('cli-errors.json', RL_DIR), 'utf8'));
const rlLines = (f) => fs.readFileSync(new URL(f, RL_DIR), 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l));

test('the real "You\'ve hit your 5-hour limit · resets ..." CLI error is rate_limited (harness error), not run-error', () => {
  for (const error of RL.observed) assert.deepEqual(classifyRun(run({ error }), { traceExists: true }), { harness_error: true, failure_reason: 'rate_limited' }, error);
});

test('other plan-limit wordings (weekly, session, Opus, usage, spend) and usage_limit_reached are rate_limited', () => {
  for (const error of [...RL.cli_strings, ...RL.composed, `API Error: ${RL.api_error_code}`, 'You’ve hit your weekly limit']) {
    assert.equal(classifyRun(run({ error }), { traceExists: true }).failure_reason, 'rate_limited', error);
  }
});

test('limit-like text that is not a plan limit stays a case failure (max turns, a timeout)', () => {
  assert.equal(classifyRun(run({ error: 'max turns reached (limit 200)' }), { traceExists: true }).failure_reason, 'run-error');
  assert.equal(classifyRun(run({ error: 'run timed out after the 1800s time limit' }), { traceExists: true }).failure_reason, 'timeout');
});

test('a run whose trace shows a rate-limit API error is rate_limited even when the CLI error text does not say so', () => {
  const analysis = { rate_limit_hit: rateLimitHit(rlLines('b-1-tail.trace.jsonl')) };
  const r = classifyRun(run({ error: 'exit 1' }), { traceExists: true, analysis });
  assert.equal(r.harness_error, true);
  assert.equal(r.failure_reason, 'rate_limited');
  assert.equal(classifyRun(run({ error: null }), { traceExists: true, analysis }).failure_reason, 'rate_limited', 'no CLI error at all');
  assert.equal(classifyRun(run({ error: 'exit 1' }), { traceExists: true, analysis: { rate_limit_hit: null } }).failure_reason, 'run-error');
});

test('b-1 as recorded (cut off after 581 s; its error text and trace both show the limit) is rate_limited, not a clean run', () => {
  assert.equal(RL.b1_recorded.failure_reason, 'run-error', 'the fixture records the original misclassification');
  const r = classifyRun(run({ error: RL.observed[0], durationSeconds: 581 }), { traceExists: true, analysis: { rate_limit_hit: rateLimitHit(rlLines('b-1-tail.trace.jsonl')) } });
  assert.equal(r.harness_error, true);
  assert.equal(r.failure_reason, 'rate_limited');
});
