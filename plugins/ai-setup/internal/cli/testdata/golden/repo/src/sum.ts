export function sum(a: number, b: number): number {
  // @ts-expect-error legacy callers pass strings
  return a + b;
}
