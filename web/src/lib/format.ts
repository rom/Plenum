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

export function formatDateTime(ms: number, lang = 'en'): string {
  if (!ms) return '–';
  return new Intl.DateTimeFormat(locale(lang), { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(ms));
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

/** Seconds remaining until deadline, corrected for server clock skew. */
export function remainingSeconds(deadline: number, serverTime: number, clientAtServerTime: number, nowClient: number): number {
  const skew = serverTime - clientAtServerTime;
  const ms = deadline - (nowClient + skew);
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
