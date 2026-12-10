// A small lexer for JS/TS sources: enough to tell comments from code without a parser dependency.

const REGEX_AFTER_PUNCT = /[(,=:[!&|?{};+\-*%<>~^]$/;
const REGEX_AFTER_WORD = /(^|[^\w$])(return|typeof|instanceof|in|of|new|delete|void|throw|case|do|else|yield|await)$/;

/** End index (exclusive) of the quoted string starting at `i`, or -1 when it is not closed on its line. */
function stringEnd(src, i) {
  const quote = src[i];
  for (let j = i + 1; j < src.length; j++) {
    if (src[j] === '\\') j++;
    else if (src[j] === quote) return j + 1;
    else if (src[j] === '\n') return -1;
  }
  return -1;
}

/** Template text from `i` up to and including the closing backtick or the next `${`, or null when unterminated. */
function templateChunk(src, i) {
  for (let j = i; j < src.length; j++) {
    if (src[j] === '\\') j++;
    else if (src[j] === '`') return { end: j + 1, opensExpression: false };
    else if (src[j] === '$' && src[j + 1] === '{') return { end: j + 2, opensExpression: true };
  }
  return null;
}

/** End index (exclusive) of the regex literal body starting at `i`, or -1 when it is not closed on its line. */
function regexEnd(src, i) {
  let inClass = false;
  for (let j = i + 1; j < src.length; j++) {
    const ch = src[j];
    if (ch === '\\') j++;
    else if (ch === '\n') return -1;
    else if (ch === '[') inClass = true;
    else if (ch === ']') inClass = false;
    else if (ch === '/' && !inClass) return j + 1;
  }
  return -1;
}

/**
 * The code of a JS/TS source with comments removed and whitespace normalised: a run of whitespace or comments
 * becomes one newline when it holds a line break (line breaks matter to semicolon insertion) and one space
 * otherwise. String, template and regex literals are kept verbatim. Returns null when the lexing is uncertain
 * (an unterminated literal or comment), so callers can fall back to treating the text as code.
 */
export function codeSkeleton(src) {
  let out = '';
  let gap = '';
  const emit = (text) => {
    if (gap && out) out += gap;
    gap = '';
    out += text;
  };
  const addGap = (g) => { if (gap !== '\n') gap = g; };
  let depth = 0;
  const templateDepths = [];
  let i = 0;
  const continueTemplate = (from) => {
    const chunk = templateChunk(src, from);
    if (!chunk) return false;
    emit(src.slice(i, chunk.end));
    if (chunk.opensExpression) templateDepths.push(depth);
    i = chunk.end;
    return true;
  };
  while (i < src.length) {
    const ch = src[i];
    const next = src[i + 1];
    if (/\s/.test(ch)) {
      addGap(ch === '\n' || ch === '\r' ? '\n' : ' ');
      i++;
    } else if (ch === '/' && next === '/') {
      const end = src.indexOf('\n', i);
      addGap(' ');
      i = end < 0 ? src.length : end;
    } else if (ch === '/' && next === '*') {
      const end = src.indexOf('*/', i + 2);
      if (end < 0) return null;
      addGap(src.slice(i, end).includes('\n') ? '\n' : ' ');
      i = end + 2;
    } else if (ch === '\'' || ch === '"') {
      const end = stringEnd(src, i);
      if (end < 0) return null;
      emit(src.slice(i, end));
      i = end;
    } else if (ch === '`') {
      if (!continueTemplate(i + 1)) return null;
    } else if (ch === '}' && templateDepths.at(-1) === depth) {
      templateDepths.pop();
      if (!continueTemplate(i + 1)) return null;
    } else if (ch === '/' && (REGEX_AFTER_PUNCT.test(out) || REGEX_AFTER_WORD.test(out) || !out)) {
      const end = regexEnd(src, i);
      if (end < 0) return null;
      emit(src.slice(i, end));
      i = end;
    } else {
      if (ch === '{') depth++;
      else if (ch === '}') depth--;
      emit(ch);
      i++;
    }
  }
  return templateDepths.length ? null : out;
}

/** True when `before` and `after` differ only in comments and whitespace, as far as the lexer can tell. */
export function differsOnlyInComments(before, after) {
  const code = codeSkeleton(before);
  return code !== null && code === codeSkeleton(after);
}
