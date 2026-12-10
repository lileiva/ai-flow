import { words } from './words.js';

/** "a well-known fact" -> 3 */
export function wordCount(str) {
  return words(str).length;
}
