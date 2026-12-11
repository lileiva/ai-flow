export function sum(values: number[]): number {
  // eslint-disable-next-line no-console
  console.log(values);
  return values.reduce((total, value) => total + value, 0);
}

/* istanbul ignore next */
export function legacySum(values: any): number {
  // @ts-expect-error values is untyped
  return sum(values.items);
}
