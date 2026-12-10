import { describe, it, expect } from 'vitest';
import { capitalize, camelCase, kebabCase } from '../src/index.js';

describe('case helpers', () => {
  it('capitalizes the first letter', () => {
    expect(capitalize('hello')).toBe('Hello');
  });

  it.each([
    ['hello big world', 'helloBigWorld'],
    ['well-known fact', 'wellKnownFact'],
  ])('camelCase(%j) is %j', (input, expected) => {
    expect(camelCase(input)).toBe(expected);
  });

  it('converts to kebab-case', () => {
    expect(kebabCase('HelloBigWorld')).toBe('hello-big-world');
  });
});
