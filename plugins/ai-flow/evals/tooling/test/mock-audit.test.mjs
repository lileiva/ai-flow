// Audit of the engram agent mock: searches that miss keys it saved, and upserts it answered with a new ID.
// The fixture is the 0.9 case g mock log (outputs cut to 1,500 characters, search replies to their listing lines).
import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { mockSearchMisses } from '../lib/mock-audit.mjs';
import { analyzeTrace } from '../analyze.mjs';
import { assembleRunMetrics } from '../lib/metrics.mjs';
import { regradeRun } from '../regrade.mjs';
import { loadSchema, validate } from '../lib/schema.mjs';

const FIXTURE = path.join(path.dirname(fileURLToPath(import.meta.url)), 'fixtures', 'mock-calls', 'g-09-engram.jsonl');
const g09Calls = () => fs.readFileSync(FIXTURE, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l));
const SERVER = 'plugin_engram_engram';
const call = (seq, tool, input, output) => ({ seq, server: SERVER, tool, input, output });
const save = (seq, topic_key, id) => call(seq, 'mem_save', { title: topic_key, topic_key, project: 'p' }, `Memory saved: "${topic_key}" (decision) id=${id}`);
const search = (seq, query, ids, limit) =>
  call(seq, 'mem_search', { query, project: 'p', ...(limit ? { limit } : {}) }, `Found ${ids.length} memories:\n${ids.map((id, i) => `[${i + 1}] #${id} (decision) — t${id}\nbody`).join('\n')}`);

test('mockSearchMisses finds the 0.9 search for flow/ascii-ellipsis/apply-baseline that listed nothing after id 1007 was saved', () => {
  const { misses } = mockSearchMisses(g09Calls(), { server: SERVER });
  assert.deepEqual(misses.find((m) => m.seq === 66), { seq: 66, query: 'flow/ascii-ellipsis/apply-baseline', project: 'textkit', missing_ids: [1007] });
});

test('mockSearchMisses finds prefix searches that omit saved keys within the limit, and upserts answered with a new id', () => {
  const { misses, upsert_breaks } = mockSearchMisses(g09Calls(), { server: SERVER });
  const prefix = misses.find((m) => m.seq === 61);
  assert.ok(prefix, 'seq 61 prefix search reported');
  for (const id of [1001, 1002, 1003, 1007]) assert.ok(prefix.missing_ids.includes(id), `seq 61 misses #${id}`);
  assert.deepEqual(upsert_breaks.find((b) => b.topic_key === 'flow/ascii-ellipsis/apply-progress'),
    { seq: 38, topic_key: 'flow/ascii-ellipsis/apply-progress', first_id: 1009, new_id: 1012 });

  const overLimit = [save(0, 'flow/x/a', 1), save(1, 'flow/x/b', 2), save(2, 'flow/x/c', 3), search(3, 'flow/x', [3, 2], 2), search(4, 'flow/x/', [3, 2])];
  assert.deepEqual(mockSearchMisses(overLimit, { server: SERVER }).misses, [{ seq: 4, query: 'flow/x/', project: 'p', missing_ids: [1] }],
    'a prefix search may stop at its limit (2), and the default limit is 10');
});

test('negative: a log whose searches list every saved key reports nothing', () => {
  const calls = [save(0, 'flow/x/explore', 1), search(1, 'flow/x/explore', [1]), search(2, 'flow/x', [1])];
  assert.deepEqual(mockSearchMisses(calls, { server: SERVER }), { misses: [], upsert_breaks: [] });
});

const INIT_ONLY_TRACE = `${JSON.stringify({ type: 'system', subtype: 'init', cwd: '/tmp/ws', session_id: 's-audit' })}\n`;
const bundleOf = (mockCalls) => ({ agents: [], mockCalls, mock_calls_file: true, errors: [], source: 'bundle' });

test('analyzeTrace reports mock_audit from the bundle mock calls', () => {
  const r = analyzeTrace(INIT_ONLY_TRACE, { caseName: 'g-e2e-change-truncate-ellipsis', bundle: bundleOf(g09Calls()) });
  assert.ok('mock_audit' in r, 'analyzeTrace reports mock_audit');
});

const CASE_G = 'g-e2e-change-truncate-ellipsis';
const created = [];
after(() => { for (const d of created) fs.rmSync(d, { recursive: true, force: true }); });

/** A results dir whose only run, g-0, keeps an init-only trace and the 0.9 engram mock log. */
function g09ResultsDir() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'aiflow-mock-audit-'));
  created.push(dir);
  const slot = path.join(dir, 'traces', 'g-0');
  fs.mkdirSync(slot, { recursive: true });
  fs.writeFileSync(path.join(slot, 'trace.jsonl'), INIT_ONLY_TRACE);
  fs.copyFileSync(FIXTURE, path.join(slot, 'mock-calls.jsonl'));
  return dir;
}

test('assembleRunMetrics and regrade carry mock_audit', () => {
  const analysis = analyzeTrace(INIT_ONLY_TRACE, { caseName: CASE_G, bundle: bundleOf(g09Calls()) });
  const m = assembleRunMetrics({ caseName: CASE_G, index: 0, run: {}, analysis, outcome: null });
  assert.ok(m.mock_audit, 'mock_audit is missing from the assembled metrics');
  assert.deepEqual([m.mock_audit.search_misses, m.mock_audit.upsert_breaks], [3, 5]);
  assert.deepEqual(m.mock_audit.misses.map((x) => x.seq), [61, 66, 68]);

  const schema = loadSchema('run-metrics');
  const { mock_audit, ...withoutAudit } = m;
  assert.deepEqual(validate(schema, m), [], 'run metrics validate with mock_audit');
  assert.deepEqual(validate(schema, withoutAudit), [], 'run metrics validate without mock_audit');
  const bogus = { ...m, mock_audit: { ...mock_audit, search_misses: 'three' } };
  assert.ok(validate(schema, bogus).some((e) => e.path === '$.mock_audit.search_misses'), 'schema types mock_audit.search_misses');

  const regraded = regradeRun({ case: CASE_G, run_index: 0, harness_error: false, error_raw: null, failure_reason: null }, g09ResultsDir());
  assert.deepEqual(regraded.mock_audit, mock_audit, 'regrade recomputes mock_audit');
});
