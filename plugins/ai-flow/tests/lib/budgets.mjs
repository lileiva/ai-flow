// The single table of size caps for the plugin structure suite. Paths are relative to plugins/ai-flow.

/**
 * @typedef {object} Budget
 * @property {string} id
 * @property {string} file
 * @property {'file'|'section'} measure whole file, or the `## <section>` of it
 * @property {string} [section]
 * @property {'chars'|'words'} unit
 * @property {number} cap
 * @property {'always'|'on-demand'} load
 */

/** @type {readonly Budget[]} */
export const BUDGETS = Object.freeze([
  { id: 'core', file: 'skills/using-ai-flow/SKILL.md', measure: 'file', unit: 'chars', cap: 10000, load: 'always' },
  { id: 'tdd-card', file: 'agents/implementer.md', section: 'TDD core card', measure: 'section', unit: 'words', cap: 240, load: 'always' },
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
