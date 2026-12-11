// 4.10 trustworthy verification: the verifier's judge protection rules, checked on the runtime text and run where they are commands.
import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { PLUGIN_ROOT, listRuntimeMd } from '../lib/plugin-files.mjs';
import { sectionText } from '../lib/budgets.mjs';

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
];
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
