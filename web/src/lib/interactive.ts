// Pure helpers for the points, number, matrix, pin and form slide types:
// budget arithmetic, step snapping, coordinate maths and form answers.
import { locale } from './format';
import type { Bin, FieldValue, FormField, Point } from './types';

// ---------- points ----------

export function pointsTotal(points: Record<string, number>): number {
  return Object.values(points).reduce((a, b) => a + (Number.isFinite(b) && b > 0 ? b : 0), 0);
}

/** Sets one option's points, clamped so the total never exceeds the budget. */
export function setPoints(points: Record<string, number>, id: string, value: number, budget: number): Record<string, number> {
  const others = pointsTotal(points) - Math.max(0, points[id] ?? 0);
  const room = Math.max(0, budget - others);
  const v = Number.isFinite(value) ? Math.min(room, Math.max(0, Math.round(value))) : 0;
  const out = { ...points };
  if (v > 0) out[id] = v;
  else delete out[id];
  return out;
}

// ---------- number ----------

/** Number of decimals a step needs (0.25 → 2), capped at 6. */
export function stepDecimals(step: number | undefined): number {
  if (!step || !Number.isFinite(step)) return 0;
  const s = String(step);
  if (s.includes('e-')) return Math.min(6, parseInt(s.split('e-')[1], 10));
  const i = s.indexOf('.');
  return i < 0 ? 0 : Math.min(6, s.length - i - 1);
}

/** Clamps v to [min, max] and snaps it to the step grid that starts at min. */
export function snapToStep(v: number, min: number, max: number, step: number): number {
  if (!Number.isFinite(v)) return min;
  const s = step > 0 ? step : 1;
  const k = Math.round((Math.min(max, Math.max(min, v)) - min) / s);
  const out = Math.min(max, min + k * s);
  return Number(out.toFixed(stepDecimals(s)));
}

/** A slider is offered only when it has a manageable number of positions. */
export function sliderUsable(min: number, max: number, step: number): boolean {
  return step > 0 && max > min && (max - min) / step <= 1000;
}

export function formatValue(v: number, lang = 'en', unit = '', maxDecimals = 2): string {
  const n = new Intl.NumberFormat(locale(lang), { maximumFractionDigits: maxDecimals }).format(v);
  return unit ? `${n} ${unit}` : n;
}

/** "12" for a single-value bin, "10–20" for a range. */
export function binLabel(b: Bin, lang = 'en', decimals = 2): string {
  const f = (x: number) => formatValue(x, lang, '', decimals);
  return b.from === b.to ? f(b.from) : `${f(b.from)}–${f(b.to)}`;
}

/** Index of the bin containing v (ranges are [from, to), the last includes to), or -1. */
export function binIndexOf(bins: Bin[], v: number | undefined): number {
  if (v === undefined || !Number.isFinite(v)) return -1;
  for (let i = 0; i < bins.length; i++) {
    const b = bins[i];
    if (b.from === b.to ? Math.abs(v - b.from) < 1e-9 : v >= b.from && (v < b.to || (i === bins.length - 1 && v <= b.to))) return i;
  }
  return -1;
}

// ---------- matrix ----------

export const MATRIX_MAX = 10;

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

/** Position on the matrix (y up) as CSS percentages from the top left. */
export function matrixToPercent(p: Point): { left: number; top: number } {
  return { left: (clamp(p.x, 0, MATRIX_MAX) / MATRIX_MAX) * 100, top: (1 - clamp(p.y, 0, MATRIX_MAX) / MATRIX_MAX) * 100 };
}

/** A tap at fractions fx, fy of the board (y down) as a matrix position. */
export function fractionToMatrix(fx: number, fy: number): Point {
  const r = (v: number) => Math.round(clamp(v, 0, 1) * MATRIX_MAX * 2) / 2; // half steps
  return { x: r(fx), y: r(1 - fy) };
}

/** Quadrant 0 top left, 1 top right, 2 bottom left, 3 bottom right. */
export function quadrantOf(p: Point): number {
  const half = MATRIX_MAX / 2;
  return (p.y >= half ? 0 : 2) + (p.x >= half ? 1 : 0);
}

/** Moves a point by dx, dy, keeping it inside 0..max. */
export function nudge(p: Point, dx: number, dy: number, max = MATRIX_MAX): Point {
  const r = (v: number) => Math.round(v * 1e4) / 1e4;
  return { x: r(clamp(p.x + dx, 0, max)), y: r(clamp(p.y + dy, 0, max)) };
}

// ---------- pin ----------

export interface Box {
  left: number;
  top: number;
  width: number;
  height: number;
}

/** Converts a click inside box to normalised 0..1 coordinates (4 decimals). */
export function pinFromClick(clientX: number, clientY: number, box: Box): Point | null {
  if (!(box.width > 0) || !(box.height > 0) || !Number.isFinite(clientX) || !Number.isFinite(clientY)) return null;
  const r = (v: number) => Math.round(clamp(v, 0, 1) * 1e4) / 1e4;
  return { x: r((clientX - box.left) / box.width), y: r((clientY - box.top) / box.height) };
}

export interface HeatCell {
  x: number; // 0..1 of the image
  y: number;
  size: number;
  intensity: number; // 0..1 relative to the busiest cell
}

/** Non-empty heat map cells (row-major, size × size) with relative intensity. */
export function heatCells(heat: number[] | undefined, size = 20): HeatCell[] {
  if (!heat || heat.length !== size * size) return [];
  const peak = Math.max(0, ...heat.map((h) => (Number.isFinite(h) ? h : 0)));
  if (peak === 0) return [];
  const out: HeatCell[] = [];
  heat.forEach((h, i) => {
    if (h > 0) out.push({ x: (i % size) / size, y: Math.floor(i / size) / size, size: 1 / size, intensity: h / peak });
  });
  return out;
}

// ---------- form ----------

export function fieldEmpty(v: FieldValue | undefined): boolean {
  if (v === undefined || v === null) return true;
  if (typeof v === 'string') return v.trim() === '';
  if (Array.isArray(v)) return v.length === 0;
  if (typeof v === 'number') return !Number.isFinite(v);
  return false;
}

const emailRe = /^[^@\s]{1,64}@[^@\s]+\.[^@\s.]{2,}$/;
export function validEmail(s: string): boolean {
  return s.length <= 254 && emailRe.test(s.trim());
}

/** Ids of fields that block submitting: required and empty (a required checkbox must be ticked), or malformed. */
export function formProblems(fields: FormField[], values: Record<string, FieldValue>): string[] {
  const out: string[] = [];
  for (const f of fields) {
    const v = values[f.id];
    if (f.kind === 'checkbox' ? f.required && v !== true : f.required && fieldEmpty(v)) out.push(f.id);
    else if (f.kind === 'email' && typeof v === 'string' && v.trim() && !validEmail(v)) out.push(f.id);
    else if (f.kind === 'number' && typeof v === 'number' && ((f.min !== undefined && v < f.min) || (f.max !== undefined && v > f.max))) out.push(f.id);
  }
  return out;
}

/** The answer payload: blanks dropped, text trimmed. */
export function formAnswer(fields: FormField[], values: Record<string, FieldValue>): Record<string, FieldValue> {
  const out: Record<string, FieldValue> = {};
  for (const f of fields) {
    const v = values[f.id];
    if (fieldEmpty(v)) continue;
    out[f.id] = typeof v === 'string' ? v.trim() : v;
  }
  return out;
}
