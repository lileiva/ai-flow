// scripts/public-hygiene.mjs, the repo-root public hygiene CLI (REQ-008..REQ-013).
// Every run gets a fresh HOME and no AIFLOW_HYGIENE_* variables from the caller, so the
// user's private denylist is never read here.
import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { REPO_ROOT } from '../lib/plugin-files.mjs';

const CLI = path.join(REPO_ROOT, 'scripts', 'public-hygiene.mjs');

const tempDirs = [];
after(() => {
  for (const dir of tempDirs) fs.rmSync(dir, { recursive: true, force: true });
});

function tempDir(prefix = 'zq-hygiene-') {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), prefix));
  tempDirs.push(dir);
  return dir;
}

const git = (cwd, ...args) => spawnSync('git', args, { cwd, encoding: 'utf8' });

function tempRepo(files) {
  const dir = tempDir();
  git(dir, 'init', '-q');
  for (const [rel, content] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(dir, rel)), { recursive: true });
    fs.writeFileSync(path.join(dir, rel), content);
  }
  git(dir, 'add', '-A');
  git(dir, '-c', 'user.email=t@example.invalid', '-c', 'user.name=t', '-c', 'commit.gpgsign=false', 'commit', '-qm', 'init');
  return dir;
}

function runCli(cwd, env = {}, args = []) {
  const base = Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith('AIFLOW_HYGIENE_')));
  const res = spawnSync(process.execPath, [CLI, ...args], {
    cwd,
    env: { ...base, HOME: tempDir('zq-home-'), ...env },
    encoding: 'utf8',
  });
  return { status: res.status, stdout: res.stdout, stderr: res.stderr, out: res.stdout + res.stderr };
}

const findingLines = (stdout) => stdout.split('\n').filter((line) => /^\S+:\d+: \S+$/.test(line));

test('a clean temp repo exits 0 with no finding lines (REQ-008 S1)', () => {
  const repo = tempRepo({ 'README.md': '# Clean\n\nNothing to see here.\n', 'docs/a.md': 'plain text\n' });
  const before = git(repo, 'status', '--porcelain').stdout;
  const r = runCli(repo);
  assert.equal(r.status, 0, r.out);
  assert.deepEqual(findingLines(r.stdout), []);
  assert.equal(git(repo, 'status', '--porcelain').stdout, before);
});

test('negative: an unknown flag exits 2 with a usage message (REQ-008 S3)', () => {
  const repo = tempRepo({ 'README.md': 'clean\n' });
  const r = runCli(repo, {}, ['--no-such-flag']);
  assert.equal(r.status, 2, r.out);
  assert.match(r.stderr, /unknown option --no-such-flag/);
  assert.match(r.stderr, /^usage: node scripts\/public-hygiene\.mjs/m);
  assert.deepEqual(findingLines(r.stdout), []);
});

test('negative: a directory outside a git work tree exits 2 with a diagnostic (REQ-008 S4)', () => {
  const dir = tempDir();
  fs.writeFileSync(path.join(dir, 'a.md'), 'plain\n');
  const r = runCli(dir, { GIT_CEILING_DIRECTORIES: path.dirname(dir) });
  assert.equal(r.status, 2, r.out);
  assert.match(r.stderr, /not inside a git work tree/);
});

const importSpecifiers = (source) =>
  [...source.matchAll(/^\s*import\s+(?:[^'"]*?\s+from\s+)?['"]([^'"]+)['"]|\bimport\(\s*['"]([^'"]+)['"]\s*\)/gm)].map(
    (m) => m[1] ?? m[2],
  );

const nonBuiltinImports = (source) => importSpecifiers(source).filter((spec) => !spec.startsWith('node:'));

test('public-hygiene.mjs imports only node: built-ins (REQ-008 S6)', () => {
  const source = fs.readFileSync(CLI, 'utf8');
  assert.ok(importSpecifiers(source).length > 0, 'no imports parsed');
  assert.deepEqual(nonBuiltinImports(source), []);
  assert.deepEqual(nonBuiltinImports(`${source}\nimport yaml from 'zq-synthetic-yaml';\n`), ['zq-synthetic-yaml']);
});
