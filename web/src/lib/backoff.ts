// Exponential backoff with "full jitter" (AWS architecture blog): spreads
// reconnects of thousands of phones after a Wi-Fi blip so they do not all hit
// the server in the same instant.

export interface BackoffOptions {
  base: number; // ms
  max: number; // ms
}

export const defaultBackoff: BackoffOptions = { base: 500, max: 15000 };

export function backoffDelay(attempt: number, opts: BackoffOptions = defaultBackoff, rand: () => number = Math.random): number {
  const a = Math.max(0, Math.floor(Number.isFinite(attempt) ? attempt : 0));
  const cap = Math.min(opts.max, opts.base * 2 ** Math.min(a, 30));
  const r = rand();
  const jitter = Number.isFinite(r) ? Math.min(1, Math.max(0, r)) : 0.5;
  return Math.max(opts.base / 2, Math.round(cap * jitter));
}

/** Parses a Retry-After header (seconds or HTTP date) into ms. */
export function retryAfterMs(header: string | null | undefined, now = Date.now()): number | null {
  if (!header) return null;
  const v = header.trim();
  if (/^\d+$/.test(v)) return Math.min(120_000, parseInt(v, 10) * 1000);
  const t = Date.parse(v);
  if (Number.isNaN(t)) return null;
  return Math.max(0, Math.min(120_000, t - now));
}

export const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));
