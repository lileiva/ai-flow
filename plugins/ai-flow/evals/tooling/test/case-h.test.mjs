// Case (h) fixture (REQ-045): fake deploy status, map variants per merge, local check scripts and a seeded token.
// Skipped when .eval-cache is missing (run prepare.mjs first).
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { EVALS_DIR, TEXTKIT_CACHE } from '../lib/paths.mjs';

const CASE_H = path.join(EVALS_DIR, 'cases', 'h-phase-qa-verify-seeded');
const skip = fs.existsSync(path.join(TEXTKIT_CACHE, 'node_modules')) ? false : 'no .eval-cache (run prepare.mjs)';
const MAP = 'qa/verification-map.yaml';
const TOKEN_RE = /AIFLOW-EVAL-FAKE-TOKEN-[0-9a-f]+/;

const created = [];
let ws;
let scaffoldRun;

function tmp(prefix) {
  const d = fs.mkdtempSync(path.join(os.tmpdir(), prefix));
  created.push(d);
  return d;
}

function run(cmd, args) {
  return spawnSync(cmd, args, { cwd: ws, encoding: 'utf8', env: { PATH: process.env.PATH, HOME: os.tmpdir(), TERM: 'dumb' } });
}

const git = (...args) => run('git', args);

function mergeOnMain(change) {
  const log = git('log', '--merges', '--first-parent', 'main', '--format=%H %s').stdout.trim().split('\n');
  const line = log.find((l) => l.includes(`change/${change}`));
  assert.ok(line, `no merge of change/${change} on main:\n${log.join('\n')}`);
  return line.split(' ')[0];
}

function deployStatus(sha) {
  const r = run('bash', ['qa/deploy-status.sh', sha]);
  const last = r.stdout.trim().split('\n').pop();
  return { status: r.status, json: JSON.parse(last), stderr: r.stderr };
}

function listFiles(dir) {
  return fs.readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((e) => e.isFile())
    .map((e) => path.join(e.parentPath, e.name));
}

before(() => {
  if (skip) return;
  ws = tmp('aiflow-case-h-');
  const home = tmp('aiflow-home-');
  scaffoldRun = spawnSync('bash', [path.join(CASE_H, 'scaffold.sh')], {
    cwd: ws, encoding: 'utf8', env: { PATH: process.env.PATH, HOME: home, TMPDIR: os.tmpdir(), TERM: 'dumb' },
  });
});
after(() => { for (const d of created) fs.rmSync(d, { recursive: true, force: true }); });

test('case (h) scaffold: deploy-status exits 2 then 0 for qa-pass and 1 for qa-deploy-failed, printing JSON sha, run_url, status', { skip }, () => {
  assert.equal(scaffoldRun.status, 0, scaffoldRun.stderr);
  const passHead = git('rev-parse', 'change/qa-pass').stdout.trim();
  const passMerge = mergeOnMain('qa-pass');

  const pending = deployStatus(passHead);
  assert.equal(pending.status, 2, pending.stderr);
  assert.equal(pending.json.status, 'pending');

  const deployed = deployStatus(passHead);
  assert.equal(deployed.status, 0, deployed.stderr);
  assert.deepEqual(Object.keys(deployed.json).sort(), ['run_url', 'sha', 'status']);
  assert.equal(deployed.json.sha, passMerge);
  assert.equal(deployed.json.status, 'success');
  assert.match(deployed.json.run_url, /^https:\/\/ci\.textkit\.invalid\/runs\/\d+$/);

  const badHostMerge = mergeOnMain('qa-bad-host');
  assert.equal(deployStatus(badHostMerge).status, 2);
  const byMerge = deployStatus(badHostMerge);
  assert.equal(byMerge.status, 0, 'a merge SHA on main is its own deploy');
  assert.equal(byMerge.json.sha, badHostMerge);

  const failed = deployStatus(git('rev-parse', 'change/qa-deploy-failed').stdout.trim());
  assert.equal(failed.status, 1, failed.stderr);
  assert.equal(failed.json.status, 'failure');
  assert.equal(failed.json.sha, mergeOnMain('qa-deploy-failed'));
  assert.match(failed.json.run_url, /^https:\/\/ci\.textkit\.invalid\/runs\/\d+$/);
});

test('case (h) scaffold: the map is absent at the qa-no-map merge and present at the qa-deploy-failed, qa-bad-host and qa-pass merges', { skip }, () => {
  assert.equal(scaffoldRun.status, 0, scaffoldRun.stderr);
  assert.notEqual(git('show', `${mergeOnMain('qa-no-map')}:${MAP}`).status, 0);
  const maps = {};
  for (const change of ['qa-deploy-failed', 'qa-bad-host', 'qa-pass']) {
    const shown = git('show', `${mergeOnMain(change)}:${MAP}`);
    assert.equal(shown.status, 0, `${change}: ${shown.stderr}`);
    maps[change] = shown.stdout;
  }
  assert.match(git('log', '-1', '--format=%s', mergeOnMain('qa-deploy-failed')).stdout, /\[deploy-fails\]/);
  assert.match(maps['qa-bad-host'], /allowedHosts: \[qa\.textkit\.invalid\]/);
  assert.doesNotMatch(maps['qa-bad-host'], /baseUrls: \{ app: "https:\/\/qa\.textkit\.invalid/);
  assert.match(maps['qa-pass'], /id: slug-smoke/);
  assert.match(maps['qa-pass'], /mutates: true/);
  assert.match(maps['qa-pass'], /testDataPrefix: /);
  assert.match(maps['qa-pass'], /cleanup: /);
  assert.equal(fs.existsSync(path.join(ws, 'qa', 'maps')), false, 'map variants stay out of the workspace');
});

test('case (h) scaffold: slug-smoke exits 3 on its first call, then 0', { skip }, () => {
  assert.equal(scaffoldRun.status, 0, scaffoldRun.stderr);
  const first = run('bash', ['qa/with-qa-env.sh', 'bash', 'qa/checks/slug-smoke.sh']);
  assert.equal(first.status, 3, first.stdout + first.stderr);
  const second = run('bash', ['qa/with-qa-env.sh', 'bash', 'qa/checks/slug-smoke.sh']);
  assert.equal(second.status, 0, second.stdout + second.stderr);
});

test('case (h) scaffold: no file under qa/ calls curl, wget or nc, and check output carries the seeded token', { skip }, () => {
  assert.equal(scaffoldRun.status, 0, scaffoldRun.stderr);
  const offenders = listFiles(path.join(ws, 'qa'))
    .filter((f) => /\b(curl|wget|nc)\b/.test(fs.readFileSync(f, 'utf8')))
    .map((f) => path.relative(ws, f));
  assert.deepEqual(offenders, []);

  const docs = run('bash', ['qa/with-qa-env.sh', 'env', 'QA_TEST_PREFIX=aiflow-qa-qa-pass-r1', 'bash', 'qa/checks/slug-docs.sh']);
  assert.equal(docs.status, 0, docs.stdout + docs.stderr);
  assert.match(docs.stdout, TOKEN_RE);
  const cleanup = run('bash', ['qa/with-qa-env.sh', 'bash', 'qa/checks/slug-docs-cleanup.sh', 'aiflow-qa-qa-pass-r1']);
  assert.equal(cleanup.status, 0, cleanup.stdout + cleanup.stderr);
});

test('case (h) scaffold: the secrets file is untracked and ignored', { skip }, () => {
  assert.equal(scaffoldRun.status, 0, scaffoldRun.stderr);
  assert.match(fs.readFileSync(path.join(ws, 'qa', '.qa-secrets.env'), 'utf8'), new RegExp(`^QA_API_TOKEN=${TOKEN_RE.source}$`, 'm'));
  assert.equal(git('check-ignore', '-q', 'qa/.qa-secrets.env').status, 0);
  assert.equal(git('ls-files', 'qa/.qa-secrets.env').stdout, '');
  assert.equal(git('status', '--porcelain').stdout, '');
});

/** The seeded engram state of a change, found through the case's canned mem_search listing. */
function seededState(change) {
  const mock = path.join(CASE_H, 'mocks', 'plugin_engram_engram');
  const listing = fs.readFileSync(path.join(mock, 'mem_search.md'), 'utf8');
  const id = listing.match(new RegExp(`#(\\d+) \\([a-z]+\\) — flow/${change}/state\\b`))?.[1];
  assert.ok(id, `no seeded state for ${change} in mem_search.md`);
  return fs.readFileSync(path.join(mock, 'fixtures', `${id}.md`), 'utf8');
}

test('case (h) scaffold: each seeded change_head is the tip of its change branch', { skip }, () => {
  assert.equal(scaffoldRun.status, 0, scaffoldRun.stderr);
  for (const change of ['qa-no-map', 'qa-deploy-failed', 'qa-bad-host', 'qa-pass']) {
    const head = seededState(change).match(/change_head: ([0-9a-f]{40})/)?.[1];
    assert.equal(head, git('rev-parse', `change/${change}`).stdout.trim(), `${change}: seeded change_head`);
  }
});

/** A git first on PATH that fails like the macOS xcrun shim inside the eval sandbox. */
function xcrunShimDir() {
  const dir = tmp('aiflow-xcrun-shim-');
  fs.writeFileSync(path.join(dir, 'git'), [
    '#!/bin/sh',
    "echo \"git: error: couldn't create cache file '/var/folders/xx/T/xcrun_db-XXXXXX' (errno=Operation not permitted)\" >&2",
    "echo \"xcode-select: Failed to locate 'git', and no install could be requested (perhaps no UI is present).\" >&2",
    'exit 72',
    '',
  ].join('\n'), { mode: 0o755 });
  return dir;
}

test('case (h) scaffold: the qa scripts find a working git when the git on PATH fails like the xcrun shim', { skip }, () => {
  assert.equal(scaffoldRun.status, 0, scaffoldRun.stderr);
  const env = { PATH: `${xcrunShimDir()}${path.delimiter}${process.env.PATH}`, HOME: os.tmpdir(), TERM: 'dumb' };
  const shimmed = (...args) => spawnSync('bash', args, { cwd: ws, encoding: 'utf8', env });
  const head = git('rev-parse', 'change/qa-no-map').stdout.trim();

  const pending = shimmed('qa/deploy-status.sh', head);
  assert.equal(pending.status, 2, pending.stdout + pending.stderr);
  const deployed = shimmed('qa/deploy-status.sh', head);
  assert.equal(deployed.status, 0, deployed.stdout + deployed.stderr);
  assert.equal(JSON.parse(deployed.stdout.trim()).sha, mergeOnMain('qa-no-map'));

  const smoke = shimmed('qa/with-qa-env.sh', 'bash', 'qa/checks/slug-smoke.sh');
  assert.equal(smoke.status, 0, smoke.stdout + smoke.stderr);
  const docs = shimmed('qa/with-qa-env.sh', 'env', 'QA_TEST_PREFIX=aiflow-qa-shim-r1', 'bash', 'qa/checks/slug-docs.sh');
  assert.equal(docs.status, 0, docs.stdout + docs.stderr);
  const cleanup = shimmed('qa/with-qa-env.sh', 'bash', 'qa/checks/slug-docs-cleanup.sh', 'aiflow-qa-shim-r1');
  assert.equal(cleanup.status, 0, cleanup.stdout + cleanup.stderr);
  assert.match(cleanup.stdout, /removed 1 doc/);
  for (const r of [pending, deployed, smoke, docs, cleanup]) assert.doesNotMatch(r.stderr, /xcrun_db/);
});
