// tests/run.sh single entrypoint (REQ-001, REQ-002). Uses self-test env overrides and fixtures only.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { PLUGIN_ROOT, gitMode, validatePluginCopy } from '../lib/plugin-files.mjs';

const RUN_SH = path.join(PLUGIN_ROOT, 'tests', 'run.sh');
const FIX = path.join(PLUGIN_ROOT, 'tests', 'fixtures', 'run-sh');

/** Run run.sh against fixtures; `env` entries override (undefined deletes). */
function runSh(env = {}, { cwd = PLUGIN_ROOT } = {}) {
  const merged = {
    ...process.env,
    AIFLOW_TESTS_SKIP_VALIDATE: '1',
    AIFLOW_TESTS_STRUCTURE_GLOB: path.join(FIX, 'pass.test.mjs'),
    AIFLOW_TESTS_EVALS_CMD: `bash ${path.join(FIX, 'fake-evals.sh')}`,
    AIFLOW_TESTS_MIN_EXECUTED: '0',
    AIFLOW_TESTS_MIN_STRUCTURE: '0',
    AIFLOW_TESTS_MIN_EVALS: '0',
    ...env,
  };
  for (const k of Object.keys(merged)) if (merged[k] === undefined) delete merged[k];
  const res = spawnSync('bash', [RUN_SH], { cwd, env: merged, encoding: 'utf8' });
  const kept = res.stdout.match(/^reports kept in (.+)$/m);
  if (kept && env.AIFLOW_TESTS_KEEP_REPORTS !== '1') fs.rmSync(kept[1], { recursive: true, force: true });
  const lines = res.stdout.trimEnd().split('\n');
  return { ...res, lines, last: lines.at(-1) };
}

test('run.sh is 100755 in the git index and ends with an executed line', () => {
  assert.equal(gitMode('plugins/ai-flow/tests/run.sh'), '100755');
  const r = runSh();
  assert.match(r.last, /^executed: \d+/, r.stdout + r.stderr);
});

const lastTapCount = (tap, key) => Number(tap.match(new RegExp(`^# ${key} (\\d+)$`, 'gm')).at(-1).split(' ')[2]);

test('run.sh reads the structure summary from the TAP file the reporter wrote (REQ-001 S1)', () => {
  const r = runSh({ AIFLOW_TESTS_KEEP_REPORTS: '1' });
  const kept = r.stdout.match(/reports kept in (.+)/);
  assert.match(r.stdout, /reports kept in (.+)/);
  try {
    const tap = fs.readFileSync(path.join(kept[1], 'structure.tap'), 'utf8');
    const structureN = Number(r.last.match(/\(structure (\d+),/)[1]);
    assert.equal(lastTapCount(tap, 'tests'), structureN);
    assert.equal(lastTapCount(tap, 'tests'), 2);
    assert.match(r.last, new RegExp(`passed: ${lastTapCount(tap, 'pass') + 3} failed: ${lastTapCount(tap, 'fail')} `));
  } finally {
    fs.rmSync(kept[1], { recursive: true, force: true });
  }
});

const REPORT_FILE_RE = /\.tap$|(^|\/)evals\.out$|(^|\/)structure\.err$/;

function untrackedReports() {
  const res = spawnSync('git', ['status', '--porcelain', '--untracked-files=all'], { cwd: PLUGIN_ROOT, encoding: 'utf8' });
  return res.stdout.split('\n').filter((l) => l.startsWith('?? ')).map((l) => l.slice(3)).filter((f) => REPORT_FILE_RE.test(f));
}

test('run.sh leaves no TAP report file in the repo (REQ-001 S3)', () => {
  const r = runSh();
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.deepEqual(untrackedReports(), []);
});

/** record_suite must grep a report file, never a here-string of captured output. */
export function recordSuiteSourceProblems(runShText) {
  const body = runShText.match(/^record_suite\(\) \{\n[\s\S]*?^\}$/m)?.[0];
  if (!body) return ['run.sh has no record_suite function'];
  const problems = [];
  if (/grep[^\n]*<<<\s*"\$/.test(body)) problems.push('record_suite reads a here-string');
  if (!/grep -s?E '\^\(#\|ℹ\) tests[^\n]*"\$report"/.test(body)) problems.push('record_suite does not read a report file');
  return problems;
}

const RECORD_SUITE_48 = `record_suite() {
  local name="$1" rc="$2" out="$3" n p f
  n="$(grep -E '^(#|ℹ) tests [0-9]+' <<<"$out" | tail -1 | awk '{print $3}')"
  p="$(grep -E '^(#|ℹ) pass [0-9]+' <<<"$out" | tail -1 | awk '{print $3}')"
  f="$(grep -E '^(#|ℹ) fail [0-9]+' <<<"$out" | tail -1 | awk '{print $3}')"
}
`;

test('record_suite parses report files, not captured output (REQ-001 S4)', () => {
  assert.deepEqual(recordSuiteSourceProblems(fs.readFileSync(RUN_SH, 'utf8')), []);
});

test('negative: a run.sh copy that greps a here-string of captured output is flagged (REQ-001 S4)', () => {
  assert.deepEqual(recordSuiteSourceProblems(`#!/usr/bin/env bash\n${RECORD_SUITE_48}record_suite structure 0 "$OUT"\n`), [
    'record_suite reads a here-string',
    'record_suite does not read a report file',
  ]);
});

// ---- Behavior ----
const fx = (n) => path.join(FIX, n);
const NODE_DIR = path.dirname(process.execPath);

test('no early abort: a failing structure test does not stop the evals step (REQ-001 S2)', () => {
  const r = runSh({ AIFLOW_TESTS_STRUCTURE_GLOB: `${fx('pass.test.mjs')} ${fx('fail.test.mjs')}` });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout, /evals: ok/, 'evals step ran and passed');
  assert.match(r.stdout, /FAIL \[structure\].*fixture fails on purpose/, 'failing test named with its suite');
  assert.match(r.last, /^executed: 6 passed: 5 failed: 1 \(structure 3, evals 3, validate 0\)$/);
});

test('a suite that exits without a summary is reported CRASHED, not as 0 passed (REQ-001 S3)', () => {
  const r = runSh({ AIFLOW_TESTS_EVALS_CMD: `bash ${fx('fake-crash.sh')}` });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout, /evals: CRASHED \(no summary\) exit 3/);
  assert.ok(Number(r.stdout.match(/evals: report (\d+) bytes/)?.[1]) > 0, r.stdout);
  for (let i = 6; i <= 25; i++) assert.match(r.stdout, new RegExp(`^  \\| line ${i}$`, 'm'));
  assert.doesNotMatch(r.stdout, /^  \| line 5$/m);
});

test('negative: a passing suite prints no CRASHED and no tail section (REQ-002 S5)', () => {
  const r = runSh();
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.doesNotMatch(r.stdout, /CRASHED/);
  assert.doesNotMatch(r.stdout, /^  \| /m);
});

test('a suite killed by a signal is reported CRASHED with the signal name (REQ-002 S2)', () => {
  const r = runSh({ AIFLOW_TESTS_EVALS_CMD: `bash ${fx('fake-signal.sh')}` });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout, /evals: CRASHED \(no summary\) exit 137 signal (KILL|SIGKILL)$/m, r.stdout);
});

test('a suite with empty output is reported CRASHED with 0 bytes and an empty tail (REQ-002 S3)', () => {
  const r = runSh({ AIFLOW_TESTS_EVALS_CMD: `bash ${fx('fake-empty.sh')}` });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout, /evals: CRASHED \(no summary\) exit 1$/m, r.stdout);
  assert.match(r.stdout, /^evals: report 0 bytes$/m, r.stdout);
  assert.doesNotMatch(r.stdout, /^  \| /m);
});

test('a crashed suite is run once, never retried (REQ-002 S4)', () => {
  const counter = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'aiflow-counter-')), 'runs');
  try {
    const r = runSh({ AIFLOW_TESTS_EVALS_CMD: `bash ${fx('fake-crash-count.sh')}`, AIFLOW_TEST_COUNTER_FILE: counter });
    assert.notEqual(r.status, 0);
    assert.match(r.stdout, /evals: CRASHED \(no summary\) exit 3/);
    assert.equal(fs.readFileSync(counter, 'utf8').split('\n').filter(Boolean).length, 1);
  } finally {
    fs.rmSync(path.dirname(counter), { recursive: true, force: true });
  }
});

test('a structure file with a syntax error fails the run (REQ-001 S3)', () => {
  const r = runSh({ AIFLOW_TESTS_STRUCTURE_GLOB: `${fx('pass.test.mjs')} ${fx('crash.test.mjs')}` });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout, /structure: FAILED/);
});

test('same result from a foreign cwd (REQ-001 S4)', () => {
  const here = runSh();
  const away = runSh({}, { cwd: os.tmpdir() });
  assert.equal(here.status, 0, here.stdout + here.stderr);
  assert.equal(away.status, here.status);
  assert.equal(away.last, here.last);
});

test('claude CLI missing without opt-out fails the validate step (REQ-002 S3)', () => {
  const r = runSh({ AIFLOW_TESTS_SKIP_VALIDATE: undefined, PATH: `${NODE_DIR}:/usr/bin:/bin` });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout, /validate: FAILED — claude CLI \(>= 2\.1\.301\) is required/);
});

test('validate opt-out is SKIPPED and not counted as passed (REQ-002 S3)', () => {
  const r = runSh({ PATH: `${NODE_DIR}:/usr/bin:/bin` });
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.match(r.stdout, /validate: SKIPPED \(AIFLOW_TESTS_SKIP_VALIDATE=1\)/);
  assert.match(r.last, /passed: 5 failed: 0 \(structure 2, evals 3, validate 0\)/);
});

test('executed count below the floor fails the run', () => {
  const r = runSh({ AIFLOW_TESTS_MIN_EXECUTED: '1000' });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout, /executed 5 is below MIN_EXECUTED 1000/);
  assert.match(r.last, /^executed: 5 /);
});

test('a suite below its own floor fails naming the count and the floor (REQ-003 S1)', () => {
  const r = runSh({ AIFLOW_TESTS_MIN_STRUCTURE: '5' });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout, /FAIL: structure executed 2 is below its floor 5/);
  assert.match(r.last, /^executed: 5 /);
});

const STRUCTURE_FLOOR_DEFAULT_RE = /\$\{AIFLOW_TESTS_MIN_STRUCTURE:-(\d+)\}/;

export function defaultStructureFloor(runShText) {
  const match = STRUCTURE_FLOOR_DEFAULT_RE.exec(runShText);
  if (!match) throw new Error('run.sh has no ${AIFLOW_TESTS_MIN_STRUCTURE:-<n>} default');
  return Number(match[1]);
}

test('the default structure floor catches a missing structure suite (REQ-003 S2)', () => {
  const floor = defaultStructureFloor(fs.readFileSync(RUN_SH, 'utf8'));
  const r = runSh({ AIFLOW_TESTS_MIN_STRUCTURE: undefined, AIFLOW_TESTS_MIN_EXECUTED: undefined });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout, new RegExp(`FAIL: structure executed 2 is below its floor ${floor}\\n`));
});

const FLOOR_49 = 800;

/** Lines that may state the floor's basis: the default line, the line above it, and the header entry documenting it. */
function floorBasisLines(runShText) {
  const lines = runShText.split('\n');
  const at = lines.findIndex((l) => STRUCTURE_FLOOR_DEFAULT_RE.test(l));
  const doc = lines.findIndex((l) => /^#\s+AIFLOW_TESTS_MIN_STRUCTURE\b/.test(l));
  return [lines[at], lines[at - 1], ...(doc < 0 ? [] : [lines[doc], lines[doc + 1]])].filter(Boolean);
}

/** The 4.10.0 ratchet: the default structure floor is above the 4.9.0 value and its comment names 4.10.0. */
export function floorRatchetProblems(runShText) {
  const problems = [];
  const floor = defaultStructureFloor(runShText);
  if (floor <= FLOOR_49) problems.push(`structure floor ${floor} is not above the 4.9.0 value ${FLOOR_49}`);
  if (!floorBasisLines(runShText).some((l) => l.includes('4.10.0'))) problems.push('floor comment does not name 4.10.0');
  return problems;
}

test('the default structure floor is above the 4.9.0 value and names 4.10.0 as its basis (REQ-081 S3)', () => {
  const real = fs.readFileSync(RUN_SH, 'utf8');
  assert.deepEqual(floorRatchetProblems(real), []);
  assert.deepEqual(floorPinProblems(real), []);
});

test('negative: a run.sh copy whose default floor stays at the 4.9.0 value is flagged (REQ-081 S4)', () => {
  const real = fs.readFileSync(RUN_SH, 'utf8');
  const reverted = real.replace(STRUCTURE_FLOOR_DEFAULT_RE, `\${AIFLOW_TESTS_MIN_STRUCTURE:-${FLOOR_49}}`).replaceAll('4.10.0', '4.9.0');
  assert.notEqual(reverted, real);
  assert.deepEqual(floorRatchetProblems(reverted), [
    `structure floor ${FLOOR_49} is not above the 4.9.0 value ${FLOOR_49}`,
    'floor comment does not name 4.10.0',
  ]);
});

/** Default floors in run.sh: a structure floor of at least 750 and a total derived from the suite floors. */
export function floorPinProblems(runShText) {
  const problems = [];
  const structureDefault = runShText.match(/\$\{AIFLOW_TESTS_MIN_STRUCTURE:-(\d+)\}/)?.[1];
  if (structureDefault === undefined) problems.push('no structure floor default');
  else if (Number(structureDefault) < 750) problems.push('structure floor default <750');
  if (/\$\{AIFLOW_TESTS_MIN_EXECUTED:-\d+\}/.test(runShText)) {
    problems.push(`single MIN_EXECUTED default ${runShText.match(/\$\{AIFLOW_TESTS_MIN_EXECUTED:-(\d+)\}/)[1]}`);
  }
  return problems;
}

test('run.sh pins a structure floor of at least 750 and derives the total (REQ-003 S3)', () => {
  assert.deepEqual(floorPinProblems(fs.readFileSync(RUN_SH, 'utf8')), []);
});

test('negative: a run.sh copy with the old single 790 floor or a structure floor below 750 is flagged (REQ-003 S3)', () => {
  assert.deepEqual(floorPinProblems('MIN_EXECUTED="${AIFLOW_TESTS_MIN_EXECUTED:-790}"\n'), [
    'no structure floor default',
    'single MIN_EXECUTED default 790',
  ]);
  const real = fs.readFileSync(RUN_SH, 'utf8');
  const lowered = real.replace(/\$\{AIFLOW_TESTS_MIN_STRUCTURE:-\d+\}/, '${AIFLOW_TESTS_MIN_STRUCTURE:-700}');
  assert.deepEqual(floorPinProblems(lowered), ['structure floor default <750']);
});

test('a suite far above its floor prints a stale-floor note without failing', () => {
  const r = runSh({ AIFLOW_TESTS_MIN_STRUCTURE: '1' });
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.match(r.stdout, /NOTE: structure floor 1 is stale \(executed 2\): raise it in tests\/run\.sh/);
  assert.doesNotMatch(r.stdout, /NOTE: evals floor/, 'a floor of 0 is an opt-out, not stale');
  assert.match(r.last, /^executed: 5 /);
});

// W4 (B2b verify): without .eval-cache, cache-dependent evals tests skip (and a few fail); say how to fix it.
const PREPARE_HINT = /run `node plugins\/ai-flow\/evals\/tooling\/prepare\.mjs` first/;

test('evals tests skipped for a missing .eval-cache print the prepare.mjs hint with the skip count', () => {
  const r = runSh({ AIFLOW_TESTS_EVALS_CMD: `bash ${fx('fake-evals-nocache.sh')}`, AIFLOW_TESTS_EVAL_CACHE_DIR: os.tmpdir() });
  assert.match(r.stdout, PREPARE_HINT, r.stdout);
  assert.match(r.stdout, /2 evals tests skipped for it/);
  assert.match(r.last, /^executed: /, 'the executed line stays last');
});

test('a missing .eval-cache dir prints the prepare.mjs hint next to the floor failure', () => {
  const r = runSh({ AIFLOW_TESTS_EVAL_CACHE_DIR: path.join(os.tmpdir(), 'aiflow-no-such-eval-cache'), AIFLOW_TESTS_MIN_EXECUTED: '1000' });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout, /\.eval-cache is missing/);
  assert.match(r.stdout, PREPARE_HINT);
  assert.match(r.stdout, /executed 5 is below MIN_EXECUTED 1000/);
});

test('negative: with the cache present and no cache skips there is no prepare.mjs hint', () => {
  const r = runSh({ AIFLOW_TESTS_EVAL_CACHE_DIR: os.tmpdir() });
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.doesNotMatch(r.stdout, /prepare\.mjs/);
});

test('node older than 20 is rejected', () => {
  const r = runSh({ PATH: `${fx('old-node')}:/usr/bin:/bin` });
  assert.notEqual(r.status, 0);
  assert.match(r.stdout + r.stderr, /node >= 20 is required \(found v18\.19\.0\)/);
});

// ---- claude plugin validate on temp plugin copies (REQ-002 S1, S2) ----
const SKIP_VALIDATE = process.env.AIFLOW_TESTS_SKIP_VALIDATE === '1' ? 'AIFLOW_TESTS_SKIP_VALIDATE=1 (claude plugin validate opted out)' : false;

test('claude plugin validate passes on a temp copy of the plugin', { skip: SKIP_VALIDATE }, () => {
  const r = validatePluginCopy();
  assert.equal(r.status, 0, r.stdout + r.stderr);
});

test('negative: claude plugin validate fails on a temp copy with a malformed plugin.json', { skip: SKIP_VALIDATE }, () => {
  const r = validatePluginCopy((dir) => fs.writeFileSync(path.join(dir, '.claude-plugin', 'plugin.json'), '{ "name": "ai-flow", '));
  assert.notEqual(r.status, 0, r.stdout + r.stderr);
});
