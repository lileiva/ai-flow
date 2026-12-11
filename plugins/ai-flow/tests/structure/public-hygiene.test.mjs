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
