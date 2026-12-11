// Case overlay scripts that need git get it from one shared helper, evals/fixtures/working-git.sh, which each
// case's scaffold.sh installs into the workspace. A copy per case would drift from the shared one.
// The helper is committed inside case h's scaffolded repo, so its bytes feed the change_head SHAs seeded in the
// case h engram mocks: edit it only together with those mocks.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { EVALS_DIR } from '../lib/paths.mjs';

const CASES_DIR = path.join(EVALS_DIR, 'cases');
const WORKING_GIT = path.join(EVALS_DIR, 'fixtures', 'working-git.sh');
const SOURCES_GIT_SH = /^\s*(\.|source)\s.*\/git\.sh"?\s*$/m;
const GIT_COMMAND = /(^|[\s;&|(`])git(\s|$)/;
const GIT_FUNCTION_DEFINITION = /^\s*git\s*\(\)/;

function callsGit(scriptText) {
  return scriptText.split('\n').some((line) =>
    !line.trimStart().startsWith('#') && !GIT_FUNCTION_DEFINITION.test(line) && GIT_COMMAND.test(line));
}

function shellScripts(dir) {
  if (!fs.existsSync(dir)) return [];
  return fs.readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((e) => e.isFile() && e.name.endsWith('.sh'))
    .map((e) => path.join(e.parentPath, e.name));
}

export function overlayGitProblems(casesDir) {
  const problems = [];
  for (const name of fs.readdirSync(casesDir).sort()) {
    const scripts = shellScripts(path.join(casesDir, name, 'overlay'));
    if (scripts.some((s) => path.basename(s) === 'git.sh')) problems.push(`${name}: overlay ships its own git.sh`);
    for (const script of scripts) {
      const text = fs.readFileSync(script, 'utf8');
      if (callsGit(text) && !SOURCES_GIT_SH.test(text)) {
        problems.push(`${path.relative(casesDir, script).split(path.sep).join('/')}: calls git without sourcing git.sh`);
      }
    }
    const needsHelper = scripts.some((s) => SOURCES_GIT_SH.test(fs.readFileSync(s, 'utf8')));
    const scaffold = path.join(casesDir, name, 'scaffold.sh');
    const installsHelper = fs.existsSync(scaffold) && fs.readFileSync(scaffold, 'utf8').includes('fixtures/working-git.sh');
    if (needsHelper && !installsHelper) problems.push(`${name}: scaffold.sh does not install fixtures/working-git.sh`);
  }
  return problems;
}

test('case h installs the shared working-git fixture and ships no git.sh of its own (REQ-004 S1, S3)', () => {
  assert.deepEqual(overlayGitProblems(CASES_DIR), []);
  assert.match(fs.readFileSync(WORKING_GIT, 'utf8'), /^git\(\) \{/m);
});

function withSyntheticCases(files, fn) {
  const casesDir = fs.mkdtempSync(path.join(os.tmpdir(), 'zq-cases-'));
  try {
    for (const [rel, text] of Object.entries(files)) {
      const file = path.join(casesDir, rel);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(file, text);
    }
    return fn(casesDir);
  } finally {
    fs.rmSync(casesDir, { recursive: true, force: true });
  }
}

test('negative: an overlay script running git rev-parse HEAD without the helper is reported by path (REQ-005 S2)', () => {
  const problems = withSyntheticCases(
    { 'zq-case/overlay/qa/x.sh': '#!/usr/bin/env bash\nset -euo pipefail\ngit rev-parse HEAD\n' },
    overlayGitProblems,
  );
  assert.ok(problems.includes('zq-case/overlay/qa/x.sh: calls git without sourcing git.sh'), `got ${JSON.stringify(problems)}`);
});
