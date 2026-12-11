// Case overlay scripts that need git get it from one shared helper, evals/fixtures/working-git.sh, which each
// case's scaffold.sh installs into the workspace. A copy per case would drift from the shared one.
// The helper is committed inside case h's scaffolded repo, so its bytes feed the change_head SHAs seeded in the
// case h engram mocks: edit it only together with those mocks.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { EVALS_DIR } from '../lib/paths.mjs';

const CASES_DIR = path.join(EVALS_DIR, 'cases');
const WORKING_GIT = path.join(EVALS_DIR, 'fixtures', 'working-git.sh');
const SOURCES_GIT_SH = /^\s*(\.|source)\s.*\/git\.sh"?\s*$/m;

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
