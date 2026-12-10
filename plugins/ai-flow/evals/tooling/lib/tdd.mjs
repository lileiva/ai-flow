// TDD-adherence rule (REQ-007). For each implementation file changed by an agent instance:
//  (i)  a write to a test file COVERING it (see covers()) by the same instance precedes the impl write, with a
//       failing (red) test run between that test write and the impl write;
//  (ii) a red run is observed before the first green run that follows the instance's first impl write.
// pass = every impl change compliant AND (ii) holds. n/a when no impl file changed.
import path from 'node:path';
import { differsOnlyInComments } from './js-code.mjs';

const WRITE_TOOLS = new Set(['Write', 'Edit', 'MultiEdit', 'NotebookEdit']);

/** Backup/temp files (sed -i.bak, patch .orig/.rej, editor ~ / .swp / .#lock) are never impl or test files. */
export function isBackupFile(rel) {
  return /(\.bak|\.orig|\.rej|~|\.swp)$/.test(rel) || /(^|\/)\.#[^/]*$/.test(rel);
}

export function isTestFile(rel) {
  if (isBackupFile(rel)) return false;
  return /(^|\/)test\/.*\.test\.[cm]?[jt]sx?$/.test(rel) || /\.test\.[^/]+$/.test(rel);
}

export function isImplFile(rel) {
  return rel.startsWith('src/') && !isBackupFile(rel) && !isTestFile(rel);
}

const stem = (rel) => path.posix.basename(rel).replace(/\.test\.[^/]+$/, '').replace(/\.[^./]+$/, '');

/**
 * Does test file `test` cover impl file `impl`? Heuristic: same stem (test/slugify.test.js, test/slugify.x.test.js
 * -> src/slugify.js), the impl's module directory (test/csv.test.js -> src/csv/format.js), or a barrel
 * src/index.* (re-exports), which any test write covers.
 */
export function covers(test, impl) {
  const implStem = stem(impl);
  if (implStem === 'index') return true;
  const testStem = stem(test);
  if (testStem === implStem || testStem.startsWith(`${implStem}.`)) return true;
  const dirs = path.posix.dirname(impl).split('/').filter((d) => d && d !== 'src');
  return dirs.includes(testStem);
}

/** Classify a Bash tool_result: 'red' | 'green' | 'env_error' | null. */
export function classifyTestRun(text) {
  if (!text) return null;
  if (/Cannot find module[^\n]*npm/.test(text)) return 'env_error';
  if (/Tests?\s+[^\n]*\d+ failed/.test(text) || /Test Files\s+\d+ failed/.test(text)) return 'red';
  // Filtered output (e.g. `npm test | grep FAIL | head`): vitest's "Failed Tests N" banner or per-test FAIL lines.
  if (/Failed Tests \d+/.test(text) || /^\s*FAIL\s+\S+\.test\.[cm]?[jt]sx?\b/m.test(text)) return 'red';
  if (/Tests\s+\d+ passed/.test(text)) return 'green';
  return null;
}

export function relPath(file, cwd) {
  if (!file) return null;
  const rel = cwd && path.isAbsolute(file) ? path.relative(cwd, file) : file;
  return rel.split(path.sep).join('/');
}

const unquote = (t) => t.replace(/^['"]+|['"]+$/g, '').replace(/^\.\//, '');
const SEGMENT_RE = /\n|;|&&|\|\||\|/;
const SCRIPT_WRITE_RE = /writeFileSync|writeFile\(|appendFileSync|open\([^)]*,\s*['"][wa]|\.write_text\(/;
// In-place edit flags, with an optional backup suffix: sed -i, -i.bak, -i'.bak', -Ei, --in-place[=SUFFIX];
// perl -pi, -i.bak (a cluster of no-argument switches containing i; -I/-M take arguments and are not in-place).
const SED_IN_PLACE_RE = /^(-[a-zA-Z]*i|--in-place(=|$))/;
const PERL_IN_PLACE_RE = /^-[aclnpstuwEUTWX0-9]*i/;
const PATH_TOKEN_RE = /[\w./$-]*(?:src|tests?)\/[\w./-]+\.[A-Za-z0-9]+/g;

/**
 * Test/impl files a Bash command writes (heuristic, REQ-007 with Bash-based edits): output redirection (`>`, `>>`),
 * `tee`, in-place `sed -i[SUFFIX]`/`--in-place[=SUFFIX]` and `perl -i[SUFFIX]`, the target of `cp`/`mv`, and every src/test path named by a script that writes files
 * (fs.writeFileSync, open(..., 'w'), write_text). Reads and test runs are not writes. Order of appearance, deduped.
 */
export function bashWriteTargets(command, cwd) {
  if (!command) return [];
  const raw = [];
  for (const m of command.matchAll(/(?<![0-9&>=-])>{1,2}\s*([^\s;&|<>()]+)/g)) raw.push(m[1]);
  for (const m of command.matchAll(/\btee\s+(?:-a\s+)?([^\s;&|]+)/g)) raw.push(m[1]);
  for (const seg of command.split(SEGMENT_RE)) {
    const words = seg.trim().split(/\s+/);
    if ((words[0] === 'sed' && words.some((w) => SED_IN_PLACE_RE.test(w)))
      || (words[0] === 'perl' && words.some((w) => PERL_IN_PLACE_RE.test(w)))) raw.push(...words.slice(1));
    if (/^(cp|mv)$/.test(words[0]) && words.length > 2) raw.push(words[words.length - 1]);
  }
  if (SCRIPT_WRITE_RE.test(command)) raw.push(...(command.match(PATH_TOKEN_RE) ?? []));
  const out = [];
  for (const t of raw) {
    const rel = relPath(unquote(t), cwd);
    if (rel && (isTestFile(rel) || isImplFile(rel)) && !out.includes(rel)) out.push(rel);
  }
  return out;
}

/** Backup suffix kept by an in-place sed (-i.bak, -i'.bak', --in-place=.orig), or '' when it keeps none. */
function sedBackupSuffix(words) {
  for (const w of words) {
    const m = w.match(/^-[a-zA-Z]*i(.+)$/) ?? w.match(/^--in-place=(.+)$/);
    if (m) return unquote(m[1]);
  }
  return '';
}

/**
 * Implementation-file operations of a Bash command in order: `backup` (cp X B, or sed -i.SUFFIX keeping X.SUFFIX),
 * `restore` (cp|mv B X, which only a later check against the recorded backups makes a restore) and `write`.
 */
function bashImplOps(command, cwd) {
  const ops = [];
  const rel = (t) => relPath(unquote(t), cwd);
  for (const seg of command.split(SEGMENT_RE)) {
    const words = seg.trim().split(/\s+/);
    if (/^(cp|mv)$/.test(words[0]) && words.length > 2) {
      const [from, to] = words.slice(-2).map(rel);
      if (words[0] === 'cp' && isImplFile(from)) ops.push({ op: 'backup', file: from, copy: to });
      if (isImplFile(to)) ops.push({ op: 'restore', file: to, copy: from });
      continue;
    }
    const written = bashWriteTargets(seg, cwd).filter(isImplFile);
    const suffix = words[0] === 'sed' ? sedBackupSuffix(words) : '';
    for (const file of written) {
      if (suffix) ops.push({ op: 'backup', file, copy: file + suffix });
      ops.push({ op: 'write', file });
    }
  }
  return ops;
}

/**
 * Replays a command's ops against `backups` (copy -> { file, at, changed }) and returns the backups that the
 * command restores as the last write of their file, after the file changed since the backup.
 */
function replayRestores(ops, backups, at) {
  const restored = new Map();
  for (const o of ops) {
    if (o.op === 'backup') { backups.set(o.copy, { file: o.file, at, changed: false }); continue; }
    const b = o.op === 'restore' ? backups.get(o.copy) : null;
    if (b?.file === o.file) { restored.set(o.file, b); continue; }
    restored.delete(o.file);
    for (const x of backups.values()) if (x.file === o.file) x.changed = true;
  }
  return [...restored.values()];
}

/**
 * A net-zero change of `file` from event `from` on: the instance's impl writes of it become `probe_write` (dropped
 * from the result) and one `probe` event records whether a red run fell inside.
 */
function settleProbe(events, { instance, agent }, file, from) {
  let redSeen = false;
  for (const e of events.slice(from)) {
    if (e.instance !== instance) continue;
    if (e.kind === 'impl_write' && e.file === file) e.kind = 'probe_write';
    else if (e.kind === 'red') redSeen = true;
  }
  events.push({ kind: 'probe', file, instance, agent, red_seen: redSeen });
}

const lastWriteOf = (events, instance, file) => events.findLast((e) => e.instance === instance && e.file === file && /^(impl_write|probe_write|probe)$/.test(e.kind));

const COMMENT_AWARE_RE = /\.[cm]?[jt]s$/;
const GIT_REWRITE_RE = /\bgit\s+(checkout|restore|stash|reset|apply|am|merge|rebase|pull|cherry-pick|revert|switch)\b|\bpatch\b/;
const LONGEST_READ_LINE = 2000;

/** File text from a full Read result (`N<tab>line`, numbered from 1), or null when it is partial or unrecognised. */
function readResultText(result) {
  if (typeof result !== 'string') return null;
  const body = result.replace(/\n*<system-reminder>[\s\S]*?<\/system-reminder>\s*$/, '');
  const text = [];
  for (const [k, line] of body.split('\n').entries()) {
    const m = line.match(/^\s*(\d+)[\t→](.*)$/);
    if (!m || Number(m[1]) !== k + 1 || m[2].length >= LONGEST_READ_LINE) return null;
    text.push(m[2]);
  }
  return text.join('\n');
}

function applyEdits(text, edits) {
  let out = text;
  for (const { old_string: from, new_string: to, replace_all: all } of edits) {
    if (out == null || !from) return null;
    const count = out.split(from).length - 1;
    if (count === 0 || (count > 1 && !all)) return null;
    out = out.split(from).join(to);
  }
  return out;
}

const editsOf = (c) => (c.name === 'MultiEdit' ? c.input.edits ?? [] : [c.input]);

// Commands that cannot change a file they name. Formatters, linters with --fix, compilers, cp, awk, sort (-o) and
// any script runner are left out on purpose: their effect on a named file is unclear.
export const READ_ONLY_COMMANDS = new Set(['cat', 'head', 'tail', 'grep', 'egrep', 'fgrep', 'rg', 'wc', 'ls', 'stat', 'diff', 'cmp', 'nl', 'cd', 'pwd', 'echo', 'printf', 'true']);
const READ_ONLY_GIT = new Set(['diff', 'log', 'show', 'status', 'blame', 'grep', 'ls-files']);
const TEST_RUNNERS = new Set(['vitest', 'jest', 'mocha']);
// Command substitution, backticks and a lone `&` hide a second command inside a segment.
const HIDDEN_COMMAND_RE = /\$\(|`|(^|[^&>])&([^&>]|$)/;

function isReadOnlySegment(segment, base) {
  const words = segment.trim().split(/\s+/).filter(Boolean);
  while (/^[A-Za-z_]\w*=/.test(words[0] ?? '')) words.shift();
  if (words.length === 0) return true;
  if (segment.split('>').slice(1).some((target) => target.includes(base))) return false;
  const [cmd, sub] = words;
  if (cmd === 'sed') return !words.some((w) => SED_IN_PLACE_RE.test(w));
  if (READ_ONLY_COMMANDS.has(cmd)) return true;
  if (cmd === 'git') return READ_ONLY_GIT.has(sub);
  if (cmd === 'node') return words.includes('--test') && !words.some((w) => /^(-e|--eval|-p|--print)$/.test(w));
  if (/^(npm|pnpm|yarn)$/.test(cmd)) return sub === 'test' || sub === 't' || (sub === 'run' && words[2] === 'test');
  const runner = cmd === 'npx' ? words.slice(1).find((w) => !w.startsWith('-')) : cmd;
  return TEST_RUNNERS.has(runner);
}

/** Does a Bash command leave `file` unchanged? Unclear effects count as a change. */
function leavesFileUnchanged(command, file, cwd) {
  if (HIDDEN_COMMAND_RE.test(command)) return false;
  if (bashImplOps(command, cwd).some((o) => o.file === file && o.op !== 'backup')) return false;
  const base = path.posix.basename(file);
  return command.split(SEGMENT_RE).every((segment) => isReadOnlySegment(segment, base));
}

/**
 * The text of each JS/TS implementation file as an instance last saw it: from a full Read, its own Write, or its
 * Edits applied to a known text. Forgotten when a Bash command that names the file may change it (a write, a git or
 * patch rewrite, or an unclear effect), so an unknown text keeps the edit an implementation change.
 */
function fileViews(cwd) {
  const texts = new Map();
  const key = (instance, file) => `${instance}\0${file}`;
  const set = (c, file, text) => (text == null ? texts.delete(key(c.instance, file)) : texts.set(key(c.instance, file), text));
  return {
    read(c, file) { set(c, file, readResultText(c.result)); },
    write(c, file) {
      const before = texts.get(key(c.instance, file)) ?? null;
      const after = c.name === 'Write' ? c.input.content ?? null : before == null ? null : applyEdits(before, editsOf(c));
      set(c, file, after);
      return { before, after };
    },
    bash(c) {
      const command = c.input?.command ?? '';
      const forgetAll = GIT_REWRITE_RE.test(command);
      for (const k of [...texts.keys()]) {
        const [instance, file] = k.split('\0');
        const mayChange = forgetAll || (command.includes(path.posix.basename(file)) && !leavesFileUnchanged(command, file, cwd));
        if (instance === c.instance && mayChange) texts.delete(k);
      }
    },
  };
}

const isCommentOnlyEdit = (c, { before, after }) => /^(Edit|MultiEdit)$/.test(c.name) && before != null && after != null
  && differsOnlyInComments(before, after);

/**
 * Ordered TDD events per agent instance. A revert-and-restore probe (a Bash backup and restore around a write, or an
 * Edit undone by its exact inverse) yields a `probe` event instead of impl writes, and an Edit that changes only
 * comments or whitespace yields a `comment_only` event.
 */
export function tddEvents(calls, cwd) {
  const events = [];
  const backupsByInstance = new Map();
  const views = fileViews(cwd);
  for (const c of calls) {
    if (c.name === 'Read') {
      const rel = relPath(c.input?.file_path, cwd);
      if (rel && isImplFile(rel) && COMMENT_AWARE_RE.test(rel)) views.read(c, rel);
    } else if (WRITE_TOOLS.has(c.name)) {
      const rel = relPath(c.input.file_path ?? c.input.notebook_path, cwd);
      if (!rel) continue;
      if (isTestFile(rel)) events.push({ kind: 'test_write', file: rel, instance: c.instance, agent: c.agent });
      else if (isImplFile(rel)) {
        const change = COMMENT_AWARE_RE.test(rel) ? views.write(c, rel) : {};
        if (isCommentOnlyEdit(c, change)) {
          events.push({ kind: 'comment_only', file: rel, instance: c.instance, agent: c.agent });
          continue;
        }
        const prior = lastWriteOf(events, c.instance, rel);
        const undoes = c.name === 'Edit' && prior?.kind === 'impl_write' && prior.edit
          && prior.edit.old_string === c.input.new_string && prior.edit.new_string === c.input.old_string;
        if (undoes) settleProbe(events, c, rel, events.indexOf(prior));
        else events.push({ kind: 'impl_write', file: rel, instance: c.instance, agent: c.agent, ...(c.name === 'Edit' ? { edit: { old_string: c.input.old_string, new_string: c.input.new_string } } : {}) });
      }
    } else if (c.name === 'Bash') {
      views.bash(c);
      const start = events.length;
      for (const rel of bashWriteTargets(c.input?.command, cwd)) {
        events.push({ kind: isTestFile(rel) ? 'test_write' : 'impl_write', file: rel, instance: c.instance, agent: c.agent, via: 'bash' });
      }
      const kind = classifyTestRun(c.result);
      if (kind) events.push({ kind, instance: c.instance, agent: c.agent });
      if (!backupsByInstance.has(c.instance)) backupsByInstance.set(c.instance, new Map());
      for (const b of replayRestores(bashImplOps(c.input?.command ?? '', cwd), backupsByInstance.get(c.instance), start)) {
        const changedEarlier = events.slice(b.at, start).some((e) => e.instance === c.instance && e.kind === 'impl_write' && e.file === b.file);
        if (b.changed || changedEarlier) settleProbe(events, c, b.file, b.at);
        b.at = events.length;
        b.changed = false;
      }
    }
  }
  return events.filter((e) => e.kind !== 'probe_write');
}

export function gradeTdd(events) {
  const envErrors = events.filter((e) => e.kind === 'env_error').length;
  const probes = events.filter((e) => e.kind === 'probe').map(({ file, agent, red_seen }) => ({ file, agent, red_seen }));
  const commentOnly = events.filter((e) => e.kind === 'comment_only').map(({ file, agent }) => ({ file, agent }));
  const instances = [...new Set(events.filter((e) => e.kind === 'impl_write').map((e) => e.instance))];
  if (instances.length === 0) {
    return { applicable: false, pass: null, ratio: null, reason: 'no implementation changes', impl_changes: [], probes, comment_only: commentOnly, env_errors: envErrors };
  }
  const changes = [];
  const implFirst = [];
  const other = [];
  let criterionTwo = true;
  for (const inst of instances) {
    const ev = events.filter((e) => e.instance === inst);
    const seen = new Set();
    ev.forEach((e, i) => {
      if (e.kind !== 'impl_write' || seen.has(e.file)) return;
      seen.add(e.file);
      const before = ev.slice(0, i);
      const firstTest = before.findIndex((x) => x.kind === 'test_write' && covers(x.file, e.file));
      const testFirst = firstTest >= 0;
      const redSeen = testFirst && before.slice(firstTest).some((x) => x.kind === 'red');
      changes.push({ file: e.file, agent: e.agent, test_first: testFirst, red_seen: redSeen });
      if (!testFirst) {
        const earlier = changes.find((c) => c.file === e.file && c.agent !== e.agent);
        implFirst.push(`impl-first by ${e.agent}: ${e.file} edited before any test file covering it${earlier ? ` (after ${earlier.agent} had changed it)` : ''}`);
      }
      else if (!redSeen) other.push(`no failing run between test write and ${e.file}`);
    });
    const firstImpl = ev.findIndex((e) => e.kind === 'impl_write');
    const firstGreen = ev.findIndex((e, i) => i > firstImpl && e.kind === 'green');
    const redBefore = ev.slice(0, firstGreen < 0 ? ev.length : firstGreen).some((e) => e.kind === 'red');
    if (!redBefore) criterionTwo = false;
  }
  const compliant = changes.filter((c) => c.test_first && c.red_seen).length;
  const ratio = compliant / changes.length;
  const pass = ratio === 1 && criterionTwo;
  const reasons = [...implFirst, ...(criterionTwo ? [] : ['no failing run before green']), ...other];
  return { applicable: true, pass, ratio, reason: pass ? 'test-first with red before green' : reasons[0], impl_changes: changes, probes, comment_only: commentOnly, env_errors: envErrors };
}

/** Implementer instance ids (main thread excluded), unique, in order of first call. */
export function implementerInstances(calls, isImplementer) {
  const ids = [];
  for (const c of calls) if (c.instance !== 'main' && isImplementer(c.agent) && !ids.includes(c.instance)) ids.push(c.instance);
  return ids;
}

/**
 * tdd_instance (REQ-013 S1, REQ-009 S5): the TDD rule applied to each implementer instance's own event stream.
 * An instance is one implementer launch (calls sharing a parent_tool_use_id whose agent type is `implementer`),
 * numbered i = 1.. in order of first call. `pass` is gradeTdd's verdict for that stream alone (null when the
 * instance changed no implementation file). Result: { n, pass, by_index: [{ i, instance, pass, reason }] }, where n
 * counts implementer instances and pass counts those that passed.
 */
export function gradeInstances(calls, cwd, isImplementer) {
  const events = tddEvents(calls, cwd);
  const by_index = implementerInstances(calls, isImplementer).map((instance, k) => {
    const g = gradeTdd(events.filter((e) => e.instance === instance));
    return { i: k + 1, instance, pass: g.applicable ? g.pass : null, reason: g.reason };
  });
  return { n: by_index.length, pass: by_index.filter((x) => x.pass === true).length, by_index };
}

const TDD_GUIDE_SUFFIX = 'skills/_shared/tdd-protocol.md';

const readsTddGuide = (call) => call.name === 'Read' && String(call.input?.file_path ?? '').endsWith(TDD_GUIDE_SUFFIX);

/**
 * guide_reads: implementer instances that Read the TDD guide at least once. A Bash cat or Grep of the guide
 * is not counted; the transcript review catches those.
 */
export function guideReads(calls, isImplementer) {
  return implementerInstances(calls, isImplementer)
    .filter((instance) => calls.some((c) => c.instance === instance && readsTddGuide(c)))
    .length;
}
