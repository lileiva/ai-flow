/**
 * "helloBig world-wide" -> ["hello", "Big", "world", "wide"]: splits at camelCase humps and at any non-alphanumeric run.
 * With { keepHyphens: true }, a hyphen between word characters joins them: "world-wide" stays one word.
 */
export function words(str, { keepHyphens = false } = {}) {
  const separators = keepHyphens ? /[^A-Za-z0-9-]+|-(?![A-Za-z0-9])|(?<![A-Za-z0-9])-/ : /[^A-Za-z0-9]+/;
  return String(str)
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .split(separators)
    .filter(Boolean);
}
