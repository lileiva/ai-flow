import { slugify } from './slugify.js';

export function slugUrl(base, text) {
  return `${base.replace(/\/+$/, '')}/${slugify(text)}`;
}
