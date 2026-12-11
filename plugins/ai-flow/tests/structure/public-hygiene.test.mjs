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
import { isTooGenericUserName, localRules, main, scanText } from '../../../../scripts/public-hygiene.mjs';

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

// Split literals keep this file clean under its own scan (the self-scan of the repo).
const USERS = '/Use' + 'rs/';
const HOME_DIR = '/ho' + 'me/';
const WIN_USERS = 'C:\\Use' + 'rs\\';
const SYNTHETIC_USER = 'zq-synthetic-user';

test('negative: a tracked home path is reported as path:line: home-path and the path text is not printed (REQ-008 S2, REQ-009 S1)', () => {
  const repo = tempRepo({
    'docs/a.md': `# A\n\nsee ${USERS}${SYNTHETIC_USER}/src\n`,
    'docs/b.md': `x\n${HOME_DIR}${SYNTHETIC_USER}/x\n${WIN_USERS}${SYNTHETIC_USER}\\x\n`,
  });
  const r = runCli(repo);
  assert.equal(r.status, 1, r.out);
  assert.deepEqual(findingLines(r.stdout), ['docs/a.md:3: home-path', 'docs/b.md:2: home-path', 'docs/b.md:3: home-path']);
  assert.ok(!r.out.includes(SYNTHETIC_USER), 'matched text printed');
});

test('negative: a non-reserved email is reported with the email rule (REQ-009 S2)', () => {
  const address = 'someone' + '@' + 'zq-synthetic.io';
  const repo = tempRepo({ 'a.md': `contact ${address}\n` });
  const r = runCli(repo);
  assert.equal(r.status, 1, r.out);
  assert.deepEqual(findingLines(r.stdout), ['a.md:1: email']);
  assert.ok(!r.out.includes(address), 'matched text printed');
});

test('a reader that closes the pipe early gets no stack trace and the exit code still reports findings', () => {
  const manyFindings = Array.from({ length: 20000 }, () => 'someone' + '@' + 'zq-synthetic.io').join('\n');
  const repo = tempRepo({ 'docs/a.md': `${manyFindings}\n` });
  const base = Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith('AIFLOW_HYGIENE_')));
  const res = spawnSync('bash', ['-c', '"$0" "$1" | head -n 1; exit "${PIPESTATUS[0]}"', process.execPath, CLI], {
    cwd: repo,
    env: { ...base, HOME: tempDir('zq-home-') },
    encoding: 'utf8',
  });
  assert.equal(res.stdout, 'docs/a.md:1: email\n');
  assert.doesNotMatch(res.stderr, /EPIPE|\n\s+at /, res.stderr);
  assert.equal(res.status, 1, res.stderr);
});

test('reserved-domain emails pass (REQ-009 S3)', () => {
  const repo = tempRepo({ 'a.md': 'a@example.com\nb@foo.test\nc@x.invalid\n' });
  const r = runCli(repo);
  assert.equal(r.status, 0, r.out);
  assert.deepEqual(findingLines(r.stdout), []);
});

test('negative: a CLI limit reset line with an Area/Location zone is reported (REQ-009 S4)', () => {
  const zone = 'Europe/' + 'Zq_Synthetic';
  const repo = tempRepo({ 'a.md': `ok\nYou've hit your limit · resets 5pm (${zone})\n` });
  const r = runCli(repo);
  assert.equal(r.status, 1, r.out);
  assert.deepEqual(findingLines(r.stdout), ['a.md:2: limit-timezone']);
  assert.ok(!r.out.includes(zone), 'matched text printed');
});

test('placeholder home paths pass (REQ-009 S5)', () => {
  const repo = tempRepo({ 'a.md': `${USERS}<you>/project\n${HOME_DIR}user/x\n${HOME_DIR}cwd\nthe workspace is <kept>${HOME_DIR}cwd.\n` });
  const r = runCli(repo);
  assert.equal(r.status, 0, r.out);
  assert.deepEqual(findingLines(r.stdout), []);
});

test('negative: home-slug, temp-path, claude-tmp and credential samples are each reported with their rule id', () => {
  const samples = {
    'slug.md': ['home-slug', `/tmp/x/-Use${'rs-'}${SYNTHETIC_USER}-src/s`],
    'temp.md': ['temp-path', `/private/var/${'folders/'}zq/zq_synthetic/T/x`],
    'tmp.md': ['claude-tmp', `/private/tmp/claude-${'501'}/x`],
    'key.md': ['credential', `token sk-ant-${'api03-'}ZqSyntheticZqSyntheticZqSynthetic`],
    'pem.md': ['credential', `-----BEGIN ${'PRIVATE KEY'}-----`],
  };
  const repo = tempRepo(Object.fromEntries(Object.entries(samples).map(([file, [, text]]) => [file, `${text}\n`])));
  const r = runCli(repo);
  assert.equal(r.status, 1, r.out);
  const expected = Object.entries(samples).map(([file, [rule]]) => `${file}:1: ${rule}`).sort();
  assert.deepEqual(findingLines(r.stdout).sort(), expected);
  for (const [, text] of Object.values(samples)) assert.ok(!r.out.includes(text), 'matched text printed');
  assert.ok(!r.out.includes('ZqSynthetic'), 'credential text printed');
});

const ALLOWLIST_PATH = 'scripts/public-hygiene-allow.json';
const allowlistJson = (entries) => JSON.stringify({ entries }, null, 2);
const SYNTHETIC_EMAIL = 'someone' + '@' + 'zq-synthetic.io';
const SYNTHETIC_HOME = `${USERS}${SYNTHETIC_USER}/src`;

test('an allowlist entry with a reason suppresses only its path and rule (REQ-009 S6)', () => {
  const repo = tempRepo({
    'docs/a.md': `mail ${SYNTHETIC_EMAIL}\nsee ${SYNTHETIC_HOME}\n`,
    'docs/b.md': `mail ${SYNTHETIC_EMAIL}\n`,
    [ALLOWLIST_PATH]: allowlistJson([{ rule: 'email', path: 'docs/a.md', reason: 'reserved test fixture' }]),
  });
  const r = runCli(repo);
  assert.equal(r.status, 1, r.out);
  assert.deepEqual(findingLines(r.stdout), ['docs/a.md:2: home-path', 'docs/b.md:1: email']);
});

test('an allowlist entry with line or match suppresses only the lines it names (REQ-009 S6)', () => {
  const repo = tempRepo({
    'docs/a.md': `one ${SYNTHETIC_EMAIL}\ntwo ${SYNTHETIC_EMAIL}\nthree zq-keep ${SYNTHETIC_EMAIL}\n`,
    'docs/allow.json': allowlistJson([
      { rule: 'email', path: 'docs/a.md', line: 1, reason: 'synthetic input' },
      { rule: 'email', path: 'docs/a.md', match: 'zq-keep', reason: 'synthetic input' },
    ]),
  });
  const r = runCli(repo, {}, ['--allowlist', 'docs/allow.json']);
  assert.equal(r.status, 1, r.out);
  assert.deepEqual(findingLines(r.stdout), ['docs/a.md:2: email']);
});

test('negative: an allowlist entry without a reason exits 2 naming the entry (REQ-009 S7)', () => {
  const repo = tempRepo({
    'docs/a.md': `mail ${SYNTHETIC_EMAIL}\n`,
    [ALLOWLIST_PATH]: allowlistJson([{ rule: 'email', path: 'docs/a.md', reason: '' }]),
  });
  const r = runCli(repo);
  assert.equal(r.status, 2, r.out);
  assert.match(r.stderr, /allowlist entry 1/);
  assert.deepEqual(findingLines(r.stdout), []);
  assert.ok(!r.out.includes(SYNTHETIC_EMAIL), 'matched text printed');
});

test('negative: an allowlist entry for a private or local rule exits 2', () => {
  for (const rule of ['private-env:1', 'private-file:3', 'local-user']) {
    const repo = tempRepo({
      'docs/a.md': 'plain\n',
      [ALLOWLIST_PATH]: allowlistJson([
        { rule: 'email', path: 'docs/a.md', reason: 'synthetic input' },
        { rule, path: 'docs/a.md', reason: 'synthetic input' },
      ]),
    });
    const r = runCli(repo);
    assert.equal(r.status, 2, `${rule}: ${r.out}`);
    assert.match(r.stderr, /allowlist entry 2/);
  }
});

test('negative: an unparsable allowlist or a missing --allowlist file exits 2', () => {
  const repo = tempRepo({ 'docs/a.md': 'plain\n', [ALLOWLIST_PATH]: '{ not json' });
  const r = runCli(repo);
  assert.equal(r.status, 2, r.out);
  assert.match(r.stderr, /allowlist/);
  const clean = tempRepo({ 'docs/a.md': 'plain\n' });
  const missing = runCli(clean, {}, ['--allowlist', 'zq-missing.json']);
  assert.equal(missing.status, 2, missing.out);
  assert.match(missing.stderr, /allowlist/);
});

const randomToken = () => Math.random().toString(36).slice(2, 10);

test('negative: runtime home dir and user name are reported as local-home and local-user without printing them (REQ-010 S1)', (t) => {
  const username = `zq-local-${randomToken()}`;
  const homedir = `/tmp/zq-home-${randomToken()}`;
  const text = `x ${homedir}/y\n${username} wrote it\n`;
  assert.deepEqual(scanText(text, localRules({ username, homedir })), [
    { line: 1, rule: 'local-home' },
    { line: 2, rule: 'local-user' },
  ]);

  const real = os.userInfo();
  const repo = tempRepo({ 'a.md': `see ${real.homedir}/x\nwritten by ${real.username} today\n` });
  const r = runCli(repo);
  assert.equal(r.status, 1, 'expected local findings (output omitted: it may name the runtime user)');
  const findings = findingLines(r.stdout);
  assert.ok(findings.includes('a.md:1: local-home'), findings.join('\n'));
  assert.ok(!r.out.includes(real.homedir), 'runtime home dir printed');
  if (isTooGenericUserName(real.username)) {
    t.diagnostic('runtime user name is in the too-generic set: local-user half skipped');
    return;
  }
  assert.ok(findings.includes('a.md:2: local-user'), findings.join('\n'));
  assert.ok(!r.out.toLowerCase().includes(real.username.toLowerCase()), 'runtime user name printed');
});

test('a user name inside a longer identifier is not reported (REQ-010 S2)', () => {
  const username = `zq-local-${randomToken()}`;
  const rules = localRules({ username, homedir: `/tmp/zq-home-${randomToken()}` });
  assert.deepEqual(scanText(`${username}extra\nextra${username}\n`, rules), []);
  assert.deepEqual(scanText(`by ${username.toUpperCase()}.\n`, rules), [{ line: 1, rule: 'local-user' }]);
});

test('a too generic user name is skipped with a note, the home dir and email still apply', () => {
  const email = 'zq-local' + '@' + 'zq-synthetic.io';
  const rules = localRules({ username: 'runner', homedir: '/tmp/zq-home-generic', email });
  assert.deepEqual(rules.map((rule) => rule.id), ['local-home', 'local-email']);
  assert.ok(localRules({ username: 'zq', homedir: '' }).every((rule) => rule.id !== 'local-user'));
  assert.deepEqual(scanText(`mail ${email.toUpperCase()}\n`, rules), [{ line: 1, rule: 'local-email' }]);

  const repo = tempRepo({ 'a.md': 'runner\n/tmp/zq-home-generic/x\n' });
  const out = { stdout: '', stderr: '' };
  const sink = (key) => ({ write: (chunk) => (out[key] += chunk) });
  const status = main(['--no-commits'], {}, {
    cwd: repo,
    stdout: sink('stdout'),
    stderr: sink('stderr'),
    identity: () => ({ username: 'runner', homedir: '/tmp/zq-home-generic', email: '' }),
  });
  assert.equal(status, 1, out.stdout + out.stderr);
  assert.deepEqual(findingLines(out.stdout), ['a.md:2: local-home']);
  assert.match(out.stderr, /local user name skipped: too generic/);
});

const NOT_CONFIGURED = 'private denylist not configured: generic rules only';

function denylistFile(content) {
  const file = path.join(tempDir('zq-denylist-'), 'zq-denylist');
  fs.writeFileSync(file, content);
  return file;
}

test('negative: an AIFLOW_HYGIENE_PATTERNS literal is reported as private-env:1 without printing the pattern (REQ-011 S1)', () => {
  const repo = tempRepo({ 'a.md': 'ZQ-Synthetic-Corp rocks\n', 'b.md': 'zq-synthetic-corporate is a longer word\n' });
  const r = runCli(repo, { AIFLOW_HYGIENE_PATTERNS: 'zq-synthetic-corp' });
  assert.equal(r.status, 1, r.stdout);
  assert.deepEqual(findingLines(r.stdout), ['a.md:1: private-env:1']);
  assert.doesNotMatch(r.out, /zq-synthetic-corp/i);
});

test('negative: a denylist file pattern is reported as private-file:N (REQ-011 S2)', () => {
  const file = denylistFile('# c\n\nzq-synthetic-tracker\n/zq-synthetic-re+gex/\n');
  const repo = tempRepo({ 'a.md': 'plain\nsee zq-synthetic-tracker-123\nzq-synthetic-reeegex\n' });
  const r = runCli(repo, { AIFLOW_HYGIENE_DENYLIST_FILE: file });
  assert.equal(r.status, 1, r.stdout);
  assert.deepEqual(findingLines(r.stdout), ['a.md:2: private-file:3', 'a.md:3: private-file:4']);
  assert.doesNotMatch(r.out, /zq-synthetic-tracker|zq-synthetic-re/);
  assert.ok(!r.out.includes(file) && !r.out.includes(path.dirname(file)), 'denylist path printed');
});

test('a denylist file at the default path under HOME is applied', () => {
  const home = tempDir('zq-home-');
  fs.mkdirSync(path.join(home, '.config', 'ai-flow'), { recursive: true });
  fs.writeFileSync(path.join(home, '.config', 'ai-flow', 'public-hygiene-denylist'), 'zq-synthetic-tracker\n');
  const repo = tempRepo({ 'a.md': 'zq-synthetic-tracker\n' });
  const r = runCli(repo, { HOME: home });
  assert.equal(r.status, 1, r.stdout);
  assert.deepEqual(findingLines(r.stdout), ['a.md:1: private-file:1']);
  assert.ok(!r.out.includes(NOT_CONFIGURED));
});

test('without a private file or env the run notes generic rules only and exits 0 (REQ-011 S3)', () => {
  const repo = tempRepo({ 'a.md': 'plain\n' });
  const r = runCli(repo);
  assert.equal(r.status, 0, r.out);
  assert.ok(r.stderr.includes(NOT_CONFIGURED), r.stderr);
});

test('a configured private rule prints no not-configured note (REQ-011 S4)', () => {
  const repo = tempRepo({ 'a.md': 'plain\n' });
  const viaEnv = runCli(repo, { AIFLOW_HYGIENE_PATTERNS: 'zq-synthetic-corp, /zq-synthetic-x/i' });
  assert.equal(viaEnv.status, 0, viaEnv.out);
  assert.ok(!viaEnv.out.includes(NOT_CONFIGURED), viaEnv.stderr);
  assert.match(viaEnv.stderr, /private denylist: 0 file patterns, 2 env patterns/);
  const viaFile = runCli(repo, { AIFLOW_HYGIENE_DENYLIST_FILE: denylistFile('zq-synthetic-tracker\n') });
  assert.equal(viaFile.status, 0, viaFile.out);
  assert.ok(!viaFile.out.includes(NOT_CONFIGURED), viaFile.stderr);
  assert.match(viaFile.stderr, /private denylist: 1 file patterns, 0 env patterns/);
});

test('denylist comments and blank lines are ignored (REQ-011 S6)', () => {
  const file = denylistFile('# zq-synthetic-word\n\n   \n  # zq-synthetic-other\nzq-synthetic-only\n');
  const repo = tempRepo({ 'a.md': 'zq-synthetic-word\nzq-synthetic-other\n# c\n' });
  const r = runCli(repo, { AIFLOW_HYGIENE_DENYLIST_FILE: file });
  assert.equal(r.status, 0, r.stdout);
  assert.deepEqual(findingLines(r.stdout), []);
  assert.match(r.stderr, /private denylist: 1 file patterns, 0 env patterns/);
});

test('negative: an unreadable AIFLOW_HYGIENE_DENYLIST_FILE exits 2, not the not-configured note (REQ-011 S5)', () => {
  const missing = path.join(tempDir('zq-denylist-'), 'zq-missing');
  const repo = tempRepo({ 'a.md': 'plain\n' });
  const r = runCli(repo, { AIFLOW_HYGIENE_DENYLIST_FILE: missing });
  assert.equal(r.status, 2, r.out);
  assert.match(r.stderr, /AIFLOW_HYGIENE_DENYLIST_FILE/);
  assert.ok(!r.out.includes(NOT_CONFIGURED), r.stderr);
  assert.ok(!r.out.includes(missing) && !r.out.includes('zq-missing'), 'denylist path printed');
});

test('negative: an invalid regex in AIFLOW_HYGIENE_PATTERNS exits 2 naming the source, not the pattern (REQ-008 S5)', () => {
  const repo = tempRepo({ 'a.md': 'plain\n' });
  const r = runCli(repo, { AIFLOW_HYGIENE_PATTERNS: '/(/' });
  assert.equal(r.status, 2, r.out);
  assert.match(r.stderr, /AIFLOW_HYGIENE_PATTERNS entry 1/);
  assert.ok(!r.out.includes('/(/'), 'pattern printed');
  assert.deepEqual(findingLines(r.stdout), []);
});

test('negative: an invalid regex line in the denylist file exits 2 naming its line', () => {
  const file = denylistFile('zq-synthetic-tracker\n/zq-synthetic-(/\n');
  const repo = tempRepo({ 'a.md': 'plain\n' });
  const r = runCli(repo, { AIFLOW_HYGIENE_DENYLIST_FILE: file });
  assert.equal(r.status, 2, r.out);
  assert.match(r.stderr, /private denylist line 2/);
  assert.doesNotMatch(r.out, /zq-synthetic-/);
  assert.ok(!r.out.includes(file) && !r.out.includes(path.dirname(file)), 'denylist path printed');
});

test('without origin/main the run notes commit messages not scanned and exits 0 (REQ-012 S3)', () => {
  const repo = tempRepo({ 'a.md': 'plain\n' });
  const r = runCli(repo);
  assert.equal(r.status, 0, r.out);
  assert.match(r.stderr, /commit messages not scanned/);
  assert.deepEqual(findingLines(r.stdout), []);
});

function commitAll(repo, message) {
  git(repo, 'add', '-A');
  git(repo, '-c', 'user.email=t@example.invalid', '-c', 'user.name=t', '-c', 'commit.gpgsign=false', 'commit', '-qm', message);
  return git(repo, 'rev-parse', 'HEAD').stdout.trim();
}

const markOriginMain = (repo) => git(repo, 'update-ref', 'refs/remotes/origin/main', 'HEAD');

test('negative: a home path in a commit message after origin/main is reported as commit:<sha12>:2: home-path (REQ-012 S1)', () => {
  const repo = tempRepo({ 'a.md': 'plain\n' });
  markOriginMain(repo);
  fs.writeFileSync(path.join(repo, 'b.md'), 'more\n');
  const sha = commitAll(repo, `subject\nsee ${USERS}${SYNTHETIC_USER}/x`);
  const r = runCli(repo);
  assert.equal(r.status, 1, r.out);
  assert.deepEqual(r.stdout.split('\n').filter(Boolean), [`commit:${sha.slice(0, 12)}:2: home-path`]);
  assert.ok(!r.out.includes(SYNTHETIC_USER), 'matched text printed');
  assert.match(r.stderr, /1 commits scanned/);
  assert.doesNotMatch(r.stderr, /commit messages not scanned/);
  const skipped = runCli(repo, {}, ['--no-commits']);
  assert.equal(skipped.status, 0, skipped.out);
});

test('a commit reachable from origin/main is not scanned (REQ-012 S2)', () => {
  const repo = tempRepo({ 'a.md': 'plain\n' });
  fs.writeFileSync(path.join(repo, 'b.md'), 'more\n');
  commitAll(repo, `subject\nsee ${USERS}${SYNTHETIC_USER}/x`);
  markOriginMain(repo);
  fs.writeFileSync(path.join(repo, 'c.md'), 'later\n');
  commitAll(repo, 'a clean later commit');
  const r = runCli(repo);
  assert.equal(r.status, 0, r.out);
  assert.deepEqual(findingLines(r.stdout), []);
  assert.match(r.stderr, /1 commits scanned/);
});

test('an untracked file is not scanned (REQ-012 S4)', () => {
  const repo = tempRepo({ 'a.md': 'plain\n' });
  markOriginMain(repo);
  fs.writeFileSync(path.join(repo, 'untracked.md'), `see ${USERS}${SYNTHETIC_USER}/x\n`);
  const r = runCli(repo);
  assert.equal(r.status, 0, r.out);
  assert.deepEqual(findingLines(r.stdout), []);
});

test('negative: an explicit --base that names no commit exits 2', () => {
  const repo = tempRepo({ 'a.md': 'plain\n' });
  const r = runCli(repo, {}, ['--base', 'zq-synthetic-missing-ref']);
  assert.equal(r.status, 2, r.out);
  assert.match(r.stderr, /--base does not name a commit/);
  assert.deepEqual(findingLines(r.stdout), []);
});

// The real environment on purpose: the user's private denylist and local identity apply when present.
test('the repo at HEAD passes its own hygiene scan (REQ-013 S2)', () => {
  const res = spawnSync(process.execPath, [CLI], { cwd: REPO_ROOT, env: process.env, encoding: 'utf8' });
  assert.equal(res.status, 0, `findings (rule ids only):\n${res.stdout}${res.stderr}`);
});

test('seeded negatives ignore a private pattern in the caller environment (REQ-013 S3)', () => {
  const token = `zq-synthetic-caller-${randomToken()}`;
  const callerVars = {
    AIFLOW_HYGIENE_PATTERNS: token,
    AIFLOW_HYGIENE_DENYLIST_FILE: denylistFile(`${token}\n`),
  };
  const saved = Object.fromEntries(Object.keys(callerVars).map((key) => [key, process.env[key]]));
  Object.assign(process.env, callerVars);
  try {
    const repo = tempRepo({ 'a.md': `${token}\n` });
    const r = runCli(repo);
    assert.equal(r.status, 0, r.out);
    assert.deepEqual(findingLines(r.stdout), []);
    assert.ok(r.stderr.includes(NOT_CONFIGURED), r.stderr);
  } finally {
    for (const [key, value] of Object.entries(saved)) {
      if (value === undefined) delete process.env[key];
      else process.env[key] = value;
    }
  }
});

const globToRegExp = (glob) =>
  new RegExp(`^${glob.split('*').map((part) => part.replace(/[.+?^${}()|[\]\\]/g, '\\$&')).join('[^/]*')}$`);

test('public-hygiene.test.mjs is in the default run.sh structure glob (REQ-013 S1)', () => {
  const runSh = fs.readFileSync(path.join(REPO_ROOT, 'plugins', 'ai-flow', 'tests', 'run.sh'), 'utf8');
  const glob = /^STRUCTURE_GLOB="\$\{AIFLOW_TESTS_STRUCTURE_GLOB:-([^}]+)\}"/m.exec(runSh)?.[1];
  assert.ok(glob, 'default structure glob not found in run.sh');
  const thisFile = 'plugins/ai-flow/tests/structure/public-hygiene.test.mjs';
  assert.match(thisFile, globToRegExp(glob));
  assert.doesNotMatch('plugins/ai-flow/tests/lib/public-hygiene.test.mjs', globToRegExp(glob));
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
