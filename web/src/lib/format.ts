// Formatting helpers that respect the active locale.

export function clamp(v: number, lo: number, hi: number): number {
  if (Number.isNaN(v)) return lo;
  return Math.min(hi, Math.max(lo, v));
}

const localeMap: Record<string, string> = { en: 'en-GB', sv: 'sv-SE', nb: 'nb-NO', da: 'da-DK', fi: 'fi-FI' };

export function locale(lang: string): string {
  return localeMap[lang] ?? 'en-GB';
}

export function formatNumber(n: number, lang = 'en', digits = 0): string {
  if (!Number.isFinite(n)) return '–';
  return new Intl.NumberFormat(locale(lang), { maximumFractionDigits: digits, minimumFractionDigits: 0 }).format(n);
}

export function formatPercent(p: number, lang = 'en'): string {
  if (!Number.isFinite(p)) return '–';
  const n = formatNumber(clamp(p, 0, 1000), lang, p > 0 && p < 1 ? 1 : 0);
  return n + (lang === 'en' ? '%' : '\u00a0%');
}

// Dates and times follow the interface language (or, on audience screens,
// the audience language) with its country's conventions — English is
// en-GB ("14:05", "4 Dec 2026") — never the browser's own locale. Use these
// instead of Intl.DateTimeFormat(lang) or toLocale…String().

/** Date and time ("4 Dec 2026, 14:05"); dateStyle 'short' gives "04/12/2026, 14:05". */
export function formatDateTime(ms: number, lang = 'en', dateStyle: 'medium' | 'short' = 'medium'): string {
  if (!ms) return '–';
  return new Intl.DateTimeFormat(locale(lang), { dateStyle, timeStyle: 'short' }).format(new Date(ms));
}

/** Time of day ("14:05"). */
export function formatTime(ms: number, lang = 'en'): string {
  if (!ms) return '–';
  return new Intl.DateTimeFormat(locale(lang), { timeStyle: 'short' }).format(new Date(ms));
}

/** Date ("4 Dec 2026"). */
export function formatDate(ms: number, lang = 'en'): string {
  if (!ms) return '–';
  return new Intl.DateTimeFormat(locale(lang), { dateStyle: 'medium' }).format(new Date(ms));
}

/** Relative time ("3 minutes ago") using Intl.RelativeTimeFormat. */
export function relativeTime(ms: number, now: number, lang = 'en'): string {
  if (!ms) return '–';
  const diff = Math.round((ms - now) / 1000);
  const abs = Math.abs(diff);
  const rtf = new Intl.RelativeTimeFormat(locale(lang), { numeric: 'auto' });
  if (abs < 45) return rtf.format(Math.round(diff), 'second');
  if (abs < 45 * 60) return rtf.format(Math.round(diff / 60), 'minute');
  if (abs < 22 * 3600) return rtf.format(Math.round(diff / 3600), 'hour');
  return rtf.format(Math.round(diff / 86400), 'day');
}

/**
 * Seconds remaining until deadline, corrected for server clock skew. A clock
 * reading taken before the server time arrived counts as the arrival time.
 */
export function remainingSeconds(deadline: number, serverTime: number, clientAtServerTime: number, nowClient: number): number {
  const skew = serverTime - clientAtServerTime;
  const ms = deadline - (Math.max(nowClient, clientAtServerTime) + skew);
  return Math.max(0, Math.ceil(ms / 1000));
}

/** Truncates to max user-perceived characters, adding an ellipsis. */
export function truncate(s: string, max: number): string {
  if (max <= 0) return '';
  const chars = Array.from(s ?? '');
  if (chars.length <= max) return s ?? '';
  return chars.slice(0, Math.max(0, max - 1)).join('').trimEnd() + '…';
}

/** Counts user-perceived characters (code points). */
export function charCount(s: string): number {
  return Array.from(s ?? '').length;
}

export function initials(name: string): string {
  const parts = (name ?? '').trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return '?';
  return parts
    .slice(0, 2)
    .map((p) => Array.from(p)[0].toUpperCase())
    .join('');
}
