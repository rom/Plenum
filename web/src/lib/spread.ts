// The spread of the answers to a question (see internal/spread): the
// five-number summary, mean and standard deviation of numeric answers per
// statement, option, ranking item or matrix axis, with a small
// distribution; for choice questions the share of each option with its
// 95 % confidence interval and an agreement index. Small groups come
// suppressed from the server. These helpers lay out the charts and their
// text equivalents and are kept free of the DOM so they can be tested.

import { formatNumber } from './format';
import { store } from './storage';

export interface SpreadSummary {
  n: number;
  min: number;
  q1: number;
  median: number;
  q3: number;
  max: number;
  mean: number;
  sd?: number;
}

export interface SpreadBin {
  from: number;
  to: number;
  count: number;
}

export interface SpreadItem {
  id: string;
  label: string;
  axis?: 'x' | 'y';
  suppressed?: boolean;
  stats?: SpreadSummary;
  bins?: SpreadBin[];
  consensus?: number;
  count?: number;
  share?: number;
  low?: number;
  high?: number;
}

export interface Spread {
  kind: 'numeric' | 'choice';
  n: number;
  min_group: number;
  suppressed?: boolean;
  lo: number;
  hi: number;
  lower?: boolean;
  agreement?: number;
  items: SpreadItem[];
}

/** Whether a spread has figures worth showing (answers, not suppressed). */
export function hasFigures(s: Spread | undefined | null): s is Spread {
  return !!s && s.n > 0 && !s.suppressed && s.items.some((i) => i.stats || i.share !== undefined);
}

/** Position of v on lo–hi from 0 to 1 (clamped; 0.5 for an empty range). */
export function pos(v: number, lo: number, hi: number): number {
  if (!Number.isFinite(v) || !Number.isFinite(lo) || !Number.isFinite(hi)) return 0;
  if (hi <= lo) return 0.5;
  return Math.min(1, Math.max(0, (v - lo) / (hi - lo)));
}

/** The x positions (0–width) of a box plot's marks. */
export interface BoxMarks {
  min: number;
  q1: number;
  median: number;
  q3: number;
  max: number;
  mean: number;
}

export function boxMarks(s: SpreadSummary, lo: number, hi: number, width: number): BoxMarks {
  const x = (v: number) => Math.round(pos(v, lo, hi) * width * 10) / 10;
  return { min: x(s.min), q1: x(s.q1), median: x(s.median), q3: x(s.q3), max: x(s.max), mean: x(s.mean) };
}

/** Bar heights (0–1) of a distribution relative to its tallest bin. */
export function binHeights(bins: SpreadBin[] | undefined): number[] {
  if (!bins?.length) return [];
  const top = Math.max(...bins.map((b) => b.count), 0);
  return bins.map((b) => (top > 0 ? b.count / top : 0));
}

/** The label of an item, with the axis name of matrix items. */
export function itemLabel(it: SpreadItem, axes: { x: string; y: string }, fallback = ''): string {
  const base = it.label || fallback;
  if (it.axis === 'x') return `${base} (${axes.x})`;
  if (it.axis === 'y') return `${base} (${axes.y})`;
  return base;
}

/** Ticks of an axis lo–hi: both ends and the middle. */
export function axisTicks(lo: number, hi: number): number[] {
  if (!(hi > lo)) return [lo];
  return [lo, Math.round(((lo + hi) / 2) * 100) / 100, hi];
}

/** A number of the spread for display ("–" when missing). */
export function fig(v: number | undefined | null, lang = 'en'): string {
  return v === undefined || v === null || !Number.isFinite(v) ? '–' : formatNumber(v, lang, 2);
}

/** The cells of a numeric item's table row: n, min, Q1, median, Q3, max, mean, SD. */
export function numericCells(it: SpreadItem, lang = 'en'): string[] {
  const s = it.stats;
  if (!s) return ['–', '–', '–', '–', '–', '–', '–', '–'];
  return [String(s.n), fig(s.min, lang), fig(s.q1, lang), fig(s.median, lang), fig(s.q3, lang), fig(s.max, lang), fig(s.mean, lang), fig(s.sd, lang)];
}

/** The interval text of a choice item: "75 % (51–90 %)". */
export function intervalText(it: SpreadItem, lang = 'en'): string {
  if (it.share === undefined) return '–';
  const p = lang === 'en' ? '%' : ' %';
  return `${formatNumber(it.share, lang, 1)}${p} (${formatNumber(it.low ?? 0, lang, 1)}–${formatNumber(it.high ?? 0, lang, 1)}${p})`;
}

// The console's "Show spread" choice is remembered per browser.
const PREF = 'spread:console';

export function consoleSpread(): boolean {
  return store.get(PREF) === '1';
}

export function setConsoleSpread(on: boolean): void {
  if (on) store.set(PREF, '1');
  else store.remove(PREF);
}

/** Query string of a results export with or without the spread. */
export function exportQuery(on: boolean): string {
  return on ? '?spread=1' : '';
}
