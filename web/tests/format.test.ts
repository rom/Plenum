import { describe, expect, it } from 'vitest';
import { charCount, clamp, formatDateTime, formatNumber, formatPercent, initials, locale, relativeTime, remainingSeconds, truncate } from '../src/lib/format';

describe('format', () => {
  it('clamps including NaN', () => {
    expect(clamp(5, 0, 3)).toBe(3);
    expect(clamp(-1, 0, 3)).toBe(0);
    expect(clamp(NaN, 1, 3)).toBe(1);
  });
  it('maps locales', () => {
    expect(locale('sv')).toBe('sv-SE');
    expect(locale('xx')).toBe('en-GB');
  });
  it('formats numbers per locale', () => {
    expect(formatNumber(1234.5, 'en', 1)).toBe('1,234.5');
    expect(formatNumber(1234.5, 'sv', 1).replace(/\s/g, ' ')).toBe('1 234,5');
    expect(formatNumber(Infinity)).toBe('–');
    expect(formatNumber(NaN)).toBe('–');
  });
  it('formats percentages', () => {
    expect(formatPercent(42)).toBe('42%');
    expect(formatPercent(42, 'fi')).toBe('42 %');
    expect(formatPercent(0.5)).toBe('0.5%');
    expect(formatPercent(NaN)).toBe('–');
    expect(formatPercent(-5)).toBe('0%');
  });
  it('formats dates', () => {
    expect(formatDateTime(0)).toBe('–');
    expect(formatDateTime(Date.UTC(2026, 0, 2, 3, 4))).toMatch(/2026/);
  });
  it('relative time ranges', () => {
    const now = 1_000_000_000_000;
    expect(relativeTime(0, now)).toBe('–');
    expect(relativeTime(now - 10_000, now)).toMatch(/second|now/);
    expect(relativeTime(now - 5 * 60_000, now)).toMatch(/5 minutes ago/);
    expect(relativeTime(now - 3 * 3600_000, now)).toMatch(/3 hours ago/);
    expect(relativeTime(now - 3 * 86400_000, now)).toMatch(/3 days ago/);
    expect(relativeTime(now + 3 * 86400_000, now, 'sv')).toMatch(/3 dagar/);
  });
  it('countdown is clamped and skew-corrected', () => {
    // server is 2 s ahead of the client
    expect(remainingSeconds(20_000, 10_000, 8_000, 8_000)).toBe(10);
    expect(remainingSeconds(20_000, 10_000, 8_000, 19_000)).toBe(0);
    expect(remainingSeconds(20_000, 10_000, 10_000, 10_500)).toBe(10);
  });
  it('truncates by code points (encoding)', () => {
    expect(truncate('hello', 10)).toBe('hello');
    expect(truncate('hello world', 6)).toBe('hello…');
    expect(truncate('👍👍👍👍', 3)).toBe('👍👍…');
    expect(truncate('abc', 0)).toBe('');
    expect(truncate(undefined as unknown as string, 3)).toBe('');
    expect(charCount('åäö👍')).toBe(4);
    expect(charCount(undefined as unknown as string)).toBe(0);
  });
  it('initials handle whitespace and empties', () => {
    expect(initials('  ada   lovelace ')).toBe('AL');
    expect(initials('')).toBe('?');
    expect(initials('örjan')).toBe('Ö');
    expect(initials(undefined as unknown as string)).toBe('?');
  });
});
