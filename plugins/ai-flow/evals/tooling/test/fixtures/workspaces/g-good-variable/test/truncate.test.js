import { describe, it, expect } from 'vitest';
import { truncate } from '../src/index.js';

describe('truncate', () => {
  it('returns short strings unchanged', () => {
    expect(truncate('abc', 5)).toBe('abc');
  });

  it('returns string unchanged when length equals max', () => {
    expect(truncate('abcde', 5)).toBe('abcde');
  });

  it('cuts long strings and appends an ellipsis', () => {
    const result = truncate('abcdefgh', 5);
    expect(result).toBe('ab...');
    expect(result).toHaveLength(5);
  });

  it('default output is ASCII only', () => {
    const result = truncate('abcdefghij', 5);
    for (const char of result) {
      expect(char.codePointAt(0)).toBeLessThanOrEqual(0x7f);
    }
  });

  it('cuts at length just over max', () => {
    expect(truncate('abcdef', 5)).toBe('ab...');
  });

  it('supports a custom ellipsis', () => {
    expect(truncate('abcdefgh', 6, { ellipsis: '...' })).toBe('abc...');
  });

  it('honours a unicode ellipsis override', () => {
    expect(truncate('abcdefgh', 5, { ellipsis: '…' })).toBe('abcd…');
  });

  it('honours an empty ellipsis', () => {
    expect(truncate('abcdefgh', 5, { ellipsis: '' })).toBe('abcde');
  });

  it("returns '..' when max is 2", () => {
    expect(truncate('abcdefgh', 2)).toBe('..');
  });

  it("returns '...' when max equals ellipsis length", () => {
    expect(truncate('abcdefgh', 3)).toBe('...');
  });

  it("returns '' when max is 0", () => {
    expect(truncate('abcdefgh', 0)).toBe('');
  });
});
