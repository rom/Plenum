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

/** The value (or range) of a distribution bin: "3" or "1.5–2.25". */
export function binLabel(b: SpreadBin, lang = 'en'): string {
  return b.to === b.from ? fig(b.from, lang) : `${fig(b.from, lang)}–${fig(b.to, lang)}`;
}

/** How many gave each value of an item: "1: 3 · 2: 5 · 4: 1"; values nobody gave are left out ("–" for none). */
export function binsText(bins: SpreadBin[] | undefined, lang = 'en'): string {
  const parts = (bins ?? []).filter((b) => b.count > 0).map((b) => `${binLabel(b, lang)}: ${formatNumber(b.count, lang, 0)}`);
  return parts.length ? parts.join(' · ') : '–';
}

/** Font size (in viewBox units) of the count over a bin of width w, so that the number fits. */
export function binFont(count: number, w: number): number {
  const digits = String(Math.max(0, Math.round(count))).length;
  return Math.max(4, Math.min(10, (w - 1) / (digits * 0.6)));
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

// ------------------------------------------------- raw observations (charts)
// Mirrors of internal/spread's Quantile, Summarize and Distribution, used by
// the histogram and box plot content-slide charts, which carry raw
// observations instead of answers.

const finite = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);
const round2 = (v: number) => Math.round(v * 100) / 100;

/** Quantile q (0–1) of sorted values with linear interpolation. */
export function quantile(sorted: number[], q: number): number {
  if (sorted.length === 0) return 0;
  const p = Math.min(1, Math.max(0, q)) * (sorted.length - 1);
  const lo = Math.floor(p);
  const hi = Math.min(lo + 1, sorted.length - 1);
  return sorted[lo] + (sorted[hi] - sorted[lo]) * (p - lo);
}

/** Five-number summary, mean and sample SD (n ≥ 2) rounded to two decimals; null for no values. */
export function summarize(values: number[]): SpreadSummary | null {
  const vs = values.filter(finite).sort((a, b) => a - b);
  const n = vs.length;
  if (n === 0) return null;
  const mean = vs.reduce((a, b) => a + b, 0) / n;
  const out: SpreadSummary = {
    n,
    min: round2(vs[0]),
    q1: round2(quantile(vs, 0.25)),
    median: round2(quantile(vs, 0.5)),
    q3: round2(quantile(vs, 0.75)),
    max: round2(vs[n - 1]),
    mean: round2(mean),
  };
  if (n >= 2) out.sd = round2(Math.sqrt(vs.reduce((a, v) => a + (v - mean) ** 2, 0) / (n - 1)));
  return out;
}

/** Smallest and largest finite value ([0, 0] for none). */
export function range(values: number[]): [number, number] {
  const vs = values.filter(finite);
  return vs.length ? [Math.min(...vs), Math.max(...vs)] : [0, 0];
}

/** Most bins of one whole number each; above that, ten equal bins. */
export const maxBins = 21;
const equalBins = 10;

/**
 * Counts values in bins over lo–hi: one bin per whole number when every
 * value and both ends are whole and there are at most 21 of them,
 * otherwise ten bins of equal width (the last one closed).
 */
export function distribution(values: number[], lo: number, hi: number): SpreadBin[] {
  if (hi < lo) [lo, hi] = [hi, lo];
  const whole = Number.isInteger(lo) && Number.isInteger(hi) && hi - lo + 1 <= maxBins && values.every((v) => !finite(v) || Number.isInteger(v));
  const bins: SpreadBin[] = [];
  if (whole) for (let x = lo; x <= hi; x++) bins.push({ from: x, to: x, count: 0 });
  else if (hi === lo) bins.push({ from: lo, to: hi, count: 0 });
  else {
    const w = (hi - lo) / equalBins;
    for (let i = 0; i < equalBins; i++) bins.push({ from: round2(lo + i * w), to: round2(lo + (i + 1) * w), count: 0 });
    bins[equalBins - 1].to = round2(hi);
  }
  for (const v of values) {
    if (!finite(v)) continue;
    const i = whole ? v - lo : hi === lo ? 0 : Math.floor(((v - lo) / (hi - lo)) * equalBins);
    bins[Math.min(Math.max(i, 0), bins.length - 1)].count++;
  }
  return bins;
}
