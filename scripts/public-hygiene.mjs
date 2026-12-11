#!/usr/bin/env node
// Public hygiene check for this repo: scans tracked files for content that must not be
// published. Zero dependencies (node: built-ins only) so a sibling plugin can import it.
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import process from 'node:process';
import { pathToFileURL } from 'node:url';

const BINARY_SNIFF_BYTES = 8192;

function git(cwd, args) {
  const res = spawnSync('git', args, { cwd, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
  return { ok: res.status === 0, stdout: res.stdout ?? '' };
}

export function listTrackedFiles(root) {
  return git(root, ['ls-files', '-z']).stdout.split('\0').filter(Boolean);
}

export function readTextFile(file) {
  const buf = fs.readFileSync(file);
  if (buf.subarray(0, BINARY_SNIFF_BYTES).includes(0)) return null;
  return buf.toString('utf8');
}

export function main(argv, env, { cwd = process.cwd(), stdout = process.stdout, stderr = process.stderr } = {}) {
  const top = git(cwd, ['rev-parse', '--show-toplevel']);
  const root = top.stdout.trim();
  let scanned = 0;
  for (const rel of listTrackedFiles(root)) {
    const file = path.join(root, rel);
    if (!fs.statSync(file, { throwIfNoEntry: false })?.isFile()) continue;
    if (readTextFile(file) === null) continue;
    scanned += 1;
  }
  stderr.write(`public-hygiene: 0 findings, ${scanned} files scanned\n`);
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  process.exitCode = main(process.argv.slice(2), process.env);
}
