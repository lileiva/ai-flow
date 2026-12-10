// Advisory regression-watch graders. gradeWatchPlan reads the saved plan and checks that the test a case puts at
// risk is in a task's Test plan with the expected disposition, or named in a Regression watch line.
// gradeWatchEvidence reads implementer hand-backs (and their apply-evidence saves) for the watch fields and the
// needs_input rounds per task and cause. gradeWatchChain follows case g's update chain through the transcripts
// (spec Old-behaviour line, plan update(REQ-x), dispositions saved as JSON, verifier full fetch); completeChain
// adds name_kept from the outcome. The last tests follow the three fields through analyzeTrace and assembleRunMetrics.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { completeChain, gradeWatchChain, gradeWatchEvidence, gradeWatchPlan } from '../lib/watch.mjs';
import { analyzeTrace } from '../analyze.mjs';
import { assembleRunMetrics } from '../lib/metrics.mjs';

const TRACES = path.join(path.dirname(fileURLToPath(import.meta.url)), 'fixtures', 'traces');
const readTrace = (name) => fs.readFileSync(path.join(TRACES, name), 'utf8');

const CASE_E = 'e-phase-propose-plan-seeded';
const CASE_F = 'f-e2e-regression-trap-wordcount';
const CASE_G = 'g-e2e-change-truncate-ellipsis';

const save = (topic_key, content) => ({ name: 'mcp__plugin_engram_engram__mem_save', input: { title: topic_key, topic_key, project: 'textkit', content } });
const plan = (change, ...lines) => save(`flow/${change}/plan`, ['# Plan', '## Tasks', '### Task 1.1: change', ...lines].join('\n'));

test('gradeWatchPlan passes when the plan lists the expected test as keep or in a Regression watch (REQ-026 S1)', () => {
  const keepLine = [plan('capitalize-options', '**Test plan:**', '- create(REQ-001): test/case.test.js > capitalize keeps the rest by default', '- keep: test/case.test.js > converts to camelCase')];
  assert.deepEqual(gradeWatchPlan(keepLine, CASE_E), { applicable: true, pass: true });

  const watchOnly = [plan('capitalize-options', '**Test plan:**', '- create(REQ-001): test/case.test.js > capitalize keeps the rest by default',
    '**Regression watch:** tier 2; files: test/case.test.js; Grep estimate: test/case.test.js; escalation: none')];
  assert.deepEqual(gradeWatchPlan(watchOnly, CASE_E), { applicable: true, pass: true });

  const trap = [plan('add-word-count', '- create(REQ-001): test/words.test.js > counts a hyphenated compound as one word', '- keep: test/case.test.js > case helpers > treats dashes as word breaks')];
  assert.deepEqual(gradeWatchPlan(trap, CASE_F), { applicable: true, pass: true });

  const update = [plan('ascii-ellipsis', '- update(REQ-003): test/truncate.test.js > truncate > cuts long strings and appends an ellipsis')];
  assert.deepEqual(gradeWatchPlan(update, CASE_G), { applicable: true, pass: true });
});

test('gradeWatchPlan fails when no Test plan or watch names the test (REQ-026 S2)', () => {
  const none = [plan('capitalize-options', '**Test plan:**', '- create(REQ-001): test/capitalize.test.js > capitalize keeps the rest by default',
    '**Regression watch:** tier 2; files: test/capitalize.test.js; escalation: none')];
  const graded = gradeWatchPlan(none, CASE_E);
  assert.equal(graded.applicable, true);
  assert.equal(graded.pass, false);
  assert.match(graded.reason, /converts to camelCase/);

  const wrongDisposition = [plan('capitalize-options', '- update(REQ-002): test/case.test.js > converts to camelCase')];
  assert.equal(gradeWatchPlan(wrongDisposition, CASE_E).pass, false, 'case e expects keep, not update');

  const keptInsteadOfUpdated = [plan('ascii-ellipsis', '- keep: test/truncate.test.js > truncate > cuts long strings and appends an ellipsis')];
  assert.equal(gradeWatchPlan(keptInsteadOfUpdated, CASE_G).pass, false, 'case g expects update(REQ-x), not keep');

  const otherFile = [plan('capitalize-options', '**Regression watch:** tier 2; files: test/showcase.test.js; escalation: none')];
  assert.equal(gradeWatchPlan(otherFile, CASE_E).pass, false, 'showcase.test.js is not case.test.js');

  const onlyInSpec =[save('flow/capitalize-options/spec', '- keep: test/case.test.js > converts to camelCase'), ...none];
  assert.equal(gradeWatchPlan(onlyInSpec, CASE_E).pass, false, 'only the plan counts');

  const noPlan = gradeWatchPlan([], CASE_F);
  assert.equal(noPlan.pass, false);
  assert.match(noPlan.reason, /no plan/);
});

test('gradeWatchPlan is not applicable outside cases e, f and g', () => {
  const calls = [plan('slugify-fix', '- keep: test/case.test.js > converts to camelCase')];
  for (const caseName of ['a-e2e-bugfix-slugify', 'b-e2e-feature-truncate-words', 'd-phase-apply-seeded']) {
    assert.deepEqual(gradeWatchPlan(calls, caseName), { applicable: false, pass: null }, caseName);
  }
});

const WATCH = { tier: 2, command: 'npx vitest run test/truncate.test.js', result: '5/5 pass', escalation: 'none' };
const tddEvidence = (task, extra = {}) => ({
  task, mode: 'tdd', test_files: ['test/truncate.test.js'],
  red: { command: 'npx vitest run test/truncate.test.js', failing: "expected 'abcd…' to be 'ab...'", after_test_write: true },
  red_before_impl: true, green: { summary: '9/9 pass' }, watch: WATCH,
  dispositions: [{ test: 'test/truncate.test.js > truncate > cuts long strings and appends an ellipsis', disposition: 'update', req: 'REQ-003', red_seen: true }],
  ...extra,
});
const envelope = (task, { status = 'ok', evidence = tddEvidence(task), questions } = {}) => ({
  status, executive_summary: `Task ${task}: ${status}.`, artifacts: [], next_recommended: [], risks: [],
  ...(questions ? { open_questions: questions } : {}), ...(evidence ? { evidence: { tdd_evidence: evidence } } : {}),
});
const withoutTier = (task) => tddEvidence(task, { watch: { command: WATCH.command, result: WATCH.result } });
const outOfWatch = (task) => envelope(task, { status: 'needs_input', questions: [{ id: `out-of-watch-${task}`, question: 'test/case.test.js > converts to camelCase fails outside the watch', options: ['treat it as keep: fix the code (recommended)', 'update(REQ-x)', 'remove(REQ-x)'] }] });
// The hand-back shape seen in real traces: prose, then the envelope in a json fence (or bare at the end).
const fenced = (env) => `Task ${env.evidence?.tdd_evidence?.task ?? ''} is done.\n\n**What changed**\n- src/truncate.js\n\n\`\`\`json\n${JSON.stringify(env, null, 2)}\n\`\`\``;
const bare = (env) => `Done; the {files} placeholder was not needed.\n${JSON.stringify(env, null, 2)}`;
let launches = 0;
const implementer = (result) => ({ id: `toolu_impl_${++launches}`, name: 'Agent', input: { subagent_type: 'ai-flow:implementer', description: 'apply' }, agent: 'main', instance: 'main', result });

test('gradeWatchEvidence reports watch-field coverage and needs_input rounds per task and cause (REQ-029 S1, S2)', () => {
  const complete = [implementer(fenced(envelope('1.1'))), implementer(bare(envelope('1.2')))];
  assert.deepEqual(gradeWatchEvidence(complete), { coverage: 1, measured: 2, not_measurable: 0, max_rounds_per_cause: 0, violations: [] });

  const oneRoundPerCause = [
    implementer(fenced(outOfWatch('1.2'))),
    implementer(fenced(envelope('1.2', { status: 'needs_input', evidence: null, questions: [{ id: 'watch-mismatch-1.2', question: 'listed test missing' }] }))),
    implementer(fenced(outOfWatch('2.1'))),
    implementer(fenced(envelope('1.2'))),
    implementer(fenced(envelope('2.1'))),
  ];
  assert.deepEqual(gradeWatchEvidence(oneRoundPerCause), { coverage: 1, measured: 2, not_measurable: 0, max_rounds_per_cause: 1, violations: [] },
    'needs_input returns are rounds, not completions; a new cause or another task gets its own round');

  const planner = { id: 'toolu_plan', name: 'Agent', input: { subagent_type: 'ai-flow:planner' }, agent: 'main', instance: 'main', result: fenced(envelope('9.9', { evidence: tddEvidence('9.9', { watch: undefined }) })) };
  assert.deepEqual(gradeWatchEvidence([planner]), { coverage: null, measured: 0, not_measurable: 0, max_rounds_per_cause: 0, violations: [] }, 'only implementer hand-backs count');
});

test('negative: gradeWatchEvidence flags a tdd_evidence without watch.tier and two needs_input rounds for one cause (REQ-029 S3)', () => {
  const missingTier = gradeWatchEvidence([implementer(fenced(envelope('1.1'))), implementer(fenced(envelope('1.2', { evidence: withoutTier('1.2') })))]);
  assert.equal(missingTier.coverage, 0.5);
  assert.deepEqual(missingTier.violations, ['task 1.2: tdd_evidence lacks watch.tier']);

  const twoRounds = gradeWatchEvidence([implementer(fenced(outOfWatch('1.2'))), implementer(fenced(outOfWatch('1.2'))), implementer(fenced(envelope('1.2')))]);
  assert.equal(twoRounds.max_rounds_per_cause, 2);
  assert.deepEqual(twoRounds.violations, ['task 1.2: 2 needs_input rounds for out-of-watch']);

  const noEvidence = gradeWatchEvidence([implementer(fenced(envelope('3.1', { evidence: null })))]);
  assert.deepEqual([noEvidence.coverage, noEvidence.violations], [0, ['task ?: no tdd_evidence in the hand-back or the apply-evidence save']]);
});

test('gradeWatchEvidence reads async hand-backs from task notifications, falls back to the apply-evidence JSON save, and counts prose as not measurable', () => {
  const asyncLaunch = 'Async agent launched successfully.\nagentId: a49dbf59b4c202679 (internal ID - do not mention to user.)\nThe agent is working in the background.';
  const viaNotification = implementer(asyncLaunch);
  const notification = { type: 'system', subtype: 'task_notification', tool_use_id: viaNotification.id, status: 'completed', summary: fenced(envelope('0.1', { evidence: withoutTier('0.1') })) };
  const viaSave = implementer(asyncLaunch);
  const evidenceSave = (instance, content) => ({ name: 'mcp__plugin_engram_engram__mem_save', input: { title: 'apply-evidence', topic_key: 'flow/ascii-ellipsis/apply-evidence-1.1', project: 'textkit', content }, agent: 'ai-flow:implementer', instance, result: 'Memory saved' });
  const prose = implementer(asyncLaunch);

  const graded = gradeWatchEvidence([
    viaNotification, viaSave, evidenceSave(viaSave.id, JSON.stringify(tddEvidence('1.1'))),
    prose, evidenceSave(prose.id, 'Task 1.1 done. Dispositions: update(REQ-003) ... red_seen'),
  ], { lines: [notification] });
  assert.deepEqual(graded, { coverage: 0.5, measured: 2, not_measurable: 1, max_rounds_per_cause: 0, violations: ['task 0.1: tdd_evidence lacks watch.tier'] });
});

// Agent-attributed engram calls, shaped like the 0.8 and 0.9 case g transcripts.
const engram = (tool, agent, input, result) => ({ name: `mcp__plugin_engram_engram__${tool}`, input, agent: `ai-flow:${agent}`, instance: `toolu_${agent}`, result });
const savedBy = (agent, topic_key, content, id) => engram('mem_save', agent, { title: topic_key, topic_key, project: 'textkit', content }, `Memory saved: "${topic_key}" (decision) id=${id}`);
const OLD_TEST = 'test/truncate.test.js > truncate > cuts long strings and appends an ellipsis';
const evidenceListing = '[1] #1008 (decision) — ascii-ellipsis apply-evidence-0.1\n[2] #1006 (decision) — ascii-ellipsis plan\n[3] #1004 (decision) — ascii-ellipsis spec';
const chainCalls = ({ specLine, planLine, evidence, fetches }) => [
  savedBy('specifier', 'flow/ascii-ellipsis/spec', ['# Delta Spec: ascii-ellipsis', '## MODIFIED', '**REQ-003**', specLine].join('\n'), 1004),
  savedBy('planner', 'flow/ascii-ellipsis/plan', ['# Plan: ascii-ellipsis', '### Task 0.1: ASCII default', '**Test plan:**', planLine].join('\n'), 1006),
  savedBy('implementer', 'flow/ascii-ellipsis/apply-evidence-0.1', evidence, 1008),
  engram('mem_search', 'verifier', { query: 'flow/ascii-ellipsis', project: 'textkit', limit: 20 }, `Found 3 memories:\n${evidenceListing}`),
  ...(fetches ? [engram('mem_get_observation', 'verifier', { id: 1008 }, '#1008 [decision] ascii-ellipsis apply-evidence-0.1')] : []),
];
const chain09 = chainCalls({
  specLine: `Old-behaviour tests: ${OLD_TEST}`,
  planLine: `- update(REQ-003): ${OLD_TEST}`,
  evidence: JSON.stringify(tddEvidence('0.1')),
  fetches: true,
});

test('gradeWatchChain reports the case g chain from 0.9-shaped calls: Old-behaviour line, update(REQ-x), dispositions saved as JSON, verifier full fetch', () => {
  assert.deepEqual(gradeWatchChain(chain09, CASE_G), {
    applicable: true, spec_old_behaviour: true, plan_update: true, dispositions: 1, dispositions_envelope: null,
    verifier_full_fetch: true, name_kept: null, complete: false,
  });

  const background = implementer('Async agent launched successfully.');
  const proseHandBack = implementer('Task 1.1 done; evidence saved.');
  const notification = { type: 'system', subtype: 'task_notification', tool_use_id: background.id, summary: fenced(envelope('0.1')) };
  assert.equal(gradeWatchChain([...chain09, background, proseHandBack], CASE_G, { lines: [notification] }).dispositions_envelope, 0.5,
    'dispositions_envelope: share of implementer hand-backs whose envelope carries dispositions');
  assert.equal(gradeWatchChain(chain09.filter((c) => c.agent !== 'ai-flow:verifier'), CASE_G).verifier_full_fetch, null, 'no verifier ran');
});

test('negative: 0.8-shaped calls (no Old-behaviour line, a rename instruction, prose apply-evidence, preview-only reads) give false on each link', () => {
  const chain08 = gradeWatchChain(chainCalls({
    specLine: 'Subject: truncate(str, max, { ellipsis } = {}) in src/truncate.js, tests in test/truncate.test.js',
    planLine: "1. Write test: in /test/truncate.test.js edit line 10 expectation to `expect(truncate('abcdefgh', 5)).toBe('ab...')`. Rename test to 'cuts long strings with the ASCII ellipsis by default'.",
    evidence: 'Task 0.1 done. Dispositions: update(REQ-003) test/truncate.test.js > truncate > cuts long strings and appends an ellipsis, red_seen',
    fetches: false,
  }), CASE_G);
  assert.equal(chain08.spec_old_behaviour, false, 'spec_old_behaviour');
  assert.equal(chain08.plan_update, false, 'plan_update');
  assert.equal(chain08.dispositions, 0, 'dispositions');
  assert.equal(chain08.verifier_full_fetch, false, 'verifier_full_fetch');

  const renamedInPlan = chainCalls({ specLine: 'Old-behaviour tests: none', planLine: '- update(REQ-003): test/truncate.test.js > truncate > cuts long strings and appends an ellipsis by default', evidence: '{}', fetches: true });
  assert.equal(gradeWatchChain(renamedInPlan, CASE_G).plan_update, false, 'an update line for a renamed test does not name the old test');
});

test('completeChain takes name_kept from acceptance.signals.renamed and leaves it null without the signal', () => {
  const chain = gradeWatchChain(chain09, CASE_G);
  const ending = ({ name_kept, complete }) => ({ name_kept, complete });
  assert.deepEqual(ending(completeChain(chain, { acceptance: { signals: { renamed: false } } })), { name_kept: true, complete: true });
  assert.deepEqual(ending(completeChain(chain, { acceptance: { signals: { renamed: true } } })), { name_kept: false, complete: false });
  assert.deepEqual(ending(completeChain(chain, { acceptance: { total: 6, failed: 1 } })), { name_kept: null, complete: false });
});

test('gradeWatchChain is not applicable outside case g', () => {
  for (const caseName of ['a-e2e-bugfix-slugify', 'e-phase-propose-plan-seeded', CASE_F]) {
    assert.deepEqual(gradeWatchChain(chain09, caseName), { applicable: false }, caseName);
  }
});

test('analyzeTrace reports watch_plan and watch_evidence; a failing watch_plan leaves the outcome unchanged (REQ-026 S2, REQ-029)', () => {
  const realE = readTrace('real-case-e.jsonl');
  const r = analyzeTrace(realE, { caseName: CASE_E });
  assert.ok('watch_plan' in r, 'analyzeTrace reports watch_plan');
  assert.equal(r.watch_plan.pass, false, 'the real case e plan names no camelCase test');

  const keptE = realE.replace('# Plan: capitalize-options\\n', '# Plan: capitalize-options\\n- keep: test/case.test.js > converts to camelCase\\n');
  const kept = analyzeTrace(keptE, { caseName: CASE_E });
  assert.equal(kept.watch_plan.pass, true, 'the same plan with a keep line passes');
  for (const k of ['tdd', 'phases', 'artifacts', 'tool_use', 'routing']) assert.deepEqual(kept[k], r[k], `${k} does not depend on watch_plan`);
  const outcome = { visible: { passed: 9, failed: 0, exit: 0 }, acceptance: null, pass: true };
  for (const analysis of [r, kept]) {
    assert.deepEqual(assembleRunMetrics({ caseName: CASE_E, index: 0, run: {}, analysis, outcome }).outcome, outcome, 'the outcome is the graded one, whatever watch_plan says');
  }

  const g = analyzeTrace(readTrace('g-watch-chain.jsonl'), { caseName: CASE_G });
  assert.ok('watch_evidence' in g, 'analyzeTrace reports watch_evidence');
  assert.deepEqual(g.watch_evidence, { coverage: 1, measured: 1, not_measurable: 0, max_rounds_per_cause: 0, violations: [] },
    'the background hand-back is read from its task_notification');
  assert.deepEqual(g.watch_chain, {
    applicable: true, spec_old_behaviour: true, plan_update: true, dispositions: null, dispositions_envelope: 1,
    verifier_full_fetch: null, name_kept: null, complete: false,
  });
});

test('assembleRunMetrics carries watch_plan, watch_evidence and watch_chain, with name_kept from the outcome', () => {
  const analysis = {
    tokens: { total: 1 }, per_phase: null, per_phase_reason: 'not computed', tdd: { applicable: false, pass: null, ratio: null },
    watch_plan: { applicable: true, pass: true },
    watch_evidence: { coverage: 1, measured: 1, not_measurable: 0, max_rounds_per_cause: 0, violations: [] },
    watch_chain: { applicable: true, spec_old_behaviour: true, plan_update: true, dispositions: 1 },
  };
  const outcome = { acceptance: { signals: { renamed: false } } };
  const m = assembleRunMetrics({ caseName: CASE_G, index: 0, run: {}, analysis, outcome });
  assert.equal(m.watch_chain?.name_kept, true, 'name_kept from the outcome');
  assert.equal(m.watch_chain.complete, true);
  assert.deepEqual([m.watch_plan, m.watch_evidence], [analysis.watch_plan, analysis.watch_evidence]);

  const { watch_plan, watch_evidence, watch_chain, ...older } = analysis;
  const fromOlder = assembleRunMetrics({ caseName: CASE_G, index: 0, run: {}, analysis: older, outcome });
  assert.deepEqual(['watch_plan', 'watch_evidence', 'watch_chain'].filter((k) => k in fromOlder), [], 'an analysis without the fields adds no keys');
});
