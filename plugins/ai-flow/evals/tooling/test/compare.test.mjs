// Tasks 3.6-3.8 (REQ-017 S1-S6, U1, U4): regression rule, rate tolerance, n/a, missing cases, env guard.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { tmpDir } from './helpers.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const COMPARE = path.join(HERE, '..', 'compare.mjs');
const BASELINE = path.join(HERE, 'fixtures', 'aggregate', 'baseline-min.json');

function cli(args) {
  return spawnSync(process.execPath, [COMPARE, ...args], { encoding: 'utf8' });
}

test('compare(baseline-min, baseline-min) exits 0 and prints the table header', () => {
  const r = cli(['--baseline', BASELINE, '--candidate', BASELINE]);
  assert.equal(r.status, 0, r.stderr);
  assert.match(r.stdout, /case\s*\|\s*metric\s*\|\s*baseline\s*\|\s*candidate\s*\|\s*delta\s*\|\s*status/);
});

import { compare } from '../compare.mjs';
const base = () => JSON.parse(fs.readFileSync(BASELINE, 'utf8'));
const withA = (patch) => { const c = base(); Object.assign(c.cases.a, patch); return c; };
const row = (res, cs, metric) => res.rows.find((r) => r.case === cs && r.metric === metric);

test('S1: tokens 1080 vs mean 1000 sd 100 is within noise; exit 0', () => {
  const res = compare(base(), withA({ tokens_total: { mean: 1080, stdev: 90 } }));
  assert.equal(row(res, 'a', 'tokens_total').status, 'ok');
  assert.equal(res.exitCode, 0);
});

test('[regression] S2: tokens 1150 vs mean 1000 sd 100 is flagged; exit 1', () => {
  const res = compare(base(), withA({ tokens_total: { mean: 1150, stdev: 90 } }));
  const r = row(res, 'a', 'tokens_total');
  assert.equal(r.status, 'regression');
  assert.equal(r.delta, 150);
  assert.equal(res.exitCode, 1);
});

test('S3: tokens 600 is an improvement, not a regression; exit 0', () => {
  const res = compare(base(), withA({ tokens_total: { mean: 600, stdev: 50 } }));
  assert.equal(row(res, 'a', 'tokens_total').status, 'improvement');
  assert.equal(res.exitCode, 0);
});

test('directions come from config: a lower pass rate or higher subagent_ask is worse', () => {
  assert.equal(row(compare(base(), withA({ outcome_pass_rate: { mean: 0.333, stdev: 0.577 } })), 'a', 'outcome_pass_rate').status, 'regression');
  assert.equal(row(compare(base(), withA({ subagent_ask: { mean: 1, stdev: 0 } })), 'a', 'subagent_ask').status, 'regression');
  assert.equal(row(compare(base(), withA({ per_phase_tokens: { 'ai-flow:implementer': { mean: 50000, stdev: 0 } } })), 'a', 'per_phase_tokens.ai-flow:implementer').status, 'regression');
});

test('--markdown and --json both produce output', () => {
  const dir = tmpDir('aiflow-cmp-');
  const cand = path.join(dir, 'cand.json');
  fs.writeFileSync(cand, JSON.stringify(withA({ tokens_total: { mean: 1150, stdev: 90 } })));
  const out = path.join(dir, 'cmp.json');
  const r = cli(['--baseline', BASELINE, '--candidate', cand, '--markdown', '--json', out]);
  assert.equal(r.status, 1);
  assert.match(r.stdout, /^\| case \| metric \|/m);
  assert.match(r.stdout, /\| a \| tokens_total \| 1000 \| 1150 \| \+150 \| regression \|/);
  const j = JSON.parse(fs.readFileSync(out, 'utf8'));
  assert.equal(j.regressions, 1);
  assert.ok(Array.isArray(j.rows));
});

// Task 3.7 (REQ-017 S4-S6, amended by U4).
test('S4: rate metric baseline 1.0 sd 0: candidate 0.667 is NOT flagged, 0.333 IS flagged (tolerance 0.34)', () => {
  assert.equal(row(compare(base(), withA({ outcome_pass_rate: { mean: 0.667, stdev: 0.577 } })), 'a', 'outcome_pass_rate').status, 'ok');
  assert.equal(row(compare(base(), withA({ outcome_pass_rate: { mean: 0.333, stdev: 0.577 } })), 'a', 'outcome_pass_rate').status, 'regression');
  assert.equal(row(compare(base(), withA({ tdd_ratio: { mean: 0.667, stdev: 0.577 } })), 'a', 'tdd_ratio').status, 'ok');
});

test('non-rate metric with sd 0 and --abs-tolerance 0: any worse value is flagged; a tolerance absorbs it', () => {
  const cand = withA({ readonly_writes: { mean: 0.333, stdev: 0.577 } });
  assert.equal(row(compare(base(), cand), 'a', 'readonly_writes').status, 'regression');
  assert.equal(row(compare(base(), cand, { absTolerance: 0.5 }), 'a', 'readonly_writes').status, 'ok');
});

test('S5: for a subset candidate [a], other baseline cases show "not run" and do not fail the comparison', () => {
  const cand = base();
  delete cand.cases.d;
  cand.meta.cases_run = ['a'];
  const res = compare(base(), cand);
  const notRun = res.rows.filter((r) => r.case === 'd');
  assert.equal(notRun.length, 1);
  assert.equal(notRun[0].status, 'not run');
  assert.equal(res.exitCode, 0);
});

test('S6: n/a in both baseline and candidate is shown as n/a and not flagged', () => {
  const r = row(compare(base(), base()), 'd', 'artifact_completeness');
  assert.equal(r.status, 'n/a');
  assert.equal(r.baseline, 'n/a');
  assert.equal(r.candidate, 'n/a');
});

// Task 3.8 (U1, D3): comparing across eval models or claude major versions is refused unless allowed.
test('a sonnet baseline vs an opus candidate exits 6 with "model mismatch"; --allow-env-mismatch applies normal rules', () => {
  const dir = tmpDir('aiflow-cmp-');
  const cand = path.join(dir, 'opus.json');
  const c = base(); c.meta.model = 'opus';
  fs.writeFileSync(cand, JSON.stringify(c));
  const r = cli(['--baseline', BASELINE, '--candidate', cand]);
  assert.equal(r.status, 6);
  assert.match(r.stderr, /model mismatch/);
  assert.equal(cli(['--baseline', BASELINE, '--candidate', cand, '--allow-env-mismatch']).status, 0);
});

test('a different claude major version also exits 6', () => {
  const c = base(); c.meta.claude_version = '3.0.1';
  const res = compare(base(), c);
  assert.equal(res.exitCode, 6);
  assert.match(res.envMismatch.join(), /claude major/);
  assert.equal(compare(base(), c, { allowEnvMismatch: true }).exitCode, 0);
  const minor = base(); minor.meta.claude_version = '2.2.0';
  assert.equal(compare(base(), minor).exitCode, 0);
});

// B2b Task 3.2 (REQ-014 S1, REQ-010 S2, design D8/D12): old baseline vs new-format candidate.
const V340 = () => JSON.parse(fs.readFileSync(path.join(HERE, '..', '..', 'baselines', 'v3.4.0-sonnet.json'), 'utf8'));
function newFormat(from = V340()) {
  const c = structuredClone(from);
  c.meta.observability = { nested_capture: 'transcripts', analyzer: 'b2b' };
  for (const cs of Object.values(c.cases)) {
    cs.self_delegation = { mean: 0, stdev: 0, n_applicable: 3 };
    cs.nested_capture = { complete: 3, partial: 0, failed: 0, not_applicable: 0 };
    cs.runs = [0, 1, 2].map((i) => ({ run_index: i, tokens_total: cs.tokens_total.mean, cost_usd: 1, wall_time_s: 1, nested_capture: 'complete' }));
  }
  return c;
}

test('compare(v3.4.0-sonnet baseline, new-format summary) runs; self_delegation shows "n/a (baseline)" (tracer)', () => {
  const res = compare(V340(), newFormat());
  assert.equal(row(res, 'a', 'self_delegation').status, 'n/a (baseline)');
});

test('fields the baseline lacks are "n/a (baseline)" and never regressions (REQ-014 S1)', () => {
  const c = newFormat();
  c.cases.a.self_delegation = { mean: 5, stdev: 0, n_applicable: 3 };
  const res = compare(V340(), c);
  assert.equal(row(res, 'a', 'self_delegation').status, 'n/a (baseline)');
  assert.ok(!res.rows.some((r) => r.metric === 'self_delegation' && r.status === 'regression'));
  assert.equal(row(compare(newFormat(), V340()), 'a', 'self_delegation').status, 'n/a (candidate)');
});

test('the observability note appears when the baseline predates nested capture, not between two new-format files (D8)', () => {
  assert.match(compare(V340(), newFormat()).notes.join('\n'), /baseline predates nested capture/);
  assert.deepEqual(compare(newFormat(), newFormat()).notes, []);
});

test('case d tokens more than 1 sd worse, driven by one run: the markdown lists its 3 per-run token values (REQ-010 S2)', async () => {
  const { formatReport } = await import('../compare.mjs');
  const b = V340();
  const c = newFormat();
  const { mean, stdev } = b.cases.d.tokens_total;
  c.cases.d.runs = [474000, Math.round(mean), Math.round(mean)].map((t, i) => ({ run_index: i, tokens_total: t, cost_usd: 1, wall_time_s: 1, nested_capture: 'complete' }));
  c.cases.d.tokens_total = { mean: Math.round(mean + 2 * stdev + 1), stdev: 1 };
  const md = formatReport(compare(b, c, { allowEnvMismatch: true }), { markdown: true });
  assert.match(md, /Per-run detail/);
  assert.match(md, /\| d \| tokens_total \| 474000, \d+, \d+ \|/);
  const within = newFormat();
  within.cases.d.tokens_total = { mean: mean + stdev / 2, stdev: 1 };
  assert.doesNotMatch(formatReport(compare(b, within, { allowEnvMismatch: true }), { markdown: true }), /Per-run detail/, 'seeded negative: within 1 sd, no block');
});

test('a candidate case missing from the baseline gets a "no baseline" row, never a regression (REQ-027 S2)', async () => {
  const { formatReport } = await import('../compare.mjs');
  const c = newFormat();
  for (const cs of ['g', 'f']) c.cases[cs] = { ...structuredClone(c.cases.a), outcome_pass_rate: { mean: 0, stdev: 0 } };
  const res = compare(V340(), c);
  assert.deepEqual(res.rows.filter((r) => r.case === 'f' || r.case === 'g').map(({ case: cs, metric, status }) => ({ case: cs, metric, status })),
    [{ case: 'f', metric: '*', status: 'no baseline' }, { case: 'g', metric: '*', status: 'no baseline' }]);
  assert.equal(res.regressions, 0);
  assert.equal(res.exitCode, 0);
  assert.match(formatReport(res, { markdown: true }), /^\| g \| \* \| {2}\| {2}\| {2}\| no baseline \|$/m);
});

test('new-format vs new-format: self_delegation is compared like any lower-is-better metric', () => {
  const c = newFormat();
  c.cases.a.self_delegation = { mean: 2, stdev: 0, n_applicable: 3 };
  assert.equal(row(compare(newFormat(), c), 'a', 'self_delegation').status, 'regression');
});

// B4 Task 3.4 (REQ-013 S2, R6, R12): the new metrics are informational and never block.
const ALPHA2 = () => JSON.parse(fs.readFileSync(path.join(HERE, '..', '..', 'baselines', 'v4.0.0-alpha.2-sonnet.json'), 'utf8'));
const B4 = ['routing_coverage', 'orchestrator_delegation', 'main_phase_skill_loads', 'tdd_instance'];
function b4Candidate(patch = {}) {
  const c = structuredClone(ALPHA2());
  for (const cs of Object.values(c.cases)) {
    cs.routing_coverage = { mean: 1, stdev: 0, n_applicable: 3 };
    cs.orchestrator_delegation = { mean: 0, stdev: 0, n_applicable: 3 };
    cs.main_phase_skill_loads = { mean: 0, stdev: 0, n_applicable: 3 };
    cs.tdd_instance = { by_index: [{ i: 1, pass: 3, n: 3 }, { i: 2, pass: 2, n: 3 }] };
  }
  Object.assign(c.cases.a, patch);
  return c;
}

test('B4: compare(alpha.2 baseline, B4 candidate) shows "n/a (baseline)" for the four metrics and no regression', () => {
  const res = compare(ALPHA2(), b4Candidate());
  for (const m of B4) assert.equal(row(res, 'a', m).status, 'n/a (baseline)', m);
  assert.equal(res.regressions, 0);
  assert.equal(res.exitCode, 0);
  assert.equal(row(res, 'a', 'tdd_instance').candidate, '1:3/3 2:2/3');
});

test('B4: an informational metric that got worse is reported but never counted as a regression', () => {
  const b = b4Candidate();
  const c = b4Candidate({ routing_coverage: { mean: 0, stdev: 0, n_applicable: 3 }, orchestrator_delegation: { mean: 5, stdev: 0, n_applicable: 3 } });
  const res = compare(b, c);
  assert.equal(row(res, 'a', 'routing_coverage').status, 'info: worse');
  assert.equal(row(res, 'a', 'orchestrator_delegation').status, 'info: worse');
  assert.equal(res.regressions, 0);
  assert.equal(res.exitCode, 0);
});

test('B4 negative control: a blocking metric (self_delegation) with the same worsening still regresses', () => {
  const b = b4Candidate({ self_delegation: { mean: 0, stdev: 0, n_applicable: 3 } });
  const c = b4Candidate({ self_delegation: { mean: 5, stdev: 0, n_applicable: 3 } });
  assert.equal(row(compare(b, c), 'a', 'self_delegation').status, 'regression');
});

// Built through summarize() so the summary keys, not names typed here, have to match the config metric names.
const CHAIN_METRICS = ['chain_spec_line', 'chain_plan_update', 'chain_name_kept', 'chain_dispositions', 'chain_verifier_full_fetch', 'chain_complete'];
async function caseGSummary({ complete, searchMisses }) {
  const { summarize } = await import('../summarize.mjs');
  const watchChain = { applicable: true, spec_old_behaviour: complete, plan_update: complete, dispositions: complete ? 1 : 0, dispositions_envelope: null, verifier_full_fetch: complete, name_kept: complete, complete };
  const runs = [0, 1, 2].map((i) => ({ case: 'g-e2e-change-truncate-ellipsis', run_index: i, harness_error: false, tokens: { total: 100 }, cli: { costUsd: 1, durationSeconds: 60 }, outcome: { pass: true }, tdd: { applicable: true, pass: true, ratio: 1 },
    watch_chain: watchChain, mock_audit: { search_misses: searchMisses, upsert_breaks: 0, misses: [], upsert_breaks_detail: [] } }));
  return summarize(runs, { ...ALPHA2().meta, cases_run: ['g'] });
}

test('chain metrics and mock_search_misses appear as informational rows; a worse chain_complete is "info: worse", never a regression', async () => {
  const { loadConfig } = await import('../lib/config.mjs');
  const res = compare(await caseGSummary({ complete: true, searchMisses: 0 }), await caseGSummary({ complete: false, searchMisses: 2 }), { config: loadConfig() });
  for (const m of [...CHAIN_METRICS, 'mock_search_misses']) {
    const r = row(res, 'g', m);
    assert.ok(r, `no row for ${m}`);
    assert.equal(r.status, 'info: worse', m);
  }
  assert.deepEqual([row(res, 'g', 'chain_complete').baseline, row(res, 'g', 'chain_complete').candidate], ['1', '0']);
  assert.equal(res.regressions, 0);
  assert.equal(res.exitCode, 0);
});
