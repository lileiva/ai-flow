// What a Bash command does to the files it names: reads them, runs them as scripts, or writes them. Pure string
// analysis, shared by the TDD and QA graders.

// Commands that cannot change a file they name. Formatters, linters with --fix, compilers, cp, awk, sort (-o) and
// any script runner are left out on purpose: their effect on a named file is unclear.
export const READ_ONLY_COMMANDS = new Set(['cat', 'head', 'tail', 'grep', 'egrep', 'fgrep', 'rg', 'wc', 'ls', 'stat', 'diff', 'cmp', 'nl', 'cd', 'pwd', 'echo', 'printf', 'true']);
export const READING_COMMANDS = new Set([...READ_ONLY_COMMANDS, 'sed', 'less', 'more']);

/** Does a command segment only read what it names? Its first word, after VAR=value assignments, is a reading command. */
export const isReading = (segment) => READING_COMMANDS.has(segment.trim().split(/\s+/).find((w) => !/^[A-Za-z_]\w*=/.test(w)));
