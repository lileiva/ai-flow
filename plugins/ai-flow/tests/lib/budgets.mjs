// The single table of size caps for the plugin structure suite. Paths are relative to plugins/ai-flow.

/**
 * @typedef {object} Budget
 * @property {string} id
 * @property {string} file
 * @property {'file'|'section'|'body'|'hook-context'} measure whole file, the `## <section>` of it, the body after
 *   the frontmatter, or the additional context the SessionStart hook prints
 * @property {string} [section]
 * @property {'chars'|'words'} unit
 * @property {number} cap
 * @property {'always'|'on-demand'} load
 */

/** @type {readonly Budget[]} */
export const BUDGETS = Object.freeze([
  { id: 'core', file: 'skills/using-ai-flow/SKILL.md', measure: 'file', unit: 'chars', cap: 10000, load: 'always' },
  { id: 'tdd-card', file: 'agents/implementer.md', section: 'TDD core card', measure: 'section', unit: 'words', cap: 240, load: 'always' },
  { id: 'hook-context-deps-present', file: 'hooks/session-start', measure: 'hook-context', unit: 'chars', cap: 900, load: 'always' },
  { id: 'hook-context-deps-missing', file: 'hooks/session-start', measure: 'hook-context', unit: 'chars', cap: 2400, load: 'always' },
  { id: 'detail-apply', file: 'skills/coordinating-apply/SKILL.md', measure: 'file', unit: 'chars', cap: 8000, load: 'on-demand' },
  { id: 'detail-commands', file: 'skills/coordinating-commands/SKILL.md', measure: 'file', unit: 'chars', cap: 8000, load: 'on-demand' },
  { id: 'detail-qa', file: 'skills/coordinating-qa/SKILL.md', measure: 'file', unit: 'chars', cap: 8000, load: 'on-demand' },
  { id: 'tdd-guide-words', file: 'skills/_shared/tdd-protocol.md', measure: 'file', unit: 'words', cap: 2600, load: 'on-demand' },
  { id: 'tdd-guide-chars', file: 'skills/_shared/tdd-protocol.md', measure: 'file', unit: 'chars', cap: 18000, load: 'on-demand' },
  { id: 'qa-doc-words', file: 'skills/_shared/qa-verification.md', measure: 'file', unit: 'words', cap: 2400, load: 'on-demand' },
  { id: 'qa-doc-chars', file: 'skills/_shared/qa-verification.md', measure: 'file', unit: 'chars', cap: 18000, load: 'on-demand' },
  { id: 'watch-doc-words', file: 'skills/_shared/regression-watch.md', measure: 'file', unit: 'words', cap: 600, load: 'on-demand' },
  { id: 'command-stub-body', file: 'agents/orchestrator.md', measure: 'body', unit: 'chars', cap: 600, load: 'on-demand' },
].map((row) => Object.freeze(row)));

/** The budget row with this id; throws for an unknown id so a typo cannot pass as no cap. */
export function budget(id) {
  const row = BUDGETS.find((r) => r.id === id);
  if (!row) throw new Error(`unknown budget ${id}`);
  return row;
}

export function cap(id) {
  return budget(id).cap;
}

/** Size of text in a unit: chars is the string length, words the non-empty whitespace-separated tokens. */
export function measure(text, unit) {
  if (unit === 'chars') return text.length;
  if (unit === 'words') return text.split(/\s+/).filter(Boolean).length;
  throw new Error(`unknown unit ${unit}`);
}
