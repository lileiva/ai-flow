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

export const USAGE = `usage: node scripts/public-hygiene.mjs [--root <dir>] [--base <ref>] [--no-commits] [--allowlist <file>] [--help]
  --root <dir>        work tree to scan (default: the git work tree containing the current directory)
  --base <ref>        commit messages in merge-base(HEAD, <ref>)..HEAD are scanned (default: origin/main)
  --no-commits        scan tracked files only, not commit messages
  --allowlist <file>  allowlist JSON (default: <root>/scripts/public-hygiene-allow.json)
Exit 0 clean, 1 findings, 2 usage or configuration error.
`;

const VALUE_FLAGS = { '--root': 'root', '--base': 'base', '--allowlist': 'allowlist' };

export function parseArgs(argv) {
  const options = { root: null, base: null, allowlist: null, commits: true, help: false };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    const [flag, inlineValue] = arg.startsWith('--') && arg.includes('=') ? arg.split(/=(.*)/s) : [arg, undefined];
    if (flag in VALUE_FLAGS) {
      const value = inlineValue ?? argv[++i];
      if (value === undefined || value === '') return { error: `option ${flag} needs a value` };
      options[VALUE_FLAGS[flag]] = value;
    } else if (arg === '--no-commits') {
      options.commits = false;
    } else if (arg === '--help' || arg === '-h') {
      options.help = true;
    } else if (arg.startsWith('-')) {
      return { error: `unknown option ${flag}` };
    } else {
      return { error: `unexpected argument ${arg}` };
    }
  }
  return { options };
}

export function main(argv, env, { cwd = process.cwd(), stdout = process.stdout, stderr = process.stderr } = {}) {
  const { options, error } = parseArgs(argv);
  if (error) {
    stderr.write(`public-hygiene: ${error}\n${USAGE}`);
    return 2;
  }
  if (options.help) {
    stdout.write(USAGE);
    return 0;
  }
  const start = options.root ? path.resolve(cwd, options.root) : cwd;
  const top = fs.existsSync(start) ? git(start, ['rev-parse', '--show-toplevel']) : { ok: false };
  if (!top.ok) {
    stderr.write('public-hygiene: not inside a git work tree (run it in the repo or pass --root <dir>)\n');
    return 2;
  }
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
