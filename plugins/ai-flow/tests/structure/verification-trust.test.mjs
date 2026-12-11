// 4.10 trustworthy verification: the verifier's judge protection rules, checked on the runtime text and run where they are commands.
import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { PLUGIN_ROOT } from '../lib/plugin-files.mjs';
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

const POSITIVE_MARKER_LINES = [
  "+  it.skip('parses dates', () => {",
  '+    @pytest.mark.skipif(sys.platform == "win32", reason="posix only")',
];
const NEGATIVE_MARKER_LINES = [
  '+  skipLinks(page);',
  "-  it.skip('parses dates', () => {});",
];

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
  const afterText = "  it('kept', () => {});\n  it.skip('parses dates', () => {});\n";
  assert.deepEqual(runFenceInRepo(command, before, afterText), ["+  it.skip('parses dates', () => {});"]);
});
