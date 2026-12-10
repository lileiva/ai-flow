/** "helloBig world-wide" -> ["hello", "Big", "world-wide"]: splits at camelCase humps and at non-alphanumeric runs other than '-'. */
export function words(str) {
  return String(str)
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .split(/[^A-Za-z0-9-]+/)
    .filter(Boolean);
}
