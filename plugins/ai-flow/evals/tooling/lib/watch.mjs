// Advisory regression-watch graders. They are reported beside the outcome and never change it.
// The plan text comes from artifactTexts, so planner saves inside subagent transcripts count too.
import { artifactTexts } from './artifacts.mjs';
import { escapeRegExp } from './scrub.mjs';
import { roles } from './config.mjs';

const KEEP = /\bkeep\b/i;
const UPDATE = /\bupdate\(REQ-\d+\)/i;

/** The existing test each case puts at risk, and the disposition a plan that saw it gives it. */
const AT_RISK = {
  e: { file: 'test/case.test.js', name: 'converts to camelCase', disposition: KEEP },
  f: { file: 'test/case.test.js', name: 'treats dashes as word breaks', disposition: KEEP },
  g: { file: 'test/truncate.test.js', name: 'cuts long strings and appends an ellipsis', disposition: UPDATE },
};

const caseId = (caseName) => String(caseName ?? '').split('-')[0];
const includesText = (line, text) => line.toLowerCase().includes(text.toLowerCase());
const namesFile = (line, file) => new RegExp(`(?:^|[^\\w.-])${escapeRegExp(file.split('/').at(-1))}\\b`, 'i').test(line);

/**
 * { applicable, pass, reason? }: pass when a plan line gives the case's at-risk test its expected disposition, or a
 * Regression watch line names the test or its file. Not applicable (pass null) outside cases e, f and g.
 */
export function gradeWatchPlan(calls, caseName) {
  const expected = AT_RISK[caseId(caseName)];
  if (!expected) return { applicable: false, pass: null };
  const text = artifactTexts(calls).plan.join('\n');
  if (!text.trim()) return { applicable: true, pass: false, reason: 'no plan saved' };
  const lines = text.split('\n');
  const listed = lines.some((l) => expected.disposition.test(l) && includesText(l, expected.name));
  const watched = lines.some((l) => /regression watch/i.test(l) && (includesText(l, expected.name) || namesFile(l, expected.file)));
  if (listed || watched) return { applicable: true, pass: true };
  return { applicable: true, pass: false, reason: `no Test plan line gives ${expected.file} > ${expected.name} its disposition and no Regression watch line names it` };
}

/** Top-level {...} spans of text, in order. Quotes count only inside braces, so prose apostrophes do not matter. */
function braceSpans(text) {
  const spans = [];
  let depth = 0, start = -1, inString = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (inString) {
      if (ch === '\\') i++;
      else if (ch === '"') inString = false;
    } else if (ch === '"' && depth > 0) inString = true;
    else if (ch === '{') { if (depth++ === 0) start = i; }
    else if (ch === '}' && depth > 0 && --depth === 0) spans.push(text.slice(start, i + 1));
  }
  return spans;
}

/** The last JSON object in a hand-back or a save: a json fence first, else a bare object. null when none parses. */
export function lastJsonObject(text) {
  const fences = [...String(text ?? '').matchAll(/```(?:json)?[ \t]*\n([\s\S]*?)```/g)].map((m) => m[1]);
  for (const candidate of [...fences.reverse(), ...braceSpans(String(text ?? '')).reverse()]) {
    try {
      const value = JSON.parse(candidate);
      if (value && typeof value === 'object' && !Array.isArray(value)) return value;
    } catch { /* not JSON: try the next candidate */ }
  }
  return null;
}

const WATCH_FIELDS = ['command', 'tier', 'result'];
const NOT_COMPLETIONS = new Set(['needs_input', 'blocked', 'error']);
const present = (v) => v !== undefined && v !== null && v !== '';
/** A watch question id is `{cause}-{task}`, e.g. out-of-watch-1.2; the cause is what the coordinator caps on. */
const causeAndTask = (id) => {
  const m = String(id ?? 'unnamed').match(/^(.+?)-(\d+(?:\.\d+)*[a-z]?)$/);
  return m ? { cause: m[1], task: m[2] } : { cause: String(id ?? 'unnamed'), task: null };
};
/** A saved apply-evidence holds the tdd_evidence verbatim; an envelope saved whole is accepted too. */
const savedTddEvidence = (value) => value?.evidence?.tdd_evidence ?? (value && ('task' in value || 'watch' in value) ? value : null);
const APPLY_EVIDENCE = /\/apply-evidence-[^/]+$/;
const share = (hits, total) => (total ? Math.round((hits / total) * 1000) / 1000 : null);
const isEngram = (call, tool) => call.name.endsWith(`__${tool}`);
const evidenceSavesBy = (calls, shortName) => calls.filter((c) => isEngram(c, 'mem_save') && shortName(c.agent) === 'implementer' && APPLY_EVIDENCE.test(String(c.input?.topic_key ?? '')));

/** Implementer launches with their hand-back envelope (task_notification summary for background launches). */
function implementerHandBacks(calls, lines, shortName) {
  const summaries = new Map(lines.filter((o) => o.type === 'system' && o.subtype === 'task_notification' && typeof o.summary === 'string').map((o) => [o.tool_use_id, o.summary]));
  return calls.filter((c) => (c.name === 'Agent' || c.name === 'Task') && shortName(c.input?.subagent_type) === 'implementer')
    .map((launch) => ({ launch, env: lastJsonObject(summaries.get(launch.id) ?? launch.result) }));
}

/**
 * Watch evidence from implementer launches (REQ-029): { coverage, measured, not_measurable, max_rounds_per_cause,
 * violations }. A launch's hand-back is its task_notification summary in `lines` (background launches) or the call
 * result. Its tdd_evidence comes from the hand-back envelope, else from its own apply-evidence save. A launch with
 * neither as JSON (older prose saves) is not measurable, not a failure. coverage = share of measured completions
 * whose tdd_evidence has watch.command, watch.tier and watch.result (null when none). needs_input returns are rounds,
 * grouped by task and cause; more than one round in a group is a violation.
 */
export function gradeWatchEvidence(calls, { lines = [] } = {}) {
  const { shortName } = roles();
  const lastSave = new Map(evidenceSavesBy(calls, shortName).map((c) => [c.instance, c.input.content]));
  const violations = [];
  const rounds = new Map();
  let measured = 0, covered = 0, notMeasurable = 0;
  for (const { launch, env } of implementerHandBacks(calls, lines, shortName)) {
    const tddEvidence = env?.evidence?.tdd_evidence ?? savedTddEvidence(lastJsonObject(lastSave.get(launch.id)));
    if (env?.status === 'needs_input') {
      const groups = new Set((env.open_questions ?? []).map((q) => causeAndTask(q.id)).map(({ cause, task }) => JSON.stringify([tddEvidence?.task ?? task ?? '?', cause])));
      for (const key of groups) rounds.set(key, (rounds.get(key) ?? 0) + 1);
    }
    if (NOT_COMPLETIONS.has(env?.status)) continue;
    if (!env && !tddEvidence) { notMeasurable++; continue; }
    measured++;
    if (!tddEvidence) { violations.push('task ?: no tdd_evidence in the hand-back or the apply-evidence save'); continue; }
    const missing = WATCH_FIELDS.filter((f) => !present(tddEvidence.watch?.[f]));
    if (missing.length === 0) covered++;
    for (const f of missing) violations.push(`task ${tddEvidence.task ?? '?'}: tdd_evidence lacks watch.${f}`);
  }
  for (const [key, n] of rounds) {
    const [task, cause] = JSON.parse(key);
    if (n > 1) violations.push(`task ${task}: ${n} needs_input rounds for ${cause}`);
  }
  return {
    coverage: share(covered, measured),
    measured, not_measurable: notMeasurable,
    max_rounds_per_cause: Math.max(0, ...rounds.values()),
    violations,
  };
}

const CHAIN_CASES = new Set(['g']);
const OLD_BEHAVIOUR_LINE = /old-behaviou?r tests:/i;
const hasDispositions = (value) => Array.isArray(value?.evidence?.tdd_evidence?.dispositions ?? value?.dispositions);
const savedId = (result) => Number(String(result ?? '').match(/\bid=(\d+)/)?.[1]) || null;
const listedIds = (result) => [...String(result ?? '').matchAll(/#(\d+)\b/g)].map((m) => Number(m[1]));
/** The file, then any `>`-joined describe names, then the test name with nothing appended to it. */
const namesTest = (line, { file, name }) => new RegExp(
  `(?:^|[^\\w.-])${escapeRegExp(file.split('/').at(-1))}\\s*>\\s*(?:[^>\\n]*>\\s*)*['"\`]?${escapeRegExp(name)}(?!\\s*\\w)`, 'i').test(line);

/**
 * true when every apply-evidence ID a verifier search listed is fetched afterwards by a verifier mem_get_observation,
 * because search previews are cut. false when the verifier listed none of the saved IDs. null when no verifier call
 * was captured or no apply-evidence ID was saved.
 */
function verifierFullFetch(calls, evidenceIds, shortName) {
  const verifier = calls.map((call, at) => ({ call, at })).filter(({ call }) => shortName(call.agent) === 'verifier');
  if (!verifier.length || !evidenceIds.size) return null;
  const listed = verifier.filter(({ call }) => isEngram(call, 'mem_search'))
    .flatMap(({ call, at }) => listedIds(call.result).filter((id) => evidenceIds.has(id)).map((id) => ({ id, at })));
  const fetches = verifier.filter(({ call }) => isEngram(call, 'mem_get_observation'));
  return listed.length > 0 && listed.every(({ id, at }) => fetches.some(({ call, at: later }) => later > at && Number(call.input?.id) === id));
}

/**
 * Case g's update chain from the transcripts (decision case-g-chain): the spec's Old-behaviour line and a plan
 * update(REQ-x) line name the old test; dispositions = share of apply-evidence keys whose latest implementer save is
 * JSON with a dispositions array; dispositions_envelope = the same share over implementer hand-backs that completed;
 * verifier_full_fetch as above. name_kept and complete come from completeChain once the outcome is known.
 */
export function gradeWatchChain(calls, caseName, { lines = [] } = {}) {
  const id = caseId(caseName);
  if (!CHAIN_CASES.has(id)) return { applicable: false };
  const oldTest = AT_RISK[id];
  const { shortName } = roles();
  const { spec, plan } = artifactTexts(calls);
  const textLines = (texts) => texts.join('\n').split('\n');
  const evidenceSaves = evidenceSavesBy(calls, shortName);
  const latestSaves = [...new Map(evidenceSaves.map((c) => [c.input.topic_key, c])).values()];
  const completions = implementerHandBacks(calls, lines, shortName).filter(({ env }) => !NOT_COMPLETIONS.has(env?.status));
  return completeChain({
    applicable: true,
    spec_old_behaviour: textLines(spec).some((l) => OLD_BEHAVIOUR_LINE.test(l) && namesTest(l, oldTest)),
    plan_update: textLines(plan).some((l) => UPDATE.test(l) && namesTest(l, oldTest)),
    dispositions: share(latestSaves.filter((c) => hasDispositions(lastJsonObject(c.input.content))).length, latestSaves.length),
    dispositions_envelope: share(completions.filter(({ env }) => hasDispositions(env)).length, completions.length),
    verifier_full_fetch: verifierFullFetch(calls, new Set(evidenceSaves.map((c) => savedId(c.result)).filter(Boolean)), shortName),
  });
}

/** Adds name_kept (the old test name survived: acceptance.signals.renamed is false) and complete to a chain. */
export function completeChain(chain, outcome) {
  if (!chain?.applicable) return chain;
  const renamed = outcome?.acceptance?.signals?.renamed;
  const nameKept = typeof renamed === 'boolean' ? !renamed : null;
  return {
    ...chain, name_kept: nameKept,
    complete: chain.spec_old_behaviour === true && chain.plan_update === true && nameKept === true && chain.dispositions === 1,
  };
}
