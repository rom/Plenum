// Pure maths and helpers for presenter-authored data charts on content
// slides: nice axis ticks, scales, stacking, waterfall and funnel steps,
// radar geometry, value formatting, CSV/TSV paste parsing, sample data and
// client-side validation that mirrors internal/model/datachart.go.
import type { ChartSeries, DataChart } from './types';
import { locale } from './format';

export type DataChartType =
  | 'bar'
  | 'column'
  | 'grouped_column'
  | 'stacked_column'
  | 'stacked_bar'
  | 'line'
  | 'area'
  | 'stacked_area'
  | 'pie'
  | 'donut'
  | 'scatter'
  | 'radar'
  | 'funnel'
  | 'gauge'
  | 'waterfall'
  | 'table';

export const dataChartTypes: DataChartType[] = [
  'column',
  'bar',
  'grouped_column',
  'stacked_column',
  'stacked_bar',
  'line',
  'area',
  'stacked_area',
  'pie',
  'donut',
  'scatter',
  'radar',
  'funnel',
  'gauge',
  'waterfall',
  'table',
];

/** Server-side limits (keep in sync with internal/model/datachart.go). */
export const chartLimits = { labels: 50, series: 8, labelRunes: 80, titleRunes: 200, unitRunes: 16, value: 1e15 } as const;

const single = new Set<string>(['bar', 'column', 'pie', 'donut', 'funnel', 'waterfall', 'gauge']);

/** Whether a chart type draws every series (false: only the first). */
export function usesAllSeries(type: string): boolean {
  return !single.has(type);
}

/** Series actually drawn for a chart. */
export function drawnSeries(c: DataChart): ChartSeries[] {
  return usesAllSeries(c.type) ? c.series : c.series.slice(0, 1);
}

const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0);

// ---------------------------------------------------------------- axes

/** The "nice" step (1, 2, 2.5 or 5 × 10^k) nearest to raw. */
export function niceStep(raw: number): number {
  if (!(raw > 0) || !Number.isFinite(raw)) return 1;
  const exp = Math.floor(Math.log10(raw));
  const base = 10 ** exp;
  const f = raw / base;
  const m = f < 1.5 ? 1 : f < 2.25 ? 2 : f < 3.5 ? 2.5 : f < 7.5 ? 5 : 10;
  return m * base;
}

export interface Ticks {
  min: number;
  max: number;
  step: number;
  ticks: number[];
}

function decimals(step: number): number {
  if (step >= 1) return Number.isInteger(step) ? 0 : 1;
  return Math.min(20, Math.ceil(-Math.log10(step)) + 1);
}

/**
 * Axis ticks covering [lo, hi] with about `count` intervals on nice
 * numbers. A zero-width range is widened so there is always an axis.
 */
export function niceTicks(lo: number, hi: number, count = 5): Ticks {
  let a = Number.isFinite(lo) ? lo : 0;
  let b = Number.isFinite(hi) ? hi : 0;
  if (a > b) [a, b] = [b, a];
  if (a === b) {
    if (a > 0) a = 0;
    else if (a < 0) b = 0;
    else b = 1;
  }
  const step = niceStep((b - a) / Math.max(1, count));
  const dp = decimals(step);
  const round = (v: number) => Number(v.toFixed(dp));
  const min = round(Math.floor(a / step + 1e-9) * step);
  const max = round(Math.ceil(b / step - 1e-9) * step);
  const ticks: number[] = [];
  const n = Math.round((max - min) / step);
  for (let i = 0; i <= n; i++) ticks.push(round(min + i * step));
  return { min, max, step, ticks };
}

/** Linear scale from a domain to a range; a zero-width domain maps to r0. */
export function scaleLinear(d0: number, d1: number, r0: number, r1: number): (v: number) => number {
  const span = d1 - d0;
  if (!(Math.abs(span) > 0)) return () => r0;
  return (v: number) => r0 + ((num(v) - d0) / span) * (r1 - r0);
}

export interface Band {
  y0: number;
  y1: number;
}

/**
 * Stacks series: positive values grow up from zero, negative values grow
 * down from zero, each independently per label. Returns [series][label].
 */
export function stack(series: number[][]): Band[][] {
  const n = Math.max(0, ...series.map((s) => s.length));
  const pos = new Array<number>(n).fill(0);
  const neg = new Array<number>(n).fill(0);
  return series.map((s) =>
    Array.from({ length: n }, (_, i) => {
      const v = num(s[i]);
      if (v >= 0) {
        const b = { y0: pos[i], y1: pos[i] + v };
        pos[i] += v;
        return b;
      }
      const b = { y0: neg[i], y1: neg[i] + v };
      neg[i] += v;
      return b;
    }),
  );
}

export type StepKind = 'start' | 'up' | 'down' | 'total';
export interface WaterfallStep {
  start: number;
  end: number;
  value: number;
  kind: StepKind;
}

/** Waterfall bars: the first value is the start, the rest are changes, then a total. */
export function waterfall(values: number[]): WaterfallStep[] {
  if (values.length === 0) return [];
  const out: WaterfallStep[] = [];
  let acc = 0;
  values.forEach((raw, i) => {
    const v = num(raw);
    if (i === 0) {
      out.push({ start: 0, end: v, value: v, kind: 'start' });
      acc = v;
      return;
    }
    out.push({ start: acc, end: acc + v, value: v, kind: v < 0 ? 'down' : 'up' });
    acc += v;
  });
  out.push({ start: 0, end: acc, value: acc, kind: 'total' });
  return out;
}

export interface FunnelStage {
  value: number;
  /** Width relative to the largest stage, 0..1. */
  width: number;
  /** Share of the first stage, 0..∞ (1 = 100%). */
  ofFirst: number;
}

export function funnel(values: number[]): FunnelStage[] {
  const clean = values.map((v) => Math.max(0, num(v)));
  const max = Math.max(0, ...clean);
  const first = clean[0] ?? 0;
  return clean.map((v) => ({ value: v, width: max > 0 ? v / max : 0, ofFirst: first > 0 ? v / first : 0 }));
}

/** Point on a radar chart: axis i of n (0 at 12 o'clock, clockwise), frac 0..1 of radius. */
export function radarPoint(cx: number, cy: number, r: number, i: number, n: number, frac: number): [number, number] {
  const a = n > 0 ? (i / n) * Math.PI * 2 : 0;
  const f = Math.max(0, num(frac));
  return [cx + r * f * Math.sin(a), cy - r * f * Math.cos(a)];
}

/** Share of a gauge ring filled, 0..1. */
export function gaugeFraction(value: number, min: number, max: number): number {
  if (!(max > min)) return 0;
  return Math.min(1, Math.max(0, (num(value) - min) / (max - min)));
}

/** Data extent [lo, hi] that the value axis must cover for a chart. */
export function valueExtent(c: DataChart): [number, number] {
  let vals: number[];
  switch (c.type) {
    case 'stacked_column':
    case 'stacked_bar':
    case 'stacked_area':
      vals = stack(c.series.map((s) => s.values)).flat().flatMap((b) => [b.y0, b.y1]);
      break;
    case 'waterfall':
      vals = waterfall(c.series[0]?.values ?? []).flatMap((s) => [s.start, s.end]);
      break;
    case 'scatter':
      vals = c.series.slice(1).flatMap((s) => s.values);
      break;
    default:
      vals = drawnSeries(c).flatMap((s) => s.values);
  }
  vals = vals.map(num);
  if (vals.length === 0) vals = [0];
  let lo = Math.min(...vals);
  let hi = Math.max(...vals);
  // Bars and areas are measured from zero; lines and scatter show the trend.
  // Lines and scatter points get 5% headroom so marks never sit on the frame.
  if (c.type !== 'line' && c.type !== 'scatter') {
    lo = Math.min(0, lo);
    hi = Math.max(0, hi);
  } else {
    // Headroom never crosses zero (all-positive data keeps a 0 floor at most).
    const pad = (hi - lo) * 0.05;
    lo = lo >= 0 ? Math.max(0, lo - pad) : lo - pad;
    hi = hi <= 0 ? Math.min(0, hi + pad) : hi + pad;
  }
  return [lo, hi];
}

/** Value axis for a chart, honouring y_min / y_max overrides exactly. */
export function valueAxis(c: DataChart, count = 5): Ticks {
  const [lo, hi] = valueExtent(c);
  const a = c.y_min ?? lo;
  const b = c.y_max ?? hi;
  const t = niceTicks(Math.min(a, b), Math.max(a, b), count);
  const min = c.y_min ?? t.min;
  const max = c.y_max !== undefined && c.y_max > min ? c.y_max : t.max > min ? t.max : min + t.step;
  const ticks = t.ticks.filter((v) => v >= min - 1e-9 && v <= max + 1e-9);
  return { min, max, step: t.step, ticks };
}

/** X axis for a scatter chart (first series). */
export function scatterXAxis(c: DataChart, count = 5): Ticks {
  const xs = (c.series[0]?.values ?? []).map(num);
  if (xs.length === 0) return niceTicks(0, 1, count);
  return niceTicks(Math.min(...xs), Math.max(...xs), count);
}

// ---------------------------------------------------------------- geometry

const r2 = (n: number) => Math.round(n * 100) / 100;

/** SVG polyline path through points. */
export function linePath(pts: [number, number][]): string {
  return pts.map(([x, y], i) => `${i ? 'L' : 'M'}${r2(x)} ${r2(y)}`).join('');
}

/** Closed area between a top line and a bottom line (same length). */
export function areaPath(top: [number, number][], bottom: [number, number][]): string {
  if (top.length === 0) return '';
  return linePath([...top, ...bottom.slice().reverse()]) + 'Z';
}

/**
 * Marker shapes per series so lines and legends never rely on colour
 * alone: circle, square, triangle, diamond, triangle-down, plus, cross, star.
 */
export function markerPath(shape: number, x: number, y: number, r: number): string {
  const s = ((shape % 8) + 8) % 8;
  const p = (pts: [number, number][]) => linePath(pts.map(([a, b]) => [x + a * r, y + b * r])) + 'Z';
  switch (s) {
    case 0:
      return `M${r2(x - r)} ${r2(y)}a${r2(r)} ${r2(r)} 0 1 0 ${r2(2 * r)} 0a${r2(r)} ${r2(r)} 0 1 0 ${r2(-2 * r)} 0Z`;
    case 1:
      return p([[-0.85, -0.85], [0.85, -0.85], [0.85, 0.85], [-0.85, 0.85]]);
    case 2:
      return p([[0, -1.1], [1, 0.75], [-1, 0.75]]);
    case 3:
      return p([[0, -1.15], [1.15, 0], [0, 1.15], [-1.15, 0]]);
    case 4:
      return p([[-1, -0.75], [1, -0.75], [0, 1.1]]);
    case 5:
      return p([[-0.35, -1], [0.35, -1], [0.35, -0.35], [1, -0.35], [1, 0.35], [0.35, 0.35], [0.35, 1], [-0.35, 1], [-0.35, 0.35], [-1, 0.35], [-1, -0.35], [-0.35, -0.35]]);
    case 6:
      return p([[-1, -0.6], [-0.6, -1], [0, -0.4], [0.6, -1], [1, -0.6], [0.4, 0], [1, 0.6], [0.6, 1], [0, 0.4], [-0.6, 1], [-1, 0.6], [-0.4, 0]]);
    default: {
      const pts: [number, number][] = [];
      for (let k = 0; k < 10; k++) {
        const a = (k / 10) * Math.PI * 2;
        const rr = k % 2 ? 0.45 : 1.1;
        pts.push([rr * Math.sin(a), -rr * Math.cos(a)]);
      }
      return p(pts);
    }
  }
}

// ---------------------------------------------------------------- formatting

const prefixUnits = new Set(['$', '€', '£', '¥', 'US$']);

/** Formats a value with up to 2 decimals (compact for millions+) and the unit. */
export function formatValue(v: number, lang = 'en', unit = '', compact = true): string {
  if (!Number.isFinite(v)) return '–';
  const big = compact && Math.abs(v) >= 1e6;
  const n = new Intl.NumberFormat(locale(lang), {
    maximumFractionDigits: big ? 1 : Math.abs(v) < 10 ? 2 : Math.abs(v) < 1000 ? 1 : 0,
    notation: big ? 'compact' : 'standard',
  }).format(v);
  const u = unit.trim();
  if (!u) return n;
  if (prefixUnits.has(u)) return v < 0 ? '-' + u + n.replace(/^[-\u2212]/, '') : u + n;
  if (u === '%') return n + (lang === 'en' ? '%' : '\u00a0%');
  return n + '\u00a0' + u;
}

// ---------------------------------------------------------------- paste parsing

/**
 * Parses a number typed or pasted from a spreadsheet. Returns null when the
 * text is not a number.
 *
 * Rules (documented in docs/USAGE.md):
 *  - spaces, no-break and thin spaces, apostrophes and underscores are
 *    digit-group separators and are ignored ("1 234,5", "1'000");
 *  - a trailing % or a leading/trailing currency sign is ignored;
 *  - "\u2212" (Unicode minus) and "(123)" (accounting) mean negative;
 *  - when both "." and "," occur, the one that comes last is the decimal
 *    separator and the other groups thousands ("1,234.5", "1.234,5");
 *  - a single "," is a decimal comma ("1,5", "0,125", "12,50") except when
 *    exactly three digits follow and the integer part is 1–3 digits other
 *    than 0, which is read as a thousands separator ("1,500" = 1500);
 *  - several "," or several "." are thousands separators ("1,234,567");
 *  - a single "." is always a decimal point ("1.500" = 1.5).
 */
export function parseNumber(raw: string): number | null {
  let s = String(raw ?? '').trim();
  if (!s) return null;
  let neg = false;
  if (/^\(.*\)$/.test(s)) {
    neg = true;
    s = s.slice(1, -1).trim();
  }
  s = s
    .replace(/[\u2212–]/g, '-')
    // spaces incl. no-break (U+00A0), narrow no-break (U+202F) and thin (U+2009) spaces, apostrophes
    .replace(/[\s\u00a0\u202f\u2009'_’]/g, '')
    .replace(/%$/, '');
  if (s.startsWith('-')) {
    neg = !neg;
    s = s.slice(1);
  } else if (s.startsWith('+')) s = s.slice(1);
  s = s.replace(/^(?:US\$|[$€£¥])|(?:kr|[$€£¥])$/gi, '');
  if (!/^[0-9.,]+(?:[eE][+-]?[0-9]+)?$/.test(s) || !/[0-9]/.test(s)) return null;
  const dots = (s.match(/\./g) ?? []).length;
  const commas = (s.match(/,/g) ?? []).length;
  if (dots && commas) {
    const dec = s.lastIndexOf('.') > s.lastIndexOf(',') ? '.' : ',';
    const grp = dec === '.' ? ',' : '.';
    if ((dec === '.' ? dots : commas) > 1) return null;
    s = s.split(grp).join('').replace(',', '.');
  } else if (commas > 1) {
    s = s.split(',').join('');
  } else if (commas === 1) {
    const [int, frac] = s.split(',');
    const thousands = /^[0-9]{3}$/.test(frac) && /^[1-9][0-9]{0,2}$/.test(int);
    s = thousands ? int + frac : int + '.' + frac;
  } else if (dots > 1) {
    s = s.split('.').join('');
  }
  const v = Number(s);
  if (!Number.isFinite(v)) return null;
  return neg ? -v : v;
}

/** Picks the delimiter of pasted text from its first line: tab, ";" or ",". */
export function detectDelimiter(text: string): string {
  const first = text.split(/\r?\n/, 1)[0] ?? '';
  if (first.includes('\t')) return '\t';
  const semi = (first.match(/;/g) ?? []).length;
  const comma = (first.match(/,/g) ?? []).length;
  return semi > 0 && semi >= comma ? ';' : ',';
}

/** Splits delimited text into rows of cells, honouring "quoted" fields with "" escapes and line breaks. */
export function parseDelimited(text: string, delim = detectDelimiter(text)): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = '';
  let quoted = false;
  let i = 0;
  const src = text.replace(/^\ufeff/, '');
  while (i < src.length) {
    const ch = src[i];
    if (quoted) {
      if (ch === '"') {
        if (src[i + 1] === '"') {
          cell += '"';
          i += 2;
          continue;
        }
        quoted = false;
      } else cell += ch;
      i++;
      continue;
    }
    if (ch === '"' && cell.trim() === '') {
      quoted = true;
      cell = '';
    } else if (ch === delim) {
      row.push(cell);
      cell = '';
    } else if (ch === '\n' || ch === '\r') {
      row.push(cell);
      rows.push(row);
      row = [];
      cell = '';
      if (ch === '\r' && src[i + 1] === '\n') i++;
    } else cell += ch;
    i++;
  }
  if (cell !== '' || row.length > 0) {
    row.push(cell);
    rows.push(row);
  }
  return rows.map((r) => r.map((c) => c.trim())).filter((r) => r.some((c) => c !== ''));
}

export interface PastedTable {
  labels: string[];
  series: ChartSeries[];
  /** Rows or columns beyond the limits were dropped. */
  truncated: boolean;
}

/**
 * Turns pasted spreadsheet cells into chart data. Rows become labels and
 * columns become series. The first column holds the labels when it is not
 * numeric (or there is more than one column); the first row holds series
 * names when its value cells are not numeric. Empty or non-numeric value
 * cells become 0.
 */
export function tableFromPaste(text: string, seriesName: (i: number) => string, rowLabel: (i: number) => string): PastedTable | null {
  const rows = parseDelimited(text);
  if (rows.length === 0) return null;
  const width = Math.max(...rows.map((r) => r.length));
  const isNum = (c: string | undefined) => c !== undefined && c !== '' && parseNumber(c) !== null;
  const labelCol = width > 1 || !rows.every((r) => isNum(r[0]));
  const start = labelCol ? 1 : 0;
  const header = rows.length > 1 && rows[0].slice(start).some((c) => c !== '' && !isNum(c));
  let body = header ? rows.slice(1) : rows;
  let cols = Math.max(1, width - start);
  let truncated = false;
  if (body.length > chartLimits.labels) {
    body = body.slice(0, chartLimits.labels);
    truncated = true;
  }
  if (cols > chartLimits.series) {
    cols = chartLimits.series;
    truncated = true;
  }
  const clip = (s: string) => Array.from(s).slice(0, chartLimits.labelRunes).join('');
  const labels = body.map((r, i) => clip((labelCol ? r[0] : '') || rowLabel(i)));
  const series: ChartSeries[] = Array.from({ length: cols }, (_, k) => ({
    name: clip((header ? rows[0][start + k] : '') || seriesName(k)),
    values: body.map((r) => clampValue(parseNumber(r[start + k] ?? '') ?? 0)),
  }));
  return { labels, series, truncated };
}

/** Keeps a value inside the server's accepted range. */
export function clampValue(v: number): number {
  if (!Number.isFinite(v)) return 0;
  return Math.max(-chartLimits.value, Math.min(chartLimits.value, v)) || 0;
}

/** Cells as tab separated text (for copying the grid back to a spreadsheet). */
export function toTSV(c: DataChart): string {
  const esc = (s: string) => (/[\t\n"]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s);
  const head = ['', ...c.series.map((s) => esc(s.name))].join('\t');
  const body = c.labels.map((l, i) => [esc(l), ...c.series.map((s) => String(s.values[i] ?? 0))].join('\t'));
  return [head, ...body].join('\n');
}

// ---------------------------------------------------------------- editing

type T = (k: string) => string;

/** Sample data so a newly added chart immediately looks like something. */
export function sampleChart(type: DataChartType, t: T): DataChart {
  const q = (n: number) => Array.from({ length: n }, (_, i) => `${t('chart.sample.q')}${i + 1}`);
  switch (type) {
    case 'pie':
    case 'donut':
      return { type, labels: [t('chart.sample.a'), t('chart.sample.b'), t('chart.sample.c'), t('chart.sample.d')], series: [{ name: t('chart.sample.share'), values: [42, 28, 18, 12] }], unit: '%' };
    case 'funnel':
      return { type, labels: [t('chart.sample.visits'), t('chart.sample.signups'), t('chart.sample.trials'), t('chart.sample.customers')], series: [{ name: t('chart.sample.people'), values: [1200, 640, 310, 120] }] };
    case 'gauge':
      return { type, labels: [t('chart.sample.kpi')], series: [{ name: t('chart.sample.kpi'), values: [72] }], unit: '%', y_min: 0, y_max: 100 };
    case 'waterfall':
      return { type, labels: [t('chart.sample.start'), q(1)[0], q(2)[1], q(3)[2], q(4)[3]], series: [{ name: t('chart.sample.change'), values: [100, 30, -20, 45, -15] }] };
    case 'scatter':
      return {
        type,
        labels: ['A', 'B', 'C', 'D', 'E', 'F'],
        series: [
          { name: t('chart.sample.x'), values: [1, 2, 3, 4, 5, 6] },
          { name: t('chart.sample.y'), values: [2.1, 3.9, 6.2, 7.8, 10.1, 12.2] },
        ],
      };
    case 'radar':
      return {
        type,
        labels: [t('chart.sample.speed'), t('chart.sample.quality'), t('chart.sample.cost'), t('chart.sample.support'), t('chart.sample.design')],
        series: [
          { name: t('chart.sample.us'), values: [8, 7, 5, 9, 6] },
          { name: t('chart.sample.them'), values: [6, 8, 7, 5, 7] },
        ],
      };
    case 'bar':
    case 'column':
      return { type, labels: q(4), series: [{ name: t('chart.sample.sales'), values: [12, 19, 15, 24] }] };
    default:
      return {
        type,
        labels: q(4),
        series: [
          { name: t('chart.sample.sales'), values: [12, 19, 15, 24] },
          { name: t('chart.sample.costs'), values: [8, 11, 10, 13] },
        ],
      };
  }
}

/** Switches type, padding the data where the new type needs more. */
export function changeChartType(c: DataChart, type: DataChartType, t: T): DataChart {
  const out: DataChart = JSON.parse(JSON.stringify(c));
  out.type = type;
  if (type === 'radar') while (out.labels.length < 3) addRow(out, `${t('chart.row')} ${out.labels.length + 1}`);
  if (type === 'scatter' && out.series.length < 2) addSeries(out, t('chart.sample.y'));
  return out;
}

export function addRow(c: DataChart, label: string, at = c.labels.length): boolean {
  if (c.labels.length >= chartLimits.labels) return false;
  c.labels.splice(at, 0, label);
  for (const s of c.series) s.values.splice(at, 0, 0);
  return true;
}

export function removeRow(c: DataChart, i: number): boolean {
  if (c.labels.length <= 1 || i < 0 || i >= c.labels.length) return false;
  c.labels.splice(i, 1);
  for (const s of c.series) s.values.splice(i, 1);
  return true;
}

export function addSeries(c: DataChart, name: string): boolean {
  if (c.series.length >= chartLimits.series) return false;
  c.series.push({ name, values: c.labels.map(() => 0) });
  return true;
}

export function removeSeries(c: DataChart, i: number): boolean {
  if (c.series.length <= 1 || i < 0 || i >= c.series.length) return false;
  c.series.splice(i, 1);
  return true;
}

/** i18n keys for problems that would make the server reject the chart. */
export function chartProblems(c: DataChart): string[] {
  const p: string[] = [];
  if (!(dataChartTypes as string[]).includes(c.type)) p.push('chart.problem.type');
  if (c.labels.length === 0 || c.series.length === 0) p.push('chart.problem.empty');
  if (c.labels.some((l) => !l.trim()) || c.series.some((s) => !s.name.trim())) p.push('chart.problem.label');
  if (c.series.some((s) => s.values.length !== c.labels.length || s.values.some((v) => !Number.isFinite(v) || Math.abs(v) > chartLimits.value))) p.push('chart.problem.values');
  if (c.y_min !== undefined && c.y_max !== undefined && c.y_min >= c.y_max) p.push('chart.problem.range');
  const first = c.series[0]?.values ?? [];
  if (['pie', 'donut', 'funnel'].includes(c.type) && (first.some((v) => v < 0) || !(first.reduce((a, b) => a + b, 0) > 0))) p.push('chart.problem.positive');
  if (c.type === 'radar' && c.labels.length < 3) p.push('chart.problem.radar');
  if (c.type === 'scatter' && c.series.length < 2) p.push('chart.problem.scatter');
  return p;
}

// ---------------------------------------------------------------- bar shapes

/**
 * Vertical bar from `base` to `end` (SVG y) with only the data end rounded,
 * so bars stay anchored square on the baseline.
 */
export function columnPath(x: number, width: number, base: number, end: number, radius = 4): string {
  const h = Math.abs(end - base);
  if (!(width > 0) || !(h > 0)) return '';
  const r = Math.min(radius, width / 2, h);
  const d = end < base ? 1 : -1; // direction from the end back towards the base
  return (
    `M${r2(x)} ${r2(base)}` +
    `L${r2(x)} ${r2(end + d * r)}` +
    `Q${r2(x)} ${r2(end)} ${r2(x + r)} ${r2(end)}` +
    `L${r2(x + width - r)} ${r2(end)}` +
    `Q${r2(x + width)} ${r2(end)} ${r2(x + width)} ${r2(end + d * r)}` +
    `L${r2(x + width)} ${r2(base)}Z`
  );
}

/** Horizontal bar from `base` to `end` (SVG x) with only the data end rounded. */
export function rowPath(y: number, height: number, base: number, end: number, radius = 4): string {
  const w = Math.abs(end - base);
  if (!(height > 0) || !(w > 0)) return '';
  const r = Math.min(radius, height / 2, w);
  const d = end > base ? -1 : 1;
  return (
    `M${r2(base)} ${r2(y)}` +
    `L${r2(end + d * r)} ${r2(y)}` +
    `Q${r2(end)} ${r2(y)} ${r2(end)} ${r2(y + r)}` +
    `L${r2(end)} ${r2(y + height - r)}` +
    `Q${r2(end)} ${r2(y + height)} ${r2(end + d * r)} ${r2(y + height)}` +
    `L${r2(base)} ${r2(y + height)}Z`
  );
}

/** Shortens text to at most `max` characters (code points) with an ellipsis. */
export function truncate(s: string, max: number): string {
  const chars = Array.from(s);
  if (chars.length <= max) return s;
  return chars.slice(0, Math.max(1, max - 1)).join('') + '…';
}

/** Show every n-th category label so labels of `labelWidth` fit in bands of `band`. */
export function labelEvery(count: number, band: number, labelWidth: number): number {
  if (!(band > 0) || count <= 1) return 1;
  return Math.min(count, Math.max(1, Math.ceil(labelWidth / band)));
}
