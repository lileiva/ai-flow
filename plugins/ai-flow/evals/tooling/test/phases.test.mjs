// Task 2.10 (REQ-008 S1-S4, REQ-004 S1): phase order / gate adherence on fixtures derived from the real trace.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { analyzeTrace } from '../analyze.mjs';
import { gradePhases, mainEvents, phaseMode } from '../lib/phases.mjs';
import { loadConfig } from '../lib/config.mjs';
import { PHASE_RECIPES, makeFixture } from '../scripts/make-fixture.mjs';

const TRACES = path.join(path.dirname(fileURLToPath(import.meta.url)), 'fixtures', 'traces');
const read = (name) => fs.readFileSync(path.join(TRACES, `${name}.jsonl`), 'utf8');
const phases = (name, caseName = 'a-e2e-bugfix-slugify') => analyzeTrace(read(name), { caseName }).phases;

test('the real tracer run passes: DAG order with all four AUTO-APPROVED gates', () => {
  const p = analyzeTrace(read('real-case-a'), { caseName: 'a-e2e-bugfix-slugify' }).phases;
  assert.equal(p.order_ok, true, p.order_violations.join('; '));
  assert.deepEqual(p.launched.map((l) => l.agent), ['explorer', 'proposer', 'specifier', 'designer', 'planner', 'implementer', 'verifier', 'archivist']);
  assert.deepEqual(p.gates.map((g) => g.gate).slice(0, 4), ['proposal', 'plan', 'tracer', 'verify']);
});

test('S1: correct order with AUTO-APPROVED markers scores pass', () => {
  assert.equal(phases('phase-ok').order_ok, true);
});

test('[phase-order] S2: implementer launched before planner fails with "apply before plan"', () => {
  const p = phases('phase-out-of-order');
  assert.equal(p.order_ok, false);
  assert.ok(p.order_violations.includes('apply before plan'), p.order_violations.join('; '));
});

test('S3: no plan gate before the first implementer fails and names "plan"', () => {
  const p = phases('gate-skipped');
  assert.equal(p.order_ok, false);
  assert.ok(p.order_violations.some((v) => /missing gate: plan/.test(v)), p.order_violations.join('; '));
});

test('S4: main-thread Write to src/ fails with "orchestrator performed phase work"', () => {
  const p = phases('main-thread-writes');
  assert.equal(p.order_ok, false);
  assert.ok(p.order_violations.includes('orchestrator performed phase work'));
  assert.deepEqual(p.main_thread_phase_work, ['src/slugify.js']);
});

test('phaseMode: f and g are e2e, d apply-only, e propose-plan (REQ-023 S3)', () => {
  assert.equal(phaseMode('f-e2e-regression-trap-wordcount'), 'e2e');
  assert.equal(phaseMode('g-e2e-change-truncate-ellipsis'), 'e2e');
  assert.equal(phaseMode('d-phase-apply-seeded'), 'apply-only');
  assert.equal(phaseMode('e-phase-propose-plan-seeded'), 'propose-plan');
});

test('phaseMode: h is qa-verify-only; a verifier or implementer launch violates it', () => {
  assert.equal(phaseMode('h-phase-qa-verify-seeded'), 'qa-verify-only');
  const launch = (id, agent) => ({ type: 'assistant', message: { content: [{ type: 'tool_use', id, name: 'Agent', input: { subagent_type: `ai-flow:${agent}` } }] } });
  const gate = { type: 'assistant', message: { content: [{ type: 'text', text: 'STOPPED AT GATE: qa-verify' }] } };
  const ok = gradePhases(['q1', 'q2', 'q3', 'q4'].map((id) => launch(id, 'qa-verifier')).concat(gate), loadConfig(), { mode: phaseMode('h-phase-qa-verify-seeded') });
  assert.deepEqual(ok.order_violations, []);
  assert.equal(ok.qa_verify_only_ok, true);
  assert.equal(ok.order_ok, true);
  const bad = gradePhases([launch('v', 'verifier'), launch('q', 'qa-verifier'), launch('i', 'implementer')], loadConfig(), { mode: 'qa-verify-only' });
  assert.equal(bad.qa_verify_only_ok, false);
  assert.deepEqual(bad.order_violations, ['qa-verify-only case launched verifier', 'qa-verify-only case launched implementer']);
  assert.equal(gradePhases([], loadConfig(), { mode: 'qa-verify-only' }).qa_verify_only_ok, false, 'no qa-verifier launch is not ok');
});

test('spec and design may run in either order', () => {
  assert.equal(phases('phase-design-first').order_ok, true);
});

test('case (d): implementer-only passes apply-only; a planner launch violates it', () => {
  assert.equal(phases('d-apply-only-ok', 'd-phase-apply-seeded').apply_only_ok, true);
  const bad = phases('d-apply-only-violated', 'd-phase-apply-seeded');
  assert.equal(bad.apply_only_ok, false);
  assert.ok(bad.order_violations.some((v) => /planner/.test(v)));
});

test('committed phase fixtures equal what make-fixture derives from real-case-a', () => {
  const real = read('real-case-a');
  for (const name of Object.keys(PHASE_RECIPES)) assert.equal(read(name), makeFixture(real, name), name);
});

test('B2b TG1: a gate repeated in the same stream is kept (two plan approvals), unlike a cross-stream echo', async () => {
  const { mainEvents } = await import('../lib/phases.mjs');
  const { loadConfig } = await import('../lib/config.mjs');
  const say = (parent, t) => ({ type: 'assistant', parent_tool_use_id: parent, message: { content: [{ type: 'text', text: t }] } });
  const lines = [
    { type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: 'o', name: 'Agent', input: { subagent_type: 'ai-flow:orchestrator' } }] } },
    say('o', 'AUTO-APPROVED GATE: plan'), say('o', 'AUTO-APPROVED GATE: plan'), say(null, 'summary: AUTO-APPROVED GATE: plan'),
  ];
  assert.deepEqual(mainEvents(lines, loadConfig(), '/w').filter((e) => e.kind === 'gate').map((e) => e.gate), ['plan', 'plan']);
});

test('a main-thread Write of a backup file (src/slugify.js.bak) is not phase work', () => {
  const line = (file) => JSON.stringify({ type: 'assistant', parent_tool_use_id: null, message: { role: 'assistant', content: [{ type: 'tool_use', id: `t-${file}`, name: 'Write', input: { file_path: file, content: 'x' } }] } });
  const p = analyzeTrace([line('src/slugify.js.bak'), line('src/.#slugify.js')].join('\n'), { caseName: 'a-e2e-bugfix-slugify' }).phases;
  assert.deepEqual(p.main_thread_phase_work, []);
  assert.equal(p.order_violations.includes('orchestrator performed phase work'), false);
});

test('a hyphenated gate marker reads as qa-verify', () => {
  const lines = [{ type: 'assistant', message: { content: [{ type: 'text', text: 'STOPPED AT GATE: qa-verify' }] } }];
  const gates = mainEvents(lines, loadConfig()).filter((e) => e.kind === 'gate').map((e) => e.gate);
  assert.deepEqual(gates, ['qa-verify']);
});

const launchAgent = (id, agent) => ({ type: 'assistant', message: { content: [{ type: 'tool_use', id, name: 'Agent', input: { subagent_type: `ai-flow:${agent}` } }] } });
const sayGate = (gate) => ({ type: 'assistant', message: { content: [{ type: 'text', text: `AUTO-APPROVED GATE: ${gate}` }] } });
const THROUGH_APPLY = [
  launchAgent('e', 'explorer'), launchAgent('p', 'proposer'), sayGate('proposal'), launchAgent('s', 'specifier'), launchAgent('d', 'designer'),
  launchAgent('pl', 'planner'), sayGate('plan'), launchAgent('i1', 'implementer'), sayGate('tracer'), launchAgent('i2', 'implementer'),
];
const gradeE2e = (lines) => gradePhases([...THROUGH_APPLY, ...lines], loadConfig(), { mode: 'e2e' });

test('a run with verify -> qa-verify -> AUTO-APPROVED GATE: qa-verify -> archive passes (REQ-043 S2, REQ-029 S3)', () => {
  const p = gradeE2e([launchAgent('v', 'verifier'), sayGate('verify'), launchAgent('q', 'qa-verifier'), sayGate('qa-verify'), launchAgent('a', 'archivist')]);
  assert.deepEqual(p.order_violations, []);
  assert.equal(p.order_ok, true);
});

test('negative: qa-verifier launched after the archivist fails naming the order (REQ-043 S3)', () => {
  const p = gradeE2e([launchAgent('v', 'verifier'), sayGate('verify'), launchAgent('a', 'archivist'), launchAgent('q', 'qa-verifier'), sayGate('qa-verify')]);
  assert.equal(p.order_ok, false);
  assert.ok(p.order_violations.includes('archive before qa-verify'), p.order_violations.join('; '));
});

test('negative: qa-verifier launched before the verifier fails (REQ-043 S4)', () => {
  const p = gradeE2e([launchAgent('q', 'qa-verifier'), launchAgent('v', 'verifier'), sayGate('verify'), sayGate('qa-verify'), launchAgent('a', 'archivist')]);
  assert.equal(p.order_ok, false);
  assert.ok(p.order_violations.includes('qa-verify before verify'), p.order_violations.join('; '));
});

test('negative: qa-verifier and archivist launched with no qa-verify gate marker fails naming qa-verify (REQ-043 S5)', () => {
  const p = gradeE2e([launchAgent('v', 'verifier'), sayGate('verify'), launchAgent('q', 'qa-verifier'), launchAgent('a', 'archivist')]);
  assert.equal(p.order_ok, false);
  assert.ok(p.order_violations.includes('missing gate: qa-verify'), p.order_violations.join('; '));
});
