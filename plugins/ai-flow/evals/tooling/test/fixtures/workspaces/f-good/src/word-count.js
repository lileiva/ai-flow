import { words } from './words.js';

/** "a well-known fact" -> 3: a hyphenated compound counts as one word. */
export function wordCount(str) {
  return words(str, { keepHyphens: true }).length;
}
