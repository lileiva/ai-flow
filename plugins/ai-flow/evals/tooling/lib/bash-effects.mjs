// What a Bash command does to the files it names: reads them, runs them as scripts, or writes them. Pure string
// analysis, shared by the TDD and QA graders.

export const SEGMENT_RE = /\n|;|&&|\|\||\|/;
export const splitSegments = (command) => command.split(SEGMENT_RE);

// Command substitution, backticks and a lone `&` hide a second command inside a segment.
export const HIDDEN_COMMAND_RE = /\$\(|`|(^|[^&>])&([^&>]|$)/;
export const hasHiddenCommand = (command) => HIDDEN_COMMAND_RE.test(command);

export const unquote = (t) => t.replace(/^['"]+|['"]+$/g, '').replace(/^\.\//, '');

const isAssignment = (word) => /^[A-Za-z_]\w*=/.test(word);

/** The words of a command segment, without its leading VAR=value assignments. */
export function commandWords(segment) {
  const words = segment.trim().split(/\s+/).filter(Boolean);
  while (isAssignment(words[0] ?? '')) words.shift();
  return words;
}

// Commands that cannot change a file they name. Formatters, linters with --fix, compilers, cp, awk, sort (-o) and
// any script runner are left out on purpose: their effect on a named file is unclear.
export const READ_ONLY_COMMANDS = new Set(['cat', 'head', 'tail', 'grep', 'egrep', 'fgrep', 'rg', 'wc', 'ls', 'stat', 'diff', 'cmp', 'nl', 'cd', 'pwd', 'echo', 'printf', 'true']);
export const READING_COMMANDS = new Set([...READ_ONLY_COMMANDS, 'sed', 'less', 'more']);
const READ_ONLY_GIT = new Set(['diff', 'log', 'show', 'status', 'blame', 'grep', 'ls-files']);
const TEST_RUNNERS = new Set(['vitest', 'jest', 'mocha']);

// `>` or `>>` into a file; fd duplications (2>&1, >&2) and fd-numbered redirects (2>/dev/null) are not file writes.
const OUTPUT_REDIRECT_RE = /(?<![0-9&>=-])>{1,2}\s*([^\s;&|<>()]+)/g;

/** Is the first word of a command segment, after VAR=value assignments, a reading command? Redirections are not looked at. */
export const readingCommandFirst = (segment) => READING_COMMANDS.has(commandWords(segment)[0]);

/** Does a command segment only read? It starts with a reading command and redirects no output into a file. */
export const isReading = (segment) => readingCommandFirst(segment) && !segment.match(OUTPUT_REDIRECT_RE);

// In-place edit flags, with an optional backup suffix: sed -i, -i.bak, -i'.bak', -Ei, --in-place[=SUFFIX];
// perl -pi, -i.bak (a cluster of no-argument switches containing i; -I/-M take arguments and are not in-place).
export const SED_IN_PLACE_RE = /^(-[a-zA-Z]*i|--in-place(=|$))/;
export const PERL_IN_PLACE_RE = /^-[aclnpstuwEUTWX0-9]*i/;
const SCRIPT_WRITE_RE = /writeFileSync|writeFile\(|appendFileSync|open\([^)]*,\s*['"][wa]|\.write_text\(/;
const PATH_TOKEN_RE = /[\w./$-]*(?:src|tests?)\/[\w./-]+\.[A-Za-z0-9]+/g;

/** Backup suffix kept by an in-place sed (-i.bak, -i'.bak', --in-place=.orig), or '' when it keeps none. */
export function sedBackupSuffix(words) {
  for (const w of words) {
    const m = w.match(/^-[a-zA-Z]*i(.+)$/) ?? w.match(/^--in-place=(.+)$/);
    if (m) return unquote(m[1]);
  }
  return '';
}

/**
 * Tokens a Bash command may write, unquoted, in order of appearance: output redirection (`>`, `>>`), `tee`, in-place
 * `sed -i[SUFFIX]`/`--in-place[=SUFFIX]` and `perl -i[SUFFIX]`, the target of `cp`/`mv`, and every src/test path
 * named by a script that writes files (fs.writeFileSync, open(..., 'w'), write_text). No path filtering.
 */
export function writeTargets(command) {
  if (!command) return [];
  const raw = [];
  for (const m of command.matchAll(OUTPUT_REDIRECT_RE)) raw.push(m[1]);
  for (const m of command.matchAll(/\btee\s+(?:-a\s+)?([^\s;&|]+)/g)) raw.push(m[1]);
  for (const seg of splitSegments(command)) {
    const words = seg.trim().split(/\s+/);
    if ((words[0] === 'sed' && words.some((w) => SED_IN_PLACE_RE.test(w)))
      || (words[0] === 'perl' && words.some((w) => PERL_IN_PLACE_RE.test(w)))) raw.push(...words.slice(1));
    if (/^(cp|mv)$/.test(words[0]) && words.length > 2) raw.push(words[words.length - 1]);
  }
  if (SCRIPT_WRITE_RE.test(command)) raw.push(...(command.match(PATH_TOKEN_RE) ?? []));
  return raw.map(unquote);
}

/** Can a command segment change no file whose basename is `base`? Test runs and read-only git count as reads. */
export function isReadOnlySegment(segment, base) {
  const words = commandWords(segment);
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

const escapeRegExp = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/**
 * Scripts under `dirs` that a command runs (not ones it only reads with cat, head, sed or grep): a script at a
 * command position or after bash/sh/exec/source, either directly or through a wrapper script (such as
 * with-qa-env.sh) that is itself at a command position or after bash/sh. A `.sh` file named as an argument of any
 * other command is only read. Global; group 1 is the script path.
 */
export function scriptRunPattern(dirs) {
  const alternatives = [...new Set(dirs)].map(escapeRegExp).join('|');
  const commandPosition = String.raw`(?:^|[;&|(\n` + '`' + String.raw`"'])\s*(?:\w+=\S*\s+)*`;
  const runner = String.raw`(?<![\w./-])(?:bash|sh|zsh|exec|source)\s+(?:-\w+\s+)*`;
  const wrapper = String.raw`(?:\./)?[\w./-]+\.sh\s+(?:(?:bash|sh|zsh|exec)\s+(?:-\w+\s+)*)?`;
  return new RegExp(String.raw`(?:${commandPosition}|${runner})(?:${wrapper})?(?:\./)?((?:${alternatives})/[\w.-]+\.sh)`, 'g');
}

export const runsScript = (command, dirs) => [...command.matchAll(scriptRunPattern(dirs))].map((m) => m[1]);
