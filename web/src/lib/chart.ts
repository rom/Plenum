// Chart math: percentages that add up, donut/pie arcs, axis maxima.

/** Rounds shares to integers that sum to exactly 100 (largest remainder). */
export function roundPercents(counts: number[]): number[] {
  const clean = counts.map((c) => (Number.isFinite(c) && c > 0 ? c : 0));
  const total = clean.reduce((a, b) => a + b, 0);
  if (total === 0) return clean.map(() => 0);
  const raw = clean.map((c) => (c / total) * 100);
  const floor = raw.map(Math.floor);
  let rest = 100 - floor.reduce((a, b) => a + b, 0);
  const order = raw.map((r, i) => ({ i, f: r - Math.floor(r) })).sort((a, b) => b.f - a.f || a.i - b.i);
  for (const o of order) {
    if (rest <= 0) break;
    floor[o.i]++;
    rest--;
  }
  return floor;
}

export interface Slice {
  start: number; // radians, 0 = 12 o'clock
  end: number;
  value: number;
  index: number;
}

export function slices(values: number[]): Slice[] {
  const clean = values.map((v) => (Number.isFinite(v) && v > 0 ? v : 0));
  const total = clean.reduce((a, b) => a + b, 0);
  const out: Slice[] = [];
  let a = 0;
  clean.forEach((v, i) => {
    const span = total === 0 ? 0 : (v / total) * Math.PI * 2;
    out.push({ start: a, end: a + span, value: v, index: i });
    a += span;
  });
  return out;
}

function pt(cx: number, cy: number, r: number, ang: number): [number, number] {
  return [cx + r * Math.sin(ang), cy - r * Math.cos(ang)];
}

const f = (n: number) => (Math.round(n * 100) / 100).toString();

/** SVG path for a ring (inner > 0) or pie (inner = 0) segment. */
export function arcPath(cx: number, cy: number, r: number, inner: number, start: number, end: number): string {
  const span = end - start;
  if (!(span > 0)) return '';
  if (span >= Math.PI * 2 - 1e-6) {
    // Full circle: two half arcs (a single arc cannot start and end at the same point).
    const outer = `M${f(cx)} ${f(cy - r)}A${f(r)} ${f(r)} 0 1 1 ${f(cx)} ${f(cy + r)}A${f(r)} ${f(r)} 0 1 1 ${f(cx)} ${f(cy - r)}Z`;
    if (inner <= 0) return outer;
    return outer + `M${f(cx)} ${f(cy - inner)}A${f(inner)} ${f(inner)} 0 1 0 ${f(cx)} ${f(cy + inner)}A${f(inner)} ${f(inner)} 0 1 0 ${f(cx)} ${f(cy - inner)}Z`;
  }
  const large = span > Math.PI ? 1 : 0;
  const [x0, y0] = pt(cx, cy, r, start);
  const [x1, y1] = pt(cx, cy, r, end);
  if (inner <= 0) return `M${f(cx)} ${f(cy)}L${f(x0)} ${f(y0)}A${f(r)} ${f(r)} 0 ${large} 1 ${f(x1)} ${f(y1)}Z`;
  const [x2, y2] = pt(cx, cy, inner, end);
  const [x3, y3] = pt(cx, cy, inner, start);
  return `M${f(x0)} ${f(y0)}A${f(r)} ${f(r)} 0 ${large} 1 ${f(x1)} ${f(y1)}L${f(x2)} ${f(y2)}A${f(inner)} ${f(inner)} 0 ${large} 0 ${f(x3)} ${f(y3)}Z`;
}

/** Midpoint of a slice, for labels. */
export function sliceLabelPoint(cx: number, cy: number, r: number, s: Slice): [number, number] {
  return pt(cx, cy, r, (s.start + s.end) / 2);
}

/** A "nice" axis maximum ≥ n: 1, 2, 5 × 10^k. */
export function niceMax(n: number): number {
  if (!(n > 0)) return 1;
  const exp = Math.floor(Math.log10(n));
  const base = 10 ** exp;
  for (const m of [1, 2, 5, 10]) if (m * base >= n) return m * base;
  return 10 * base;
}

/** Bar length as a 0..1 fraction of the largest value (never NaN). */
export function barFraction(value: number, max: number): number {
  if (!(max > 0) || !(value > 0)) return 0;
  return Math.min(1, value / max);
}

/** Histogram bucket shares 0..1 relative to the fullest bucket. */
export function histogramShares(hist: number[]): number[] {
  const m = Math.max(0, ...hist.map((h) => (Number.isFinite(h) ? h : 0)));
  return hist.map((h) => barFraction(h, m));
}

/** For the dots chart: how many people each dot represents, keeping ≤ maxDots per row set. */
export function dotUnit(maxCount: number, maxDots = 50): number {
  if (!(maxCount > 0)) return 1;
  return Math.max(1, Math.ceil(maxCount / maxDots));
}

/** Podium order for the top three: 2nd, 1st, 3rd. */
export function podiumOrder<T>(top: T[]): T[] {
  if (top.length < 2) return top.slice();
  if (top.length === 2) return [top[1], top[0]];
  return [top[1], top[0], top[2]];
}

/** Position on a scale (min..max) as 0..1. */
export function scalePosition(avg: number, min: number, max: number): number {
  if (!(max > min) || !Number.isFinite(avg)) return 0;
  return Math.min(1, Math.max(0, (avg - min) / (max - min)));
}
