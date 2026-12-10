import { slugify } from './slugify.js';

export function slugMeta(title) {
  return { title, slug: slugify(title) };
}
