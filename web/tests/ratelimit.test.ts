import { describe, expect, it } from 'vitest';
import en from '../src/i18n/en.json';
import { lastErrorTime, rateLimitDetailKey, rateLimitLabelKey, rateLimitState, rateLimitWarns, type RateLimitState } from '../src/lib/ratelimit';
import { translate } from '../src/lib/i18n';

describe('rateLimitState', () => {
  it('per-node and off come straight from the mode', () => {
    expect(rateLimitState({ mode: 'off' })).toBe('off');
    expect(rateLimitState({ mode: 'per_node' })).toBe('per_node');
    // Older servers send no rate_limits: nothing shared to report.
    expect(rateLimitState(undefined)).toBe('per_node');
    expect(rateLimitState(null)).toBe('per_node');
  });
  it('shared: healthy, unreachable, fallback and recovering', () => {
    expect(rateLimitState({ mode: 'shared', reachable: true, fallback: false })).toBe('shared');
    expect(rateLimitState({ mode: 'shared', reachable: false, fallback: false })).toBe('unreachable');
    expect(rateLimitState({ mode: 'shared', reachable: false, fallback: true })).toBe('fallback');
    expect(rateLimitState({ mode: 'shared', reachable: true, fallback: true })).toBe('recovering');
  });
  it('only problems warn', () => {
    expect(['off', 'per_node', 'shared'].map((s) => rateLimitWarns(s as RateLimitState))).toEqual([false, false, false]);
    expect(['unreachable', 'fallback', 'recovering'].map((s) => rateLimitWarns(s as RateLimitState))).toEqual([true, true, true]);
  });
});

describe('rate-limit texts', () => {
  it('every state has a label and an explanation', () => {
    const dict = en as Record<string, string>;
    for (const s of ['off', 'per_node', 'shared', 'unreachable', 'fallback', 'recovering'] as RateLimitState[]) {
      expect(dict[rateLimitLabelKey(s)], s).toBeTruthy();
      expect(dict[rateLimitDetailKey(s)], s).toBeTruthy();
    }
    expect(translate({ en }, 'en', 'admin.rateLimits.counts', { requests: '1,200', errors: '3', fallbacks: '7' })).toBe('1,200 checks · 3 errors · 7 decided per node');
  });
});

describe('lastErrorTime', () => {
  it('parses the time or returns 0', () => {
    expect(lastErrorTime({ mode: 'shared', last_error_at: '2026-12-04T10:00:00Z' })).toBe(Date.UTC(2026, 11, 4, 10));
    expect(lastErrorTime({ mode: 'shared', last_error_at: 'nonsense' })).toBe(0);
    expect(lastErrorTime({ mode: 'shared' })).toBe(0);
    expect(lastErrorTime(undefined)).toBe(0);
  });
});
