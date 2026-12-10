// Subscription rate-limit utilization from rate_limit_event trace lines (design F12; user decision 2026-10-18:
// informational only. Preflight warns at high utilization; rate-limited runs are harness errors that stop the runner).

/** { <window>: { utilization, status, resets_at } } keeping the highest utilization seen per window. */
export function rateLimitStatus(lines) {
  const out = {};
  for (const o of lines) {
    if (o.type !== 'rate_limit_event' || !o.rate_limit_info) continue;
    const i = o.rate_limit_info;
    const w = i.rateLimitType ?? i.type ?? 'unknown';
    // A rejected event (CLI 2.1.339) carries its utilization only under unifiedWindows[<window>].
    const u = typeof i.utilization === 'number' ? i.utilization : i.unifiedWindows?.[w]?.utilization;
    if (typeof u !== 'number') continue;
    if (!out[w] || u >= out[w].utilization) out[w] = { utilization: u, status: i.status ?? null, resets_at: i.resetsAt ?? null };
  }
  return out;
}

const isRateLimitError = (o) => o.error === 'rate_limit' || o.api_error_type === 'rate_limit_error' || o.api_error === 'usage_limit_reached' || o.api_error_status === 429;

/**
 * The limit text of the first rate-limit API error in a trace, else null: a synthetic assistant message
 * (is_api_error_message, main thread or subagent) or an is_error result. The run never got its answer, so it is a
 * harness error whatever the CLI's error text says.
 */
export function rateLimitHit(lines) {
  for (const o of lines) {
    if (o.type === 'assistant' && o.is_api_error_message && isRateLimitError(o)) {
      return o.api_error_params?.plan_limit_line ?? o.message?.content?.find?.((c) => c.type === 'text')?.text ?? 'rate limit';
    }
    if (o.type === 'result' && o.is_error && isRateLimitError(o)) return typeof o.result === 'string' && o.result ? o.result : 'rate limit';
  }
  return null;
}

/** A human-readable warning when any window is at or above `threshold`, else null. Never throws, never blocks. */
export function utilizationWarning(status, threshold = 0.8) {
  const high = Object.entries(status ?? {}).filter(([, s]) => s.utilization >= threshold);
  if (!high.length) return null;
  return `warning: subscription utilization is high (${high.map(([w, s]) => `${w} ${Math.round(s.utilization * 100)}%`).join(', ')}); a long eval run may hit the rate limit (rate-limited runs stop the runner)`;
}
