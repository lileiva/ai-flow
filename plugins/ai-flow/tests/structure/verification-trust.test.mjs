// 4.10 trustworthy verification: the verifier's judge protection rules, checked on the runtime text and run where they are commands.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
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
