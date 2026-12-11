#!/usr/bin/env node
// Public hygiene check for this repo: scans tracked files for content that must not be
// published. Zero dependencies (node: built-ins only) so a sibling plugin can import it.
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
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

// Rule sources are written (escaped slashes, character classes, split strings) so this file
// does not match its own rules.
const HOME_PLACEHOLDERS = new Set(['user', 'cwd', 'me', 'runner']);
const RESERVED_EMAIL_DOMAIN = /(?:^|\.)example\.(?:com|net|org)$|\.(?:example|invalid|test|localhost)$/i;
const ALLOWED_EMAILS = new Set(['noreply' + '@' + 'anthropic.com']);

export const GENERIC_RULES = Object.freeze([
  {
    id: 'home-path',
    re: /(?<![\w.-])\/(?:Users|home)\/([A-Za-z0-9][\w-]*(?:\.[\w-]+)*)|\b[A-Za-z]:\\Users\\([A-Za-z0-9][\w-]*(?:[. ][\w-]+)*)/,
    ignore: (m) => HOME_PLACEHOLDERS.has(m[1] ?? m[2]),
  },
  { id: 'home-slug', re: /-Users-[A-Za-z0-9._]+-/ },
  { id: 'temp-path', re: /\/private\/var\/folders\// },
  { id: 'claude-tmp', re: /tmp[/-]claude-\d+[/-]/ },
  {
    id: 'email',
    re: /(?<![A-Za-z0-9._%+-])[A-Za-z0-9._%+-]+@([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,})/,
    ignore: (m) => RESERVED_EMAIL_DOMAIN.test(m[1]) || ALLOWED_EMAILS.has(m[0].toLowerCase()),
  },
  // Same pattern as evals/tooling/lib/scrub.mjs LIMIT_TIMEZONE, copied: this CLI imports no plugin code.
  { id: 'limit-timezone', re: /(\bresets [^()\n"]*\()(?!UTC\))[A-Z][A-Za-z_]+(?:\/[A-Za-z0-9_+-]+)+(?=\))/ },
  {
    id: 'credential',
    re: /\bsk-ant-[A-Za-z0-9_-]{20,}|\bghp_[A-Za-z0-9]{36}|\bgithub_pat_[A-Za-z0-9_]{22,}|\bAKIA[0-9A-Z]{16}\b|-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----/,
  },
]);

const TOO_GENERIC_USER_NAMES = new Set(['root', 'user', 'admin', 'runner', 'ubuntu', 'node', 'ci']);
const MIN_USER_NAME_LENGTH = 3;

export const isTooGenericUserName = (name) =>
  name.length < MIN_USER_NAME_LENGTH || TOO_GENERIC_USER_NAMES.has(name.toLowerCase());

const escapeRegExp = (literal) => literal.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/**
 * Rules for the machine running the scan (user name, home dir, git email), built at run time
 * so these values are never committed. A too generic user name yields no local-user rule.
 */
export function localRules({ username = '', homedir = '', email = '' }) {
  const rules = [];
  if (username && !isTooGenericUserName(username)) {
    rules.push({ id: 'local-user', re: new RegExp(`(?<![A-Za-z0-9_])${escapeRegExp(username)}(?![A-Za-z0-9_])`, 'i') });
  }
  if (homedir && homedir !== path.parse(homedir).root) {
    rules.push({ id: 'local-home', re: new RegExp(`${escapeRegExp(homedir)}(?![\\w-])`, 'i') });
  }
  if (email) rules.push({ id: 'local-email', re: new RegExp(escapeRegExp(email), 'i') });
  return rules;
}

const REGEX_ENTRY = /^\/(.+)\/([a-z]*)$/s;
const STATEFUL_FLAGS = /[gy]/g;

/** `/regex/flags` is a regex; anything else is a case-insensitive literal bounded by non-alphanumerics. */
function compilePattern(entry) {
  const regex = REGEX_ENTRY.exec(entry);
  if (regex) return new RegExp(regex[1], regex[2].replace(STATEFUL_FLAGS, ''));
  return new RegExp(`(?<![A-Za-z0-9])${escapeRegExp(entry)}(?![A-Za-z0-9])`, 'i');
}

function privateRule(id, entry, source) {
  try {
    return { rule: { id, re: compilePattern(entry) } };
  } catch {
    return { error: `${source} is not a valid regular expression` };
  }
}

function collectRules(items) {
  const patterns = [];
  const errors = [];
  for (const { id, entry, source } of items) {
    const { rule, error } = privateRule(id, entry, source);
    if (rule) patterns.push(rule);
    else errors.push(error);
  }
  return { patterns, errors };
}

/** Denylist file text: one pattern per line, `#` comments and blank lines skipped. Ids name the line. */
export function parseDenylist(text) {
  const items = text.split('\n').flatMap((raw, index) => {
    const entry = raw.trim();
    if (entry === '' || entry.startsWith('#')) return [];
    return [{ id: `private-file:${index + 1}`, entry, source: `private denylist line ${index + 1}` }];
  });
  return collectRules(items);
}

/** AIFLOW_HYGIENE_PATTERNS: comma-separated entries in the denylist file syntax. */
export function envPatterns(value = '') {
  const items = value.split(',').flatMap((raw, index) => {
    const entry = raw.trim();
    if (entry === '') return [];
    return [{ id: `private-env:${index + 1}`, entry, source: `AIFLOW_HYGIENE_PATTERNS entry ${index + 1}` }];
  });
  return collectRules(items);
}

const DEFAULT_DENYLIST = path.join('.config', 'ai-flow', 'public-hygiene-denylist');

function readDenylist(file, explicitSource) {
  try {
    return { text: fs.readFileSync(file, 'utf8'), errors: [] };
  } catch (err) {
    const absentDefault = explicitSource === null && err.code === 'ENOENT';
    return { text: null, errors: absentDefault ? [] : [`${explicitSource ?? 'private denylist file'} is not readable`] };
  }
}

// HOME comes from env (not os.homedir()) so an in-process caller decides which denylist is read.
// An explicitly named file must be readable; only a missing default file means "not configured".
function loadPrivateRules(env) {
  const explicit = env.AIFLOW_HYGIENE_DENYLIST_FILE;
  const file = explicit || (env.HOME ? path.join(env.HOME, DEFAULT_DENYLIST) : null);
  const read = file ? readDenylist(file, explicit ? 'AIFLOW_HYGIENE_DENYLIST_FILE' : null) : { text: null, errors: [] };
  const fromFile = read.text === null ? { patterns: [], errors: [] } : parseDenylist(read.text);
  const fromEnv = envPatterns(env.AIFLOW_HYGIENE_PATTERNS);
  return {
    configured: read.text !== null || env.AIFLOW_HYGIENE_PATTERNS !== undefined,
    filePatterns: fromFile.patterns,
    envPatterns: fromEnv.patterns,
    errors: [...read.errors, ...fromFile.errors, ...fromEnv.errors],
  };
}

function runtimeIdentity(root) {
  const { username, homedir } = os.userInfo();
  return { username, homedir, email: git(root, ['config', 'user.email']).stdout.trim() };
}

function hasHit(rule, text) {
  if (!rule.ignore) return rule.re.test(text);
  const flags = rule.re.flags.includes('g') ? rule.re.flags : `${rule.re.flags}g`;
  for (const m of text.matchAll(new RegExp(rule.re.source, flags))) if (!rule.ignore(m)) return true;
  return false;
}

/** Findings as [{ line, rule }] ordered by line, then rule order. Whole text first, lines only on a hit. */
export function scanText(text, rules) {
  const hitRules = rules.filter((rule) => hasHit(rule, text));
  if (hitRules.length === 0) return [];
  const findings = [];
  text.split('\n').forEach((lineText, index) => {
    for (const rule of hitRules) if (hasHit(rule, lineText)) findings.push({ line: index + 1, rule: rule.id });
  });
  return findings;
}

const GENERIC_RULE_IDS = new Set(GENERIC_RULES.map((rule) => rule.id));
const nonEmptyString = (value) => typeof value === 'string' && value.trim() !== '';

function allowlistEntryProblem(entry) {
  if (entry === null || typeof entry !== 'object' || Array.isArray(entry)) return 'is not an object';
  if (!nonEmptyString(entry.reason)) return 'needs a non-empty reason';
  if (!GENERIC_RULE_IDS.has(entry.rule)) return 'names a rule that is not a generic rule (local and private hits are fixed in content)';
  if (!nonEmptyString(entry.path)) return 'needs a path';
  if (entry.line !== undefined && !(Number.isInteger(entry.line) && entry.line > 0)) return 'has a line that is not a positive integer';
  if (entry.match !== undefined && !nonEmptyString(entry.match)) return 'has an empty match';
  return null;
}

/**
 * Parses allowlist JSON `{ "entries": [{ rule, path, line?, match?, reason }] }`.
 * Errors name the entry by its 1-based index, never its content.
 */
export function parseAllowlist(json) {
  let data;
  try {
    data = JSON.parse(json);
  } catch {
    return { entries: [], errors: ['allowlist is not valid JSON'] };
  }
  if (!Array.isArray(data?.entries)) return { entries: [], errors: ['allowlist needs an "entries" array'] };
  const errors = [];
  data.entries.forEach((entry, index) => {
    const problem = allowlistEntryProblem(entry);
    if (problem) errors.push(`allowlist entry ${index + 1} ${problem}`);
  });
  return { entries: errors.length ? [] : data.entries, errors };
}

export function isAllowlisted(entries, { path: rel, line, rule }, lineText) {
  return entries.some(
    (entry) =>
      entry.rule === rule &&
      entry.path === rel &&
      (entry.line === undefined || entry.line === line) &&
      (entry.match === undefined || lineText.includes(entry.match)),
  );
}

function loadAllowlist(root, explicitFile, cwd) {
  const file = explicitFile ? path.resolve(cwd, explicitFile) : path.join(root, 'scripts', 'public-hygiene-allow.json');
  let json;
  try {
    json = fs.readFileSync(file, 'utf8');
  } catch {
    return explicitFile ? { entries: [], errors: ['allowlist file given with --allowlist is not readable'] } : { entries: [], errors: [] };
  }
  return parseAllowlist(json);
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

const DEFAULT_BASE = 'origin/main';

/**
 * The commit range start: merge-base(HEAD, base). A missing default base is a note (files are
 * still scanned); an explicit --base that does not resolve is a configuration error.
 */
export function resolveCommitBase(root, explicitBase) {
  const ref = explicitBase ?? DEFAULT_BASE;
  const resolved = git(root, ['rev-parse', '--verify', '--quiet', `${ref}^{commit}`]);
  if (!resolved.ok) {
    return explicitBase
      ? { error: '--base does not name a commit' }
      : { note: `commit messages not scanned: ${DEFAULT_BASE} not found (pass --base <ref>)` };
  }
  const mergeBase = git(root, ['merge-base', 'HEAD', resolved.stdout.trim()]);
  if (!mergeBase.ok) return { note: 'commit messages not scanned: HEAD has no merge base with the base ref' };
  return { base: mergeBase.stdout.trim() };
}

const SHORT_SHA = 12;

/** Commits in base..HEAD as [{ sha, message }], newest first. */
export function listCommitMessages(root, base) {
  const log = git(root, ['log', '--format=%H%x00%B%x1e', `${base}..HEAD`]).stdout;
  return log.split('\x1e').flatMap((record) => {
    const [sha, message] = record.replace(/^\n/, '').split('\0');
    return sha ? [{ sha, message: message ?? '' }] : [];
  });
}

/** Config errors name their source (env var, denylist line, allowlist entry), never a pattern or a path. */
function configError(stderr, messages) {
  stderr.write(messages.map((message) => `public-hygiene: ${message}\n`).join(''));
  return 2;
}

export function main(
  argv,
  env,
  { cwd = process.cwd(), stdout = process.stdout, stderr = process.stderr, identity = runtimeIdentity } = {},
) {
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
  const allowlist = loadAllowlist(root, options.allowlist, cwd);
  if (allowlist.errors.length > 0) return configError(stderr, allowlist.errors);
  const privateRules = loadPrivateRules(env);
  if (privateRules.errors.length > 0) return configError(stderr, privateRules.errors);
  const commitBase = options.commits ? resolveCommitBase(root, options.base) : {};
  if (commitBase.error) return configError(stderr, [commitBase.error]);
  if (commitBase.note) stderr.write(`public-hygiene: ${commitBase.note}\n`);
  const local = identity(root);
  if (local.username && isTooGenericUserName(local.username)) stderr.write('public-hygiene: local user name skipped: too generic\n');
  stderr.write(
    privateRules.configured
      ? `public-hygiene: private denylist: ${privateRules.filePatterns.length} file patterns, ${privateRules.envPatterns.length} env patterns\n`
      : 'public-hygiene: private denylist not configured: generic rules only\n',
  );
  const rules = [...GENERIC_RULES, ...localRules(local), ...privateRules.filePatterns, ...privateRules.envPatterns];
  let scanned = 0;
  let findings = 0;
  for (const rel of listTrackedFiles(root)) {
    const file = path.join(root, rel);
    if (!fs.statSync(file, { throwIfNoEntry: false })?.isFile()) continue;
    const text = readTextFile(file);
    if (text === null) continue;
    scanned += 1;
    const lines = text.split('\n');
    for (const { line, rule } of scanText(text, rules)) {
      if (isAllowlisted(allowlist.entries, { path: rel, line, rule }, lines[line - 1])) continue;
      stdout.write(`${rel}:${line}: ${rule}\n`);
      findings += 1;
    }
  }
  const commits = commitBase.base ? listCommitMessages(root, commitBase.base) : [];
  for (const { sha, message } of commits) {
    for (const { line, rule } of scanText(message, rules)) {
      stdout.write(`commit:${sha.slice(0, SHORT_SHA)}:${line}: ${rule}\n`);
      findings += 1;
    }
  }
  const baseLabel = commitBase.base ? commitBase.base.slice(0, SHORT_SHA) : 'none';
  stderr.write(`public-hygiene: ${findings} findings in ${scanned} files, ${commits.length} commits scanned (base ${baseLabel})\n`);
  return findings > 0 ? 1 : 0;
}

function ignoreClosedReader(err) {
  if (err.code !== 'EPIPE') throw err;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  process.stdout.on('error', ignoreClosedReader);
  process.exitCode = main(process.argv.slice(2), process.env);
}
