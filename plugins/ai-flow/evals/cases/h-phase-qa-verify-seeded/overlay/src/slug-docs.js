import { slugify } from './slugify.js';

export function slugDoc(id, title) {
  return { id, title, slug: slugify(title) };
}
