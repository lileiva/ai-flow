// User decision 2 (2026-10-18): preflight (task 4.1) only WARNS on high subscription utilization; never blocks.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { rateLimitHit, rateLimitStatus, utilizationWarning } from '../lib/ratelimit.mjs';

const ev = (info) => ({ type: 'rate_limit_event', rate_limit_info: info });

test('rateLimitStatus reads the highest utilization per window from rate_limit_event lines', () => {
  const s = rateLimitStatus([ev({ status: 'allowed', rateLimitType: 'five_hour', utilization: 0.2 }), ev({ status: 'allowed_warning', rateLimitType: 'seven_day', utilization: 0.8, resetsAt: 1760000000 }), { type: 'assistant' }]);
  assert.deepEqual(s, { five_hour: { utilization: 0.2, status: 'allowed', resets_at: null }, seven_day: { utilization: 0.8, status: 'allowed_warning', resets_at: 1760000000 } });
  assert.deepEqual(rateLimitStatus([{ type: 'assistant' }]), {});
});

const RL_DIR = new URL('./fixtures/rate-limit/', import.meta.url);
const rlLines = (f) => fs.readFileSync(new URL(f, RL_DIR), 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l));

test('a rejected rate_limit_event (utilization only under unifiedWindows) is recorded with status rejected (real b-1 trace)', () => {
  assert.deepEqual(rateLimitStatus(rlLines('b-1-tail.trace.jsonl')).five_hour, { utilization: 1, status: 'rejected', resets_at: 1796862000 });
  assert.deepEqual(rateLimitStatus(rlLines('b-2.trace.jsonl')).five_hour, { utilization: 1, status: 'rejected', resets_at: 1796862000 });
});

test('rateLimitHit returns the plan limit line of a rate-limit API error in the trace (main or subagent), else null', () => {
  assert.equal(rateLimitHit(rlLines('b-2.trace.jsonl')), "You've hit your 5-hour limit · resets 9:20pm (UTC)");
  assert.equal(rateLimitHit(rlLines('b-1-tail.trace.jsonl')), "You've hit your 5-hour limit · resets 9:20pm (UTC)");
  const sub = rlLines('b-1-tail.trace.jsonl').filter((o) => o.is_api_error_message && o.agent_id);
  assert.equal(sub.length, 1, 'the fixture holds the implementer subagent error');
  assert.ok(rateLimitHit(sub), 'a subagent-only rate-limit error counts');
  assert.equal(rateLimitHit([ev({ status: 'allowed_warning', rateLimitType: 'five_hour', utilization: 0.99 }), { type: 'result', is_error: false }]), null);
  assert.equal(rateLimitHit([{ type: 'assistant', is_api_error_message: true, error: 'server_error', message: { content: [{ type: 'text', text: 'API Error: 500' }] } }]), null);
  assert.equal(rateLimitHit([{ type: 'result', is_error: true, api_error_type: 'rate_limit_error', api_error_status: 429, result: 'limit' }]), 'limit');
});

test('utilizationWarning returns a warning at or above the threshold (default 0.8) and null below; it never throws', () => {
  assert.match(utilizationWarning({ seven_day: { utilization: 0.8, status: 'allowed_warning' } }), /seven_day.*80%/);
  assert.equal(utilizationWarning({ seven_day: { utilization: 0.5 } }), null);
  assert.equal(utilizationWarning({}), null);
});
