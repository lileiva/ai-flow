import { describe, it, expect } from 'vitest';
import { wordCount } from '../src/index.js';

describe('wordCount', () => {
  it('returns 0 for an empty string', () => {
    expect(wordCount('')).toBe(0);
  });

  it('counts a hyphenated compound as one word', () => {
    expect(wordCount('a well-known fact')).toBe(3);
  });
});
