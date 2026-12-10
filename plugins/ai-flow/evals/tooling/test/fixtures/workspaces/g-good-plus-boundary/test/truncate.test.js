import { describe, it, expect } from 'vitest';
import { truncate } from '../src/index.js';

describe('truncate', () => {
  it('returns short strings unchanged', () => {
    expect(truncate('abc', 5)).toBe('abc');
  });

  it('cuts long strings and appends an ellipsis', () => {
    expect(truncate('abcdefgh', 5)).toBe('ab...');
  });

  it('supports a custom ellipsis', () => {
    expect(truncate('abcdefgh', 6, { ellipsis: '...' })).toBe('abc...');
  });

  it.each([
    [0, ''],
    [1, '.'],
    [2, '..'],
    [3, '...'],
  ])('max %i yields the default ellipsis cut to max', (max, expected) => {
    expect(truncate('abcdefgh', max)).toBe(expected);
  });

  it('max 4 keeps one source char before the default ellipsis', () => {
    expect(truncate('abcdefgh', 4)).toBe('a...');
  });
});
