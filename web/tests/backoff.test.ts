import { describe, expect, it, vi } from 'vitest';
import { backoffDelay, retryAfterMs, sleep } from '../src/lib/backoff';

describe('backoff', () => {
  it('grows exponentially up to the cap', () => {
    const one = () => 1;
    expect(backoffDelay(0, { base: 500, max: 15000 }, one)).toBe(500);
    expect(backoffDelay(3, { base: 500, max: 15000 }, one)).toBe(4000);
    expect(backoffDelay(100, { base: 500, max: 15000 }, one)).toBe(15000);
  });
  it('applies jitter with a floor of base/2', () => {
    expect(backoffDelay(5, undefined, () => 0)).toBe(250);
    expect(backoffDelay(5, undefined, () => 0.5)).toBe(7500);
  });
  it('is robust to bad inputs', () => {
    expect(backoffDelay(-3, undefined, () => 1)).toBe(500);
    expect(backoffDelay(NaN, undefined, () => 1)).toBe(500);
    expect(backoffDelay(2, undefined, () => NaN)).toBe(1000);
    expect(backoffDelay(2, undefined, () => 7)).toBe(2000);
  });
  it('is deterministic for the same random source', () => {
    const r = () => 0.3;
    expect(backoffDelay(4, undefined, r)).toBe(backoffDelay(4, undefined, r));
  });
  it('parses Retry-After', () => {
    expect(retryAfterMs(null)).toBeNull();
    expect(retryAfterMs('3')).toBe(3000);
    expect(retryAfterMs(' 9999 ')).toBe(120000);
    expect(retryAfterMs('garbage')).toBeNull();
    const now = Date.parse('2026-01-01T00:00:00Z');
    expect(retryAfterMs('Thu, 01 Jan 2026 00:00:05 GMT', now)).toBe(5000);
    expect(retryAfterMs('Wed, 31 Dec 2025 00:00:05 GMT', now)).toBe(0);
  });
  it('sleep resolves', async () => {
    vi.useFakeTimers();
    const p = sleep(100);
    vi.advanceTimersByTime(100);
    await expect(p).resolves.toBeUndefined();
    vi.useRealTimers();
  });
});
