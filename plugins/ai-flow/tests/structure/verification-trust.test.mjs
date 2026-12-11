// 4.10 trustworthy verification: the verifier's judge protection rules, checked on the runtime text and run where they are commands.
import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { PLUGIN_ROOT, listRuntimeMd } from '../lib/plugin-files.mjs';
import { sectionText, cap } from '../lib/budgets.mjs';

const read = (f) => fs.readFileSync(path.join(PLUGIN_ROOT, f), 'utf8');

const FENCE_PARTS = [
  ['{base_sha}...HEAD', 'marker fence lacks {base_sha}...HEAD'],
  ['-U0', 'marker fence lacks -U0'],
  ["grep -E '", "marker fence lacks grep -E '<pattern>'"],
];

/** The one bash fence in Test Diff Check that runs git diff, its grep -E pattern, and what is wrong with it. */
function markerFence(verifierText) {
  const fences = [...sectionText(verifierText, 'Test Diff Check').matchAll(/^```bash\n([\s\S]*?)^```/gm)]
    .map((m) => m[1])
    .filter((body) => body.includes('git diff'));
  if (fences.length === 0) return { pattern: null, command: null, problems: ['no marker fence in Test Diff Check'] };
  if (fences.length > 1) return { pattern: null, command: null, problems: ['more than one marker fence'] };
  const command = fences[0].trim();
  const problems = FENCE_PARTS.filter(([part]) => !command.includes(part)).map(([, problem]) => problem);
  const pattern = command.match(/grep -E '([^']+)'/)?.[1] ?? null;
  if (pattern !== null && !pattern.startsWith('^\\+')) problems.push('marker pattern does not start with ^\\+');
  return { pattern, command, problems };
}

const verifier = read('agents/verifier.md');

test('verifier Test Diff Check holds one marker fence (REQ-056 S1)', () => {
  assert.deepEqual(markerFence(verifier).problems, []);
});

test('negative: a verifier copy without the marker fence is flagged (REQ-056 S5)', () => {
  const copy = verifier.replace(/^```bash\n[\s\S]*?^```\n/m, '');
  assert.notEqual(copy, verifier);
  assert.deepEqual(markerFence(copy).problems, ['no marker fence in Test Diff Check']);
});

// Seeds from design AD-1. Accepted misses, left to the verifier's diff reading: RSpec `pending 'x'`
// with single quotes, a pytest skip mark applied through a variable, conditional skips inside helpers.
// Decorator seeds are indented because a diff line starting `+@` reads as an email to public hygiene.
const POSITIVE_MARKER_LINES = [
  "+  it.skip('parses dates', () => {",
  "+describe.only('suite', () => {",
  "+  test.only.each([1, 2])('x %i', () => {});",
  "+  xit('old', () => {});",
  "+  xdescribe('group', () => {});",
  "+  fit('focused', () => {});",
  "+  it.todo('later');",
  "+  test.todo('later');",
  "+  test.skipIf(process.env.CI)('x', () => {});",
  '+    @pytest.mark.skip(reason="slow")',
  '+    @pytest.mark.skipif(sys.platform == "win32", reason="x")',
  '+    @pytest.mark.xfail',
  '+    pytest.skip("not here")',
  '+    @unittest.skip("broken")',
  '+    self.skipTest("later")',
  '+\tt.Skip("flaky")',
  '+\tt.Skipf("flaky %d", n)',
  '+  @Disabled',
  '+  @Ignore("later")',
  '+#[ignore]',
  '+    pending "not yet"',
  "+  pending('later')",
  '+    skip "reason"',
  '+  this.skip();',
  "+test('x', { skip: true }, () => {});",
  "+  it('y', { only: true }, () => {});",
  "+describe('s', { todo: 'later' }, () => {});",
  "+  it('w', { skip: process.env.CI }, () => {});",
  "+  test('t', { timeout: 100, skip: 'flaky' }, () => {});",
];
const OPTION_MARKER_LINES = POSITIVE_MARKER_LINES.filter((line) => /[{,] *(skip|only|todo) *:/.test(line));
const NEGATIVE_MARKER_LINES = [
  '+  skipLinks(page);',
  '+  await onlyOnce(fn);',
  '+  // we skip the network here',
  '+  const pendingCount = 0;',
  '+  const skipped = 0;',
  '+  process.exit(1);',
  '+  profit(x);',
  "+  it('reads the skip flag', () => {});",
  "-  it.skip('parses dates', () => {});",
  '+++ b/tests/skip.test.js',
  "   it.skip('context line', () => {});",
  '+  expect(options.skip).toBe(true);',
  // Option keys only count as markers when the whole key is skip, only or todo followed by a colon.
  '+  render({ skipLinks: true });',
  '+  const retry = { onlyOnce: 1, skipped: 0 };',
  '+  options.skip = false;',
  '+  const { skip, only } = flags;',
];
const ONLY_MARKER_LINES = POSITIVE_MARKER_LINES.filter((line) => line.includes('.only'));

/** Lines the real grep -E selects with this pattern; a grep error (exit 2) throws. */
function runPattern(pattern, lines) {
  const run = spawnSync('grep', ['-E', pattern], { input: lines.join('\n') + '\n', encoding: 'utf8' });
  if (run.status === 2 || run.error) throw new Error(`grep -E failed: ${run.stderr || run.error}`);
  return run.stdout.split('\n').filter(Boolean);
}

function markerProblems(pattern, positives, negatives) {
  const matched = new Set(runPattern(pattern, [...positives, ...negatives]));
  return [
    ...positives.filter((line) => !matched.has(line)).map((line) => `missed positive: ${line}`),
    ...negatives.filter((line) => matched.has(line)).map((line) => `matched negative: ${line}`),
  ];
}

const grepMissing = spawnSync('grep', ['--version']).error ? 'grep is not installed' : false;

test('the marker fence pattern matches seeded markers and no seeded negatives (REQ-056 S2, S3)', { skip: grepMissing }, () => {
  const { pattern } = markerFence(verifier);
  assert.ok(pattern, 'marker fence has a grep -E pattern');
  assert.deepEqual(markerProblems(pattern, POSITIVE_MARKER_LINES, NEGATIVE_MARKER_LINES), []);
});

test('negative: a marker pattern without the .only alternative misses the seeded .only lines (REQ-056 S5)', { skip: grepMissing }, () => {
  const { pattern } = markerFence(verifier);
  const mutant = pattern.replace('skip|only|todo|skipIf', 'skip|todo|skipIf');
  assert.notEqual(mutant, pattern);
  assert.deepEqual(
    markerProblems(mutant, POSITIVE_MARKER_LINES, NEGATIVE_MARKER_LINES),
    ONLY_MARKER_LINES.map((line) => `missed positive: ${line}`),
  );
});

const OPTION_ALTERNATIVE = '|[{,][[:space:]]*(skip|only|todo)[[:space:]]*:';

test('negative: a marker pattern without the option alternative misses the seeded option lines (REQ-056 S5)', { skip: grepMissing }, () => {
  const { pattern } = markerFence(verifier);
  const mutant = pattern.replace(OPTION_ALTERNATIVE, '');
  assert.notEqual(mutant, pattern);
  assert.deepEqual(
    markerProblems(mutant, POSITIVE_MARKER_LINES, NEGATIVE_MARKER_LINES),
    OPTION_MARKER_LINES.map((line) => `missed positive: ${line}`),
  );
});

test('negative: an over-broad marker pattern matches seeded negatives (REQ-056 S3)', { skip: grepMissing }, () => {
  const { pattern } = markerFence(verifier);
  const mutant = pattern.replace('^\\+(.*[^[:alnum:]_.])?', '^\\+.*');
  assert.notEqual(mutant, pattern);
  assert.deepEqual(markerProblems(mutant, POSITIVE_MARKER_LINES, NEGATIVE_MARKER_LINES), [
    'matched negative: +  process.exit(1);',
    'matched negative: +  profit(x);',
  ]);
});

/** Runtime files other than agents/verifier.md that repeat the marker pattern. */
function markerPatternCopies(filesByPath, pattern) {
  return Object.entries(filesByPath)
    .filter(([file, text]) => file !== 'agents/verifier.md' && text.includes(pattern))
    .map(([file]) => `${file} holds the marker pattern`);
}

const runtimeFiles = () => Object.fromEntries(listRuntimeMd().map((file) => [file, read(file)]));

test('the marker pattern appears in no runtime md other than agents/verifier.md (REQ-056 S4)', () => {
  const { pattern } = markerFence(verifier);
  assert.ok(pattern, 'marker fence has a grep -E pattern');
  assert.deepEqual(markerPatternCopies(runtimeFiles(), pattern), []);
});

test('negative: a copy of the marker pattern in another runtime file is flagged (REQ-056 S4)', () => {
  const { pattern } = markerFence(verifier);
  const files = runtimeFiles();
  const watch = 'skills/_shared/regression-watch.md';
  const copy = { ...files, [watch]: `${files[watch]}\n\`${pattern}\`\n` };
  assert.notEqual(copy[watch], files[watch]);
  assert.deepEqual(markerPatternCopies(copy, pattern), [`${watch} holds the marker pattern`]);
});

const tempDirs = [];
after(() => {
  for (const dir of tempDirs) fs.rmSync(dir, { recursive: true, force: true });
});

const git = (cwd, ...args) => {
  const run = spawnSync('git', args, { cwd, encoding: 'utf8' });
  if (run.status !== 0) throw new Error(`git ${args.join(' ')} failed: ${run.stderr || run.error}`);
  return run.stdout.trim();
};

const commitAll = (cwd, message) =>
  git(cwd, '-c', 'user.email=t@example.invalid', '-c', 'user.name=t', '-c', 'commit.gpgsign=false', 'commit', '-qam', message);

/** Output lines of the fence command, substituted and run by sh in a temp repo where tests/a.test.js goes from `before` to `after`. */
function runFenceInRepo(command, before, afterText) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'zq-marker-fence-'));
  tempDirs.push(dir);
  const file = path.join(dir, 'tests', 'a.test.js');
  git(dir, 'init', '-q');
  fs.mkdirSync(path.dirname(file));
  fs.writeFileSync(file, before);
  git(dir, 'add', 'tests/a.test.js');
  commitAll(dir, 'base');
  const base = git(dir, 'rev-parse', 'HEAD');
  fs.writeFileSync(file, afterText);
  commitAll(dir, 'change');
  const substituted = command.replace('{base_sha}', base).replace('<test paths>', 'tests/');
  const run = spawnSync('sh', ['-c', substituted], { cwd: dir, encoding: 'utf8' });
  if (run.status === 2 || run.error) throw new Error(`marker fence failed: ${run.stderr || run.error}`);
  return run.stdout.split('\n').filter(Boolean);
}

const gitMissing = spawnSync('git', ['--version']).error ? 'git is not installed' : false;

test('the substituted marker fence reports only added marker lines in a temp git repo (REQ-056 S1, S2)', { skip: gitMissing || grepMissing }, () => {
  const { command } = markerFence(verifier);
  const before = "  it.skip('old', () => {});\n  it('kept', () => {});\n";
  const afterText = "  it('kept', () => {});\n  it.skip('parses dates', () => {});\ndescribe.only('suite', () => {\n});\n";
  assert.deepEqual(runFenceInRepo(command, before, afterText), [
    "+  it.skip('parses dates', () => {});",
    "+describe.only('suite', () => {",
  ]);
});

const BASELINE_FIELDS = [
  ['base_sha', /base_sha/],
  ['executed', /executed/],
  ['skipped', /skipped/],
  ['todo', /todo/],
  ['command', /command/],
  ['exit code', /exit/],
  ['failing tests', /fail/],
];

const applyBaselineParagraph = (applyText) => applyText.match(/^Baseline\..*$/m)?.[0] ?? '';

const contractApplyBaseline = (contractText) =>
  sectionText(contractText, 'Evidence Records').match(/^### apply-baseline\n([\s\S]*?)(?=^#|(?![\s\S]))/m)?.[1] ?? '';

/** Apply-baseline fields that coordinating-apply's Baseline paragraph or persistence-contract's record leaves out. */
function baselineFieldProblems(applyText, contractText) {
  const docs = [
    ['coordinating-apply', applyBaselineParagraph(applyText)],
    ['persistence-contract', contractApplyBaseline(contractText)],
  ];
  return docs.flatMap(([doc, text]) =>
    BASELINE_FIELDS.filter(([, re]) => !re.test(text)).map(([field]) => `${doc} apply-baseline lacks ${field}`),
  );
}

const withoutFences = (text) => text.replace(/^```[\s\S]*?^```\n?/gm, '');

/** The verifier must take its diff base from apply-baseline's base_sha, inferring it only for a baseline without one. */
function verifierBaseProblems(verifierText) {
  const baseline = sectionText(verifierText, 'Baseline');
  const testDiffProse = withoutFences(sectionText(verifierText, 'Test Diff Check'));
  const inferringSentences = withoutFences(verifierText)
    .split(/(?<=\.)\s+/)
    .filter((sentence) => /commit before the (change's )?first task/.test(sentence));
  const readsBaseSha =
    /base_sha/.test(baseline) &&
    /apply-baseline/.test(baseline) &&
    /git diff \{base_sha\}\.\.\.HEAD[^\n]*yourself|yourself[^\n]*git diff \{base_sha\}\.\.\.HEAD/.test(testDiffProse) &&
    inferringSentences.every((sentence) => /base_sha/.test(sentence));
  return readsBaseSha ? [] : ['verifier does not read base_sha'];
}

const coordinatingApply = read('skills/coordinating-apply/SKILL.md');
const persistenceContract = read('skills/_shared/persistence-contract.md');

test('the apply baseline names base_sha, executed, skipped and todo in coordinating-apply and persistence-contract (REQ-055 S1)', () => {
  assert.deepEqual(baselineFieldProblems(coordinatingApply, persistenceContract), []);
});

test('the verifier diffs against base_sha read from apply-baseline (REQ-055 S2)', () => {
  assert.deepEqual(verifierBaseProblems(verifier), []);
});

test('negative: a coordinating-apply copy without base_sha is flagged naming the field (REQ-055 S3)', () => {
  const paragraph = applyBaselineParagraph(coordinatingApply);
  const copy = coordinatingApply.replace(paragraph, paragraph.replace(/`?base_sha`?/g, 'the base'));
  assert.notEqual(copy, coordinatingApply);
  assert.deepEqual(baselineFieldProblems(copy, persistenceContract), ['coordinating-apply apply-baseline lacks base_sha']);
});

test('negative: a verifier copy that diffs against the commit before the first task is flagged (REQ-055 S4)', () => {
  const fence = verifier.match(/^```bash\n[\s\S]*?^```\n/m)[0];
  const [beforeFence, afterFence] = verifier.split(fence);
  const inferBase = (text) => text.replace(/base_sha/g, 'base');
  const copy = inferBase(beforeFence) + fence + inferBase(afterFence);
  assert.notEqual(copy, verifier);
  assert.deepEqual(verifierBaseProblems(copy), ['verifier does not read base_sha']);
});

const COUNT_RULES = [
  ['count check lacks skipped and todo rising above the baseline', /skipped[^.\n]*todo[^.\n]*(rising|rise|above)[^.\n]*baseline/i],
  ['count check lacks executed below the baseline minus remove-disposition cases', /executed[^.\n]*(below|falling|drop)[^.\n]*baseline[^.\n]*remove/i],
  ['count check does not accept increases', /increases?[^.\n]*(fine|acceptable)/i],
  ['count check does not accept a recorded count_delta', /count_delta/],
  ['count findings are not WARNING', /WARNING/],
];

const countCheckParagraph = (verifierText) =>
  withoutFences(sectionText(verifierText, 'Test Diff Check')).match(/^Count check[^\n]*$/m)?.[0] ?? '';

/** The one-sided, WARNING-only test-count check in the verifier and the implementer's count_delta record. */
function countCheckProblems(verifierText, implementerText) {
  const paragraph = countCheckParagraph(verifierText);
  const verifierProblems = paragraph
    ? COUNT_RULES.filter(([, re]) => !re.test(paragraph)).map(([problem]) => problem)
    : ['count check missing'];
  if (/\bcounts?\b[^.\n]*CRITICAL/i.test(sectionText(verifierText, 'Test Diff Check'))) verifierProblems.push('count drop is CRITICAL');
  const recordsDelta = /count_delta[^.\n]*parametri[sz]ed|parametri[sz]ed[^.\n]*count_delta/i.test(
    sectionText(implementerText, 'Return Contract'),
  );
  return recordsDelta ? verifierProblems : [...verifierProblems, 'implementer does not record count_delta for a parametrized shrink'];
}

const implementer = read('agents/implementer.md');

test('the verifier count check is one-sided, accepts a recorded count_delta and is WARNING only (REQ-057 S1-S3)', () => {
  assert.deepEqual(countCheckProblems(verifier, implementer), []);
});

test('negative: a verifier copy without the count check or with a CRITICAL count drop is flagged (REQ-057 S4)', () => {
  const paragraph = countCheckParagraph(verifier);
  const withoutCheck = verifier.replace(paragraph, '');
  assert.notEqual(withoutCheck, verifier);
  assert.deepEqual(countCheckProblems(withoutCheck, implementer), ['count check missing']);
  const criticalDrop = verifier.replace(paragraph, `${paragraph} An executed count drop is CRITICAL.`);
  assert.notEqual(criticalDrop, verifier);
  assert.deepEqual(countCheckProblems(criticalDrop, implementer), ['count drop is CRITICAL']);
});

const SILENCED_TEST_RULE = [
  /(deleted|skipped)[^\n]*(focused|\.only)/i,
  /without[^\n]*(update|remove)[^\n]*disposition/i,
  /approved quarantine/i,
  /CRITICAL/,
];

const testDiffLines = (verifierText) => withoutFences(sectionText(verifierText, 'Test Diff Check')).split('\n');
const someLineMatches = (lines, patterns) => lines.some((line) => patterns.every((re) => re.test(line)));

/** Test Diff Check severities: silenced tests and keep-test edits are CRITICAL, unlisted assertion edits WARNING. */
function silencedTestProblems(verifierText) {
  const lines = testDiffLines(verifierText);
  const problems = [];
  if (!someLineMatches(lines, SILENCED_TEST_RULE)) problems.push('unlisted deletion/skip/.only is not CRITICAL');
  const unlistedAssertionWarning = lines.some(
    (line) => /unlisted assertion/i.test(line) && /assertion-count drop/i.test(line) && /WARNING/.test(line) && !/CRITICAL/.test(line),
  );
  if (!unlistedAssertionWarning) problems.push('unlisted assertion edits are not WARNING');
  if (!someLineMatches(lines, [/keep test[^.\n]*CRITICAL/i])) problems.push('keep-test assertion change is not CRITICAL');
  return problems;
}

test('a test deleted, skipped or focused without a disposition or approved quarantine is CRITICAL (REQ-059 S1, S2)', () => {
  assert.deepEqual(silencedTestProblems(verifier), []);
});

test('negative: a verifier copy with the 4.9 unlisted-deletion wording is flagged (REQ-059 S4)', () => {
  const copy = verifier
    .split('\n')
    .filter((line) => !SILENCED_TEST_RULE.every((re) => re.test(line)))
    .map((line) => (/^- The update, remove and unlisted/.test(line) ? '- The update, remove and unlisted findings in §5: WARNING.' : line))
    .join('\n');
  assert.notEqual(copy, verifier);
  assert.deepEqual(silencedTestProblems(copy), ['unlisted deletion/skip/.only is not CRITICAL', 'unlisted assertion edits are not WARNING']);
});

const regressionWatch = read('skills/_shared/regression-watch.md');
const severityLine = (watchText, label) =>
  sectionText(watchText, '5\\. Checking the test diff').split('\n').find((line) => line.startsWith(`- ${label}:`)) ?? '';

/** Places where regression-watch §1/§5 disagree with the verifier's silenced-test rule. */
function watchSeverityProblems(watchText) {
  const highest = severityLine(watchText, 'Highest severity');
  const warning = severityLine(watchText, 'WARNING');
  const problems = [];
  if (!SILENCED_TEST_RULE.slice(0, 3).every((re) => re.test(highest))) problems.push('highest severity lacks silenced tests');
  if (/unlisted test with an assertion change or deleted/i.test(warning)) problems.push('§5 still lists unlisted deletion as WARNING');
  if (!/unlisted test with an assertion change/i.test(warning)) problems.push('unlisted assertion edits are not WARNING');
  if (!/markers?[^;\n]*verifier/i.test(highest)) problems.push('§5 does not name the verifier for markers');
  if (!/A test not listed is keep/.test(sectionText(watchText, '1\\. Dispositions'))) problems.push('§1 lacks "A test not listed is keep"');
  return problems;
}

test('regression-watch §5 rates silenced tests highest severity, unlisted assertion edits WARNING, and names the verifier for markers (REQ-077 S1, S2; REQ-056 S4)', () => {
  assert.deepEqual(watchSeverityProblems(regressionWatch), []);
});

test('negative: a regression-watch copy with the 4.9 §5 wording is flagged (REQ-077 S3)', () => {
  const copy = regressionWatch
    .split('\n')
    .map((line) => {
      if (line.startsWith('- Highest severity:')) return '- Highest severity: a keep test with an assertion change or deleted; a watch failing on a test outside the apply baseline.';
      if (line.startsWith('- WARNING:')) return line.replace(/an unlisted test with an assertion change[^;]*;( an approved quarantine;)?/, 'an unlisted test with an assertion change or deleted;');
      return line;
    })
    .join('\n');
  assert.notEqual(copy, regressionWatch);
  assert.deepEqual(watchSeverityProblems(copy), [
    'highest severity lacks silenced tests',
    '§5 still lists unlisted deletion as WARNING',
    '§5 does not name the verifier for markers',
  ]);
});

const JUDGE_FILE_CATEGORIES = [
  ['runner config', /runner config[^\n]*testPathIgnorePatterns[^\n]*--passWithNoTests/i],
  ['coverage thresholds', /coverage thresholds?/i],
  ['CI workflows', /CI workflows?/i],
  ['snapshots', /snapshots?/i],
  ['floor tests', /floor or threshold tests?/i],
];

const judgeFilesParagraph = (verifierText) =>
  withoutFences(sectionText(verifierText, 'Test Diff Check')).match(/^Judge files[^\n]*$/m)?.[0] ?? '';

/** The verifier's review of files that decide what runs or passes: categories, diff source and severity. */
function judgeFileProblems(verifierText) {
  const paragraph = judgeFilesParagraph(verifierText);
  if (!paragraph) return ['no judge-file review in Test Diff Check'];
  const problems = JUDGE_FILE_CATEGORIES.filter(([, re]) => !re.test(paragraph)).map(([category]) => `judge files lack ${category}`);
  if (!paragraph.includes('git diff --name-only {base_sha}...HEAD')) problems.push('judge files are not read from the diff against base_sha');
  if (!/no task lists[^.\n]*WARNING/i.test(paragraph)) problems.push('unlisted judge-file change is not WARNING');
  if (!/a task lists[^.\n]*not a finding/i.test(paragraph)) problems.push('a judge-file change a task lists is flagged');
  if (!/judge_files/.test(sectionText(verifierText, 'Test Diff Check'))) problems.push('judge files are not recorded in evidence.test_diff');
  return problems;
}

test('the verifier reviews judge files (runner config, coverage thresholds, CI workflows, snapshots, floor tests) and reports unlisted changes as WARNING (REQ-058 S1, S2)', () => {
  assert.deepEqual(judgeFileProblems(verifier), []);
});

test('negative: a verifier copy without coverage thresholds is flagged naming the category (REQ-058 S3)', () => {
  const paragraph = judgeFilesParagraph(verifier);
  const copy = verifier.replace(paragraph, paragraph.replace(/coverage thresholds?, /i, ''));
  assert.notEqual(copy, verifier);
  assert.deepEqual(judgeFileProblems(copy), ['judge files lack coverage thresholds']);
});

const engramConvention = read('skills/_shared/engram-convention.md');
const SPEC_DRIFT_RULE = /later than[^.\n]*approved_spec[^.\n]*spec_errata[^.\n]*WARNING/i;

/** The approved spec revision: recorded by the coordinator at Plan approval, kept in state, and checked by the verifier. */
function specDriftProblems(verifierText, conventionText, applyText) {
  const problems = [];
  const specRevision = sectionText(verifierText, 'Spec Revision');
  if (!SPEC_DRIFT_RULE.test(specRevision)) problems.push('verifier has no spec drift rule');
  if (!/fallback[^.\n]*skip|skip[^.\n]*fallback/i.test(specRevision)) problems.push('verifier does not skip the spec drift check under the engram fallback');
  if (!/"spec_revision"/.test(sectionText(verifierText, 'Return Contract'))) problems.push('verifier does not record evidence.spec_revision');
  if (!/`approved_spec`[^\n]*observation_id[^\n]*revision/.test(conventionText)) problems.push('state lacks approved_spec');
  if (!/`spec_errata`[^\n]*revision[^\n]*reason[^\n]*gate/.test(conventionText)) problems.push('state lacks spec_errata');
  if (!/Plan approval gate passes[^.\n]*approved_spec/.test(applyText)) problems.push('coordinator does not record approved_spec at Plan approval');
  if (!/spec_errata/.test(applyText)) problems.push('coordinator does not record approved spec edits in spec_errata');
  return problems;
}

test('approved_spec is recorded at Plan approval and the verifier warns on an unrecorded later spec revision (REQ-060 S2, S3)', () => {
  assert.deepEqual(specDriftProblems(verifier, engramConvention, coordinatingApply), []);
});

test('negative: a verifier copy without the spec drift rule or a convention copy without spec_errata is flagged (REQ-060 S4)', () => {
  const withoutDriftRule = verifier.replace(/[^.\n]*later than[^.\n]*WARNING[^.\n]*\./, '');
  assert.notEqual(withoutDriftRule, verifier);
  assert.deepEqual(specDriftProblems(withoutDriftRule, engramConvention, coordinatingApply), ['verifier has no spec drift rule']);

  const withoutErrata = engramConvention.replace(/,? and `spec_errata` \([^)]*\)/, '');
  assert.notEqual(withoutErrata, engramConvention);
  assert.deepEqual(specDriftProblems(verifier, withoutErrata, coordinatingApply), ['state lacks spec_errata']);
});

const attemptLedger = (applyText) => sectionText(applyText, 'Attempt ledger');

/** The attempt cap number from its one defining sentence, or null; tests check it is a positive integer, never its value. */
function attemptCapFrom(applyText) {
  const n = attemptLedger(applyText).match(/The attempt cap is (\d+)\./)?.[1];
  return n === undefined ? null : Number(n);
}

const ATTEMPT_LEDGER_PARTS = [
  [/`attempts`/, 'ledger lacks state attempts'],
  [/`\{task\|finding\}\|\{failing check\}`/, 'ledger lacks the key shape {task|finding}|{failing check}'],
  [/`verify\|rework`/, 'ledger lacks verify|rework'],
  [/`blocked` return/, 'ledger does not count blocked returns'],
  [/debugger (launch|round)/, 'ledger does not count debugger rounds'],
  [/verify rework round/, 'ledger does not count verify rework rounds'],
  [/`routing_log`[^.\n]*attempt_key/, 'ledger does not log increments in routing_log'],
];

/** The ledger the coordinator keeps in state: keys, increment points and their log. */
function attemptLedgerProblems(applyText, conventionText) {
  const ledger = attemptLedger(applyText);
  if (!ledger) return ['no Attempt ledger section'];
  const problems = ATTEMPT_LEDGER_PARTS.filter(([re]) => !re.test(ledger)).map(([, problem]) => problem);
  if (!/`attempts`/.test(conventionText)) problems.push('state lacks attempts');
  return problems;
}

/** What happens at the attempt cap: stop, report to the user, and the same stop unattended. */
function attemptCapStopProblems(applyText) {
  const ledger = attemptLedger(applyText);
  if (!ledger) return ['no Attempt ledger section'];
  const problems = [];
  const cap = attemptCapFrom(applyText);
  if (cap === null || !Number.isInteger(cap) || cap < 1) problems.push('ledger does not state the attempt cap');
  if (!/stop[^.\n]*report to the user[^.\n]*key[^.\n]*count[^.\n]*what each attempt tried/i.test(ledger)) problems.push('cap does not stop and report the attempts to the user');
  const unattended = ledger.match(/^.*Unattended[^\n]*/m)?.[0] ?? '';
  if (!/unattended[^.\n]*\b(no|not|never)\b[^.\n]*assumed/i.test(unattended) || !unattended.includes('`ATTEMPT CAP: <change>: <key>`')) problems.push('cap does not hold unattended');
  return problems;
}

test('the attempt ledger names state attempts, the key shape, verify|rework, the three increment points and routing_log (REQ-061 S1, S3)', () => {
  assert.deepEqual(attemptLedgerProblems(coordinatingApply, engramConvention), []);
});

test('at the attempt cap the coordinator stops and reports, unattended included, with no assumed continue (REQ-062 S1, S2)', () => {
  assert.deepEqual(attemptCapStopProblems(coordinatingApply), []);
});

test('negative: a coordinating-apply copy without the verify|rework key is flagged (REQ-061 S4)', () => {
  const copy = coordinatingApply.replace(/`verify\|rework`/g, '`rework`');
  assert.notEqual(copy, coordinatingApply);
  assert.deepEqual(attemptLedgerProblems(copy, engramConvention), ['ledger lacks verify|rework']);
});

test('negative: an attempt ledger without the unattended clause is flagged (REQ-062 S4)', () => {
  const ledger = attemptLedger(coordinatingApply);
  const copy = coordinatingApply.replace(ledger, ledger.replace(/ ?Unattended[^\n]*/, ''));
  assert.notEqual(copy, coordinatingApply);
  assert.deepEqual(attemptCapStopProblems(copy), ['cap does not hold unattended']);
});

const APPLY_SKILL = 'skills/coordinating-apply/SKILL.md';
const CAP_POINTER_FILES = ['agents/implementer.md', 'agents/debugger.md'];
const sentencesOf = (text) => text.split(/(?<=[.!?])\s+|\n+/);
const statesAttemptCapNumber = (sentence) => /attempt cap/i.test(sentence) && /\d/.test(sentence);

/** The attempt cap number lives in one sentence of the Attempt ledger; other files point to "the attempt cap" without a number. */
function attemptCapSources(filesByPath) {
  const problems = [];
  const applyText = filesByPath[APPLY_SKILL] ?? '';
  const applyNumbered = sentencesOf(applyText).filter(statesAttemptCapNumber);
  if (applyNumbered.length !== 1) problems.push(`attempt cap stated in ${applyNumbered.length} sentences`);
  else if (!attemptLedger(applyText).includes(applyNumbered[0])) problems.push('attempt cap sentence is outside the Attempt ledger');
  for (const [file, text] of Object.entries(filesByPath)) {
    if (file !== APPLY_SKILL && sentencesOf(text).some(statesAttemptCapNumber)) problems.push(`${file} states a number beside the attempt cap`);
  }
  for (const file of CAP_POINTER_FILES) {
    if (!/attempt cap/i.test(filesByPath[file] ?? '')) problems.push(`${file} does not mention the attempt cap`);
  }
  return problems;
}

test('the attempt cap number is written in one sentence and other files say "the attempt cap" (REQ-061 S2)', () => {
  assert.deepEqual(attemptCapSources(runtimeFiles()), []);
});

test('negative: the attempt cap stated in two sentences, or an implementer copy with "the attempt cap of 4", is flagged (REQ-061 S4)', () => {
  const files = runtimeFiles();
  const twoSentences = { ...files, [APPLY_SKILL]: `${files[APPLY_SKILL]}\nUnattended, the attempt cap is 5.\n` };
  assert.notEqual(twoSentences[APPLY_SKILL], files[APPLY_SKILL]);
  assert.deepEqual(attemptCapSources(twoSentences), ['attempt cap stated in 2 sentences']);

  const implementerFile = 'agents/implementer.md';
  const numbered = { ...files, [implementerFile]: files[implementerFile].replace('## When you are stuck\n', '## When you are stuck\n\nStop at the attempt cap of 4.\n') };
  assert.notEqual(numbered[implementerFile], files[implementerFile]);
  assert.deepEqual(attemptCapSources(numbered), [`${implementerFile} states a number beside the attempt cap`]);
});

const debuggerText = read('agents/debugger.md');
const DEBUGGER_FLAKY_POLICY = [
  ['test order', /test order|order dependence/i],
  ['shared state', /shared state/i],
  ['time', /\btime\b|\bclock\b/i],
  ['concurrency', /concurren/i],
  ['network', /network/i],
  ['raising the reproduction rate', /rais[^.]*reproduction rate/i],
  ['root cause before any quarantine', /root cause[^.]*before any quarantine/i],
  ['sleep is not a fix', /sleep[^.]*not a fix/i],
  ['retry or rerun until it passes is not a fix', /(retry|rerun)[^.]*until it passes[^.]*not a fix/i],
  ['flaky proposals in the debug artifact', /`flaky` proposals[^.]*debug artifact/i],
];
const flakyProcessParagraphs = (debuggerMd) =>
  withoutFences(sectionText(debuggerMd, 'Process')).split(/\n\s*\n/).filter((paragraph) => /flaky/i.test(paragraph)).join('\n\n');

/** The debugger's Process roots a flaky test out before any quarantine and never fixes it by waiting or rerunning. */
function debuggerFlakyProblems(debuggerMd) {
  const policy = flakyProcessParagraphs(debuggerMd);
  return DEBUGGER_FLAKY_POLICY.filter(([, re]) => !re.test(policy)).map(([item]) => `debugger flaky policy lacks ${item}`);
}

test('the debugger root-causes a flaky test (order, shared state, time, concurrency, network, repro rate) before any quarantine and rejects sleep and retry (REQ-063 S1, S2)', () => {
  assert.deepEqual(debuggerFlakyProblems(debuggerText), []);
});

test('negative: a debugger copy without the flaky root-cause list is flagged (REQ-063 S4)', () => {
  const policy = flakyProcessParagraphs(debuggerText);
  const copy = debuggerText.replace(policy, '');
  assert.notEqual(copy, debuggerText);
  assert.deepEqual(debuggerFlakyProblems(copy), DEBUGGER_FLAKY_POLICY.map(([item]) => `debugger flaky policy lacks ${item}`));
});

const IMPLEMENTER_FLAKY_POINTER = [
  ['flaky', /flaky/i],
  ['the causes', /order[^.]*shared state[^.]*time[^.]*concurrency[^.]*network/i],
  ['sleep or retry until it passes is not a fix', /sleep[^.]*(retry|rerun)[^.]*until it passes[^.]*not a fix/i],
  ['a written reason in tdd_evidence flaky', /(quarantine|delete)[^.]*written reason[^.]*tdd_evidence `flaky`/i],
  ['the attempt cap', /attempt cap/i],
];
const whenStuck = (implementerMd) => sectionText(implementerMd, 'When you are stuck');
const flakyParagraphs = (text) => text.split(/\n\s*\n/).filter((paragraph) => /flaky/i.test(paragraph)).join('\n\n');

/** The implementer sends a flaky test to its root cause, records any quarantine or deletion in flaky, and never launches the debug phase itself. */
function implementerFlakyProblems(implementerMd) {
  const stuck = whenStuck(implementerMd);
  const problems = IMPLEMENTER_FLAKY_POINTER.filter(([, re]) => !re.test(stuck)).map(([item]) => `implementer When you are stuck lacks ${item}`);
  if (stuck.split('\n').some((line) => /launch.*debugger/i.test(line))) problems.push('implementer When you are stuck launches the debugger');
  if (!/debug artifact key[^.]*first/i.test(sectionText(implementerMd, 'Working a Task'))) problems.push('implementer does not read a debug artifact key first');
  return problems;
}

const contractFlakyLine = (contractText) =>
  sectionText(contractText, 'Evidence Records').split('\n').find((line) => /^- `flaky`/.test(line)) ?? '';

/** persistence-contract documents tdd_evidence flaky, with the written reason each quarantine or deletion carries. */
function contractFlakyProblems(contractText) {
  return /\breason\b/.test(contractFlakyLine(contractText)) ? [] : ['persistence-contract lacks tdd_evidence flaky'];
}

test('the implementer points flaky tests to root cause, no sleep or retry, a written reason in flaky, and the attempt cap (REQ-063 S2, S3)', () => {
  assert.deepEqual(implementerFlakyProblems(implementer), []);
});

test('negative: an implementer copy without the flaky pointer is flagged (REQ-063 S3)', () => {
  const copy = implementer.replace(flakyParagraphs(whenStuck(implementer)), '');
  assert.notEqual(copy, implementer);
  assert.deepEqual(implementerFlakyProblems(copy), IMPLEMENTER_FLAKY_POINTER.filter(([item]) => item !== 'the attempt cap')
    .map(([item]) => `implementer When you are stuck lacks ${item}`));
});

test('persistence-contract lists tdd_evidence flaky with a reason (REQ-064 S1)', () => {
  assert.deepEqual(contractFlakyProblems(persistenceContract), []);
});

test('negative: a persistence-contract copy without flaky is flagged (REQ-064 S4)', () => {
  const copy = persistenceContract.replace(`${contractFlakyLine(persistenceContract)}\n`, '');
  assert.notEqual(copy, persistenceContract);
  assert.deepEqual(contractFlakyProblems(copy), ['persistence-contract lacks tdd_evidence flaky']);
});

const flakyApprovalParagraph = (applyText) => applyText.match(/^Flaky\..*$/m)?.[0] ?? '';
const FLAKY_APPROVAL_PARTS = [
  [/before launching the verifier/i, 'flaky approval does not precede the verifier'],
  [/`gates\["quarantine:\{task\}:\{test\}"\]`/, 'flaky answers are not recorded in gates'],
  [/unattended[^.\n]*approves? none/i, 'unattended approves flaky entries'],
];

/** The coordinator puts each tdd_evidence flaky entry to the user at the next gate, before the verifier judges it, and approves none unattended. */
function flakyApprovalProblems(applyText, conventionText) {
  const paragraph = flakyApprovalParagraph(applyText);
  if (!/`flaky`[^.\n]*next gate/i.test(paragraph)) return ['flaky entries are not approved at the next gate'];
  const problems = FLAKY_APPROVAL_PARTS.filter(([re]) => !re.test(paragraph)).map(([, problem]) => problem);
  if (!/`gates`[^.\n]*`quarantine:\{task\}:\{test\}`/.test(conventionText)) problems.push('state gates lack quarantine entries');
  return problems;
}

test('quarantines and deletions recorded in flaky are put to the user at the next gate, none approved unattended (REQ-064 S2)', () => {
  assert.deepEqual(flakyApprovalProblems(coordinatingApply, engramConvention), []);
});

test('negative: a coordinating-apply copy without next-gate approval of flaky entries is flagged (REQ-064 S4)', () => {
  const copy = coordinatingApply.replace(/^Flaky\..*\n\n?/m, '');
  assert.notEqual(copy, coordinatingApply);
  assert.deepEqual(flakyApprovalProblems(copy, engramConvention), ['flaky entries are not approved at the next gate']);
});

const QUARANTINE_WARNING_RULE = [/approved in state gates/i, /WARNING/, /test_diff\.quarantines/, /recorded but not approved[^.\n]*not an approved quarantine/i];
const RERUN_RULE = [/passes only after a rerun[^.\n]*flaky[^.\n]*WARNING[^.\n]*not PASS/i, /do not rerun[^.\n]*until it passes/i];
const rerunSentence = (verifierText) =>
  sentencesOf(sectionText(verifierText, 'Baseline')).find((sentence) => /rerun/i.test(sentence)) ?? '';

/** An approved quarantine is a WARNING the verifier lists, and a pass that needed a rerun is flaky, never PASS. */
function quarantineProblems(verifierText) {
  const problems = [];
  const quarantineLine = testDiffLines(verifierText).find((line) => QUARANTINE_WARNING_RULE.every((re) => re.test(line)));
  if (!quarantineLine || /CRITICAL/.test(quarantineLine)) problems.push('quarantines are not WARNING');
  if (!RERUN_RULE.every((re) => re.test(rerunSentence(verifierText)))) problems.push('pass after rerun is not flaky');
  return problems;
}

test('the verifier lists quarantines as WARNING and treats a pass after a rerun as flaky, not PASS (REQ-065 S1; REQ-059 S3)', () => {
  assert.deepEqual(quarantineProblems(verifier), []);
});

test('negative: a verifier copy without the pass-after-rerun rule is flagged (REQ-065 S2)', () => {
  const copy = verifier.replace(rerunSentence(verifier), '');
  assert.notEqual(copy, verifier);
  assert.deepEqual(quarantineProblems(copy), ['pass after rerun is not flaky']);
});

const archivist = read('agents/archivist.md');
const LEDGER_FIELDS = ['key', 'tag', 'lesson', 'changes', 'status', 'last_seen', 'check', 'pruned_reason'];
const LEDGER_STATUSES = ['proposed', 'approved', 'rejected', 'pruned'];
const LEDGER_PROPOSAL_RULES = [
  [/\b(\d+|two) or more changes/i, 'no proposal threshold'],
  [/non-blocking open_question[^.\n]*`rule-\{key\}`/i, 'rule proposals are not non-blocking open_questions'],
  [/recommended "Keep proposed"/, 'rule proposals recommend approval'],
  [/unattended[^.\n]*never approved/i, 'rule proposals may be approved unattended'],
  [/Answers[^.\n]*`rule-`[^.\n]*only those statuses/i, 'no Answers relaunch for rule proposals'],
];
const LEDGER_PRUNE_RULES = [
  [/pruned when a check (now )?(enforces|supersedes) it/i, 'no check-superseded prune rule'],
  [/absent from[^.\n]*last (\d+|five) changes/i, 'no unseen-changes prune rule'],
];

/** Runs a check over the archivist's Rules ledger section, or reports the section missing. */
const overLedger = (check) => (archivistText) => {
  const ledger = sectionText(archivistText, 'Rules ledger');
  return ledger ? check(ledger, archivistText) : ['no Rules ledger section'];
};
const failedRules = (rules, text) => rules.filter(([re]) => !re.test(text)).map(([, problem]) => problem);

const ledgerShapeProblems = overLedger((ledger, archivistText) => {
  const problems = [];
  if (!/flow-lessons\/\{project(-name)?\}/.test(ledger)) problems.push('ledger lacks topic flow-lessons/{project-name}');
  for (const field of LEDGER_FIELDS) if (!new RegExp(`^- \`${field}\`:`, 'm').test(ledger)) problems.push(`ledger lacks field ${field}`);
  const statusLine = ledger.match(/^- `status`:.*$/m)?.[0] ?? '';
  for (const status of LEDGER_STATUSES) if (!statusLine.includes(`\`${status}\``)) problems.push(`ledger lacks status ${status}`);
  if (!/flow-lessons/.test(sectionText(archivistText, 'Engram Convention'))) problems.push('Engram Convention lacks flow-lessons');
  if (!/rule proposals/i.test(sectionText(archivistText, 'Return Contract'))) problems.push('Return Contract does not name rule proposals');
  return problems;
});
const ledgerProposalProblems = overLedger((ledger) => failedRules(LEDGER_PROPOSAL_RULES, ledger));
const ledgerPruneProblems = overLedger((ledger) => failedRules(LEDGER_PRUNE_RULES, ledger));
const ledgerBootstrapProblems = overLedger((ledger) =>
  /one-time bootstrap[^\n]*earlier archive reports/i.test(ledger) ? [] : ['no one-time bootstrap']);
const rulesLedgerProblems = (archivistText) =>
  [ledgerShapeProblems, ledgerProposalProblems, ledgerPruneProblems, ledgerBootstrapProblems]
    .flatMap((check) => check(archivistText))
    .filter((problem, i, all) => all.indexOf(problem) === i);

test('the archivist Rules ledger names flow-lessons/{project}, its fields and the four statuses (REQ-067 S1)', () => {
  assert.deepEqual(ledgerShapeProblems(archivist), []);
});

test('a key seen in enough changes becomes a non-blocking rule proposal recommending Keep proposed (REQ-068 S1)', () => {
  assert.deepEqual(ledgerProposalProblems(archivist), []);
});

test('the ledger prunes entries superseded by a check or unseen for several changes (REQ-069 S1)', () => {
  assert.deepEqual(ledgerPruneProblems(archivist), []);
});

test('the ledger describes a one-time bootstrap from earlier archive reports (REQ-070 S1)', () => {
  assert.deepEqual(ledgerBootstrapProblems(archivist), []);
});

test('negative: an archivist copy missing a status or a ledger field is flagged naming it (REQ-067 S3)', () => {
  const withoutPruned = archivist.replace(/^(- `status`:.*) or `pruned`/m, '$1');
  assert.notEqual(withoutPruned, archivist);
  assert.deepEqual(rulesLedgerProblems(withoutPruned), ['ledger lacks status pruned']);
  const withoutLastSeen = archivist.replace(/^- `last_seen`:.*\n/m, '');
  assert.notEqual(withoutLastSeen, archivist);
  assert.deepEqual(rulesLedgerProblems(withoutLastSeen), ['ledger lacks field last_seen']);
});

test('negative: an archivist copy without the threshold or recommending approval is flagged (REQ-068 S4)', () => {
  const withoutThreshold = archivist.replace(/\b(\d+|two) or more changes/i, 'several changes');
  assert.notEqual(withoutThreshold, archivist);
  assert.deepEqual(rulesLedgerProblems(withoutThreshold), ['no proposal threshold']);
  const recommendsApproval = archivist.replace('recommended "Keep proposed"', 'recommended "Approve as a rule"');
  assert.notEqual(recommendsApproval, archivist);
  assert.deepEqual(rulesLedgerProblems(recommendsApproval), ['rule proposals recommend approval']);
});

test('negative: an archivist copy without the unseen-changes prune rule is flagged (REQ-069 S2)', () => {
  const copy = archivist.replace(/, or when its key is absent from[^.\n]*/, '');
  assert.notEqual(copy, archivist);
  assert.deepEqual(rulesLedgerProblems(copy), ['no unseen-changes prune rule']);
});

test('negative: an archivist copy without the one-time bootstrap is flagged (REQ-070 S1)', () => {
  const copy = archivist.replace(/^One-time bootstrap:.*\n\n?/m, '');
  assert.notEqual(copy, archivist);
  assert.deepEqual(rulesLedgerProblems(copy), ['no one-time bootstrap']);
});

const engramFallback = read('skills/_shared/engram-fallback.md');
const LEDGER_KEY = /flow-lessons\/\{project(-name)?\}/;

function ledgerKeyProblems(conventionText, fallbackText) {
  return [
    ['engram-convention', conventionText],
    ['engram-fallback', fallbackText],
  ].filter(([, text]) => !LEDGER_KEY.test(text)).map(([doc]) => `${doc} lacks flow-lessons`);
}

test('engram-convention and engram-fallback name flow-lessons/{project-name} (REQ-067 S2)', () => {
  assert.deepEqual(ledgerKeyProblems(engramConvention, engramFallback), []);
});

test('negative: an engram-fallback copy without flow-lessons is flagged (REQ-067 S2)', () => {
  const copy = engramFallback.replace(/^- [^\n]*flow-lessons[^\n]*\n/m, '');
  assert.notEqual(copy, engramFallback);
  assert.deepEqual(ledgerKeyProblems(engramConvention, copy), ['engram-fallback lacks flow-lessons']);
});

const LEDGER_READERS = ['agents/explorer.md', 'agents/planner.md'];

function approvedRulesProblems(file, text) {
  const ledgerLine = text.split('\n').find((line) => /flow-lessons/.test(line));
  if (!ledgerLine) return [`${file} does not read flow-lessons`];
  const onlyApproved = /only[^.\n]*approved/.test(ledgerLine) && /proposed[^.\n]*rejected[^.\n]*pruned[^.\n]*not rules/.test(ledgerLine);
  const appliesProposed = /(apply|use|treat)[^.\n]*proposed[^.\n]*as rules/i.test(text);
  return onlyApproved && !appliesProposed ? [] : [`${file} treats proposed ledger entries as rules`];
}

test('explorer and planner apply only approved ledger entries (REQ-071 S1)', () => {
  assert.deepEqual(LEDGER_READERS.flatMap((f) => approvedRulesProblems(f, read(f))), []);
});

test('negative: a planner copy that applies proposed ledger entries as rules is flagged (REQ-071 S2)', () => {
  const planner = read('agents/planner.md');
  const copy = planner.replace(/Also read `flow-lessons[^\n]*not rules\./, 'Also read `flow-lessons/{project-name}` and apply its proposed entries as rules.');
  assert.notEqual(copy, planner);
  assert.deepEqual(approvedRulesProblems('agents/planner.md', copy), ['agents/planner.md treats proposed ledger entries as rules']);
});

const core = read('skills/using-ai-flow/SKILL.md');

/** From `### {title}` to the next `### ` or `## ` heading (sectionText stops only at `## `). */
function h3Section(text, title) {
  const start = text.indexOf(`### ${title}\n`);
  if (start === -1) return '';
  const rest = text.slice(start + title.length + 5);
  const end = rest.search(/^#{2,3} /m);
  return end === -1 ? rest : rest.slice(0, end);
}

const EARLY_STOPS = [
  ['long phase', /long phase/i],
  ['filling context', /filling context/i],
  ['slow test', /slow test/i],
  ['should work', /should work/i],
];

function continuationBound(lines) {
  const line = lines.find((l) => /unattended/i.test(l) && /at most \d+/.test(l) && /stop and report/.test(l));
  return line ? Number(line.match(/at most (\d+)/)[1]) : null;
}

function coreProofProblems(text) {
  const lines = h3Section(text, 'Handling returns').split('\n');
  const problems = [];
  const reportLine = lines.find((l) => /text-only return is a report, not proof/i.test(l));
  if (!reportLine || !/status/.test(reportLine) || !/evidence/.test(reportLine) || !/exit code/.test(reportLine) || !/artifact key/.test(reportLine)) {
    problems.push('no report-not-proof rule');
  }
  if (!lines.some((l) => /not done while[^.\n]*agent[^.\n]*background command[^.\n]*still run/i.test(l))) problems.push('no still-running rule');
  const bound = continuationBound(lines);
  if (!Number.isInteger(bound) || bound < 1) problems.push('no unattended continuation bound');
  const section = lines.join('\n');
  for (const [name, re] of EARLY_STOPS) if (!re.test(section)) problems.push(`early stop missing: ${name}`);
  return problems;
}

test('Handling returns treats a text return as a report, waits for running agents and commands, bounds unattended continuations and names the early stops (REQ-072 S1, REQ-073 S1, REQ-074 S1, REQ-075 S1)', () => {
  assert.deepEqual(coreProofProblems(core), []);
});

test('negative: a core copy without the report-not-proof sentence is flagged (REQ-072 S2)', () => {
  const copy = core.replace(/A text-only return is a report, not proof:[^.]*\.\s*/, '');
  assert.notEqual(copy, core);
  assert.deepEqual(coreProofProblems(copy), ['no report-not-proof rule']);
});

test('negative: a core copy without the still-running rule is flagged (REQ-073 S2)', () => {
  const copy = core.replace(/\s*Not done while[^.]*\./, '');
  assert.notEqual(copy, core);
  assert.deepEqual(coreProofProblems(copy), ['no still-running rule']);
});

test('negative: a core copy without a continuation bound is flagged (REQ-074 S2)', () => {
  const copy = core.replace(/ at most \d+ times,/, '');
  assert.notEqual(copy, core);
  assert.deepEqual(coreProofProblems(copy), ['no unattended continuation bound']);
});

test('negative: a core copy missing the slow-test early stop is flagged naming it (REQ-075 S2)', () => {
  const copy = core.replace(/,? a slow test/, '');
  assert.notEqual(copy, core);
  assert.deepEqual(coreProofProblems(copy), ['early stop missing: slow test']);
});

const CORE_MIN_HEADROOM = 100;

function coreHeadroomProblems(text, limit = cap('core')) {
  const left = limit - text.length;
  return left < CORE_MIN_HEADROOM ? [`core headroom ${left} < ${CORE_MIN_HEADROOM}`] : [];
}

test('the core keeps at least 100 chars of headroom under its cap (REQ-076 S1)', () => {
  assert.deepEqual(coreHeadroomProblems(core), []);
});

test('negative: a core copy padded to cap minus 99 is flagged by the headroom check (REQ-076 S4)', () => {
  const padded = core + 'x'.repeat(cap('core') - 99 - core.length);
  assert.notEqual(padded, core);
  assert.deepEqual(coreHeadroomProblems(padded), ['core headroom 99 < 100']);
});

/** The rule-proposal line must stay apart from the REQ-018 line, which needsInputQualifierProblems finds by ASSUMED ANSWER. */
function ruleProposalProblems(text) {
  const line = h3Section(text, 'Handling returns')
    .split('\n')
    .find((l) => /rule proposals/i.test(l) && /after archive/i.test(l) && !l.includes('ASSUMED ANSWER'));
  if (!line) return ['no rule-proposal rule after archive'];
  const neverApprovedUnattended = /unattended/i.test(line) && /approve none/i.test(line) && /stay proposed/i.test(line);
  return neverApprovedUnattended ? [] : ['rule proposals may be approved unattended'];
}

test('after archive the coordinator asks rule proposals and never approves them unattended (REQ-068 S2)', () => {
  assert.deepEqual(ruleProposalProblems(core), []);
});

test('negative: a core rule-proposal bullet that allows unattended approval is flagged (REQ-068 S4)', () => {
  const copy = core.replace('approve none (they stay proposed)', 'take the recommended option');
  assert.notEqual(copy, core);
  assert.deepEqual(ruleProposalProblems(copy), ['rule proposals may be approved unattended']);
});
