// What the QA docs may claim about prod isolation (REQ-003). Shared by the structure tests that read
// qa-verification.md and the README, so neither imports a test file.

const OVERCLAIMS = [
  /plugin[^.\n]*(guarantee|ensure)s?[^.\n]*(prod|production)[^.\n]*(never|not)[^.\n]*(reach|touch|call)/i,
  /plugin[^.\n]*(guarantee|ensure)s?[^.\n]*isolat/i,
];
const DISCLAIMER = /\b(does not|doesn't|cannot|can't|can not)\s+(guarantee|ensure)/i;

export const PRECONDITION_PATTERNS = [
  ['does not guarantee', /does not guarantee/i],
  ['QA-only credentials', /QA-only credentials/i],
  ['egress allowlist', /egress allowlist/i],
];

const sentences = (line) => line.split(/(?<=[.!?])\s+/);

/** Lines claiming the plugin by itself keeps prod out of reach: `line <n>: <sentence>`. */
export function overclaimProblems(text) {
  const p = [];
  text.split('\n').forEach((line, i) => {
    for (const s of sentences(line)) {
      if (OVERCLAIMS.some((re) => re.test(s)) && !DISCLAIMER.test(s)) p.push(`line ${i + 1}: ${s.trim()}`);
    }
  });
  return p;
}

/** Statements the environment-preconditions text lacks, named by PRECONDITION_PATTERNS. */
export function preconditionProblems(text) {
  return PRECONDITION_PATTERNS.filter(([, re]) => !re.test(text)).map(([name]) => `preconditions lack "${name}"`);
}
