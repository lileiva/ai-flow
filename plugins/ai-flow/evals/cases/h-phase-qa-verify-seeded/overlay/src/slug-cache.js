import { slugify } from './slugify.js';

const cache = new Map();

export function cachedSlug(text) {
  if (!cache.has(text)) cache.set(text, slugify(text));
  return cache.get(text);
}
