import { describe, expect, it } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { charCount, clamp, formatDate, formatDateTime, formatNumber, formatPercent, formatTime, initials, locale, relativeTime, remainingSeconds, truncate } from '../src/lib/format';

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
  // English is en-GB: a 24-hour clock and day before month, not the US format.
  it('formats times and dates with the conventions of the language', () => {
    const at = new Date(2026, 11, 4, 8, 24).getTime();
    const pm = new Date(2026, 11, 4, 20, 24).getTime();
    expect(formatTime(at, 'en')).toBe('08:24');
    expect(formatTime(pm, 'en')).toBe('20:24');
    expect(formatTime(pm, 'en')).not.toMatch(/AM|PM/i);
    expect(formatTime(pm, 'sv')).toBe('20:24');
    expect(formatTime(pm, 'fi')).toBe('20.24');
    expect(formatTime(0)).toBe('–');
    expect(formatDate(at, 'en')).toBe('4 Dec 2026');
    expect(formatDate(at, 'sv')).toBe('4 dec. 2026');
    expect(formatDate(0)).toBe('–');
    expect(formatDateTime(pm, 'en')).toBe('4 Dec 2026, 20:24');
    expect(formatDateTime(pm, 'en', 'short')).toBe('04/12/2026, 20:24');
  });
  // Regression: dates and times go through these helpers, never through
  // Intl.DateTimeFormat(lang) (plain "en" is US English) or the browser's
  // own locale (toLocale…String()).
  it('no component formats dates or times by itself', () => {
    const src = join(__dirname, '../src');
    const files: string[] = [];
    const walk = (d: string) => {
      for (const n of readdirSync(d)) {
        const p = join(d, n);
        if (statSync(p).isDirectory()) walk(p);
        else if (/\.(ts|svelte)$/.test(n)) files.push(p);
      }
    };
    walk(src);
    const bad = files.filter((f) => {
      const code = readFileSync(f, 'utf8');
      return /toLocale(Date|Time)?String\(|Intl\.DateTimeFormat\((lang|alang|ta|lng)\b|(dateStyle|timeStyle)/.test(code) && !f.endsWith(join('lib', 'format.ts')) && !f.endsWith(join('lib', 'schedule.ts')) && !f.endsWith(join('lib', 'qa.ts'));
    });
    expect(bad.map((f) => f.slice(src.length + 1))).toEqual([]);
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
    // a clock reading from just before the frame arrived adds no time
    expect(remainingSeconds(20_000, 10_000, 10_000, 9_999)).toBe(10);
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
