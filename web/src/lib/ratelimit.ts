// Rate-limit status in the admin overview (GET /api/v1/admin/overview,
// field rate_limits).

export interface RateLimitStatus {
  mode: 'off' | 'per_node' | 'shared';
  reachable?: boolean;
  fallback?: boolean;
  requests?: number;
  errors?: number;
  fallbacks?: number;
  last_error?: string;
  last_error_at?: string;
}

/**
 * What the card says:
 * - off: rate limiting is turned off
 * - per_node: every node keeps its own limits (no shared limiter configured)
 * - shared: limits shared through Redis, which answers
 * - unreachable: shared, Redis does not answer now, but no limit check has failed yet
 * - fallback: Redis failed, nodes use their own limits
 * - recovering: on fallback, but Redis answers again; shared limits resume with the next check
 */
export type RateLimitState = 'off' | 'per_node' | 'shared' | 'unreachable' | 'fallback' | 'recovering';

export function rateLimitState(s: RateLimitStatus | null | undefined): RateLimitState {
  if (!s || s.mode === 'per_node') return 'per_node';
  if (s.mode === 'off') return 'off';
  if (s.fallback) return s.reachable ? 'recovering' : 'fallback';
  return s.reachable === false ? 'unreachable' : 'shared';
}

/** Whether the state needs an administrator's attention. */
export function rateLimitWarns(state: RateLimitState): boolean {
  return state === 'unreachable' || state === 'fallback' || state === 'recovering';
}

/** The i18n key of the state's short label ("Shared", "Per-node fallback"…). */
export function rateLimitLabelKey(state: RateLimitState): string {
  return 'admin.rateLimits.' + state;
}

/** The i18n key of the state's one-line explanation. */
export function rateLimitDetailKey(state: RateLimitState): string {
  return 'admin.rateLimits.' + state + 'Detail';
}

/** The last error's time in milliseconds, or 0 when there is none or it does not parse. */
export function lastErrorTime(s: RateLimitStatus | null | undefined): number {
  const ms = s?.last_error_at ? Date.parse(s.last_error_at) : NaN;
  return Number.isFinite(ms) ? ms : 0;
}
