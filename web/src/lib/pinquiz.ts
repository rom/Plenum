// Pure helpers for the pin-on-image quiz: editing correct areas (move,
// resize, keep circles round, keep everything inside the image), the
// spoken position of a pin, and sample verdicts for editor previews. The
// server alone scores answers (internal/model/pinquiz.go); contains()
// mirrors its rule only to draw previews.
import type { Area, PinMark, Point } from './types';

export const MAX_AREAS = 10;
export const MIN_AREA = 0.01;

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
const r4 = (v: number) => Math.round(v * 1e4) / 1e4;

/**
 * Keeps an area inside the image: sizes between MIN_AREA and 1, the centre
 * so that no edge sticks out. Values are rounded like the server does.
 */
export function clampArea(a: Area): Area {
  const w = clamp(Number.isFinite(a.w) ? a.w : MIN_AREA, MIN_AREA, 1);
  const h = clamp(Number.isFinite(a.h) ? a.h : MIN_AREA, MIN_AREA, 1);
  const x = clamp(Number.isFinite(a.x) ? a.x : 0.5, w / 2, 1 - w / 2);
  const y = clamp(Number.isFinite(a.y) ? a.y : 0.5, h / 2, 1 - h / 2);
  // Rounding must not push an edge outside the image.
  const rw = Math.floor(w * 1e4) / 1e4;
  const rh = Math.floor(h * 1e4) / 1e4;
  return { shape: a.shape === 'rect' ? 'rect' : 'circle', x: clamp(r4(x), rw / 2, 1 - rw / 2), y: clamp(r4(y), rh / 2, 1 - rh / 2), w: rw, h: rh };
}

/**
 * The height (share of the image height) that makes a circle of width w
 * (share of the image width) round on an image of the given aspect ratio
 * (width / height).
 */
export function roundHeight(w: number, aspect: number): number {
  return w * (aspect > 0 && Number.isFinite(aspect) ? aspect : 1);
}

/** The largest circle width that still fits the image height when kept round. */
export function maxCircleWidth(aspect: number): number {
  const k = aspect > 0 && Number.isFinite(aspect) ? aspect : 1;
  return Math.min(1, 1 / k);
}

/** A new area in the middle of the image: a round circle or a rectangle. */
export function newArea(shape: Area['shape'], aspect = 1): Area {
  const w = 0.2;
  return clampArea({ shape, x: 0.5, y: 0.5, w, h: shape === 'circle' ? roundHeight(w, aspect) : w });
}

/** Moves an area by dx, dy (shares of the image), keeping it inside. */
export function moveArea(a: Area, dx: number, dy: number): Area {
  return clampArea({ ...a, x: a.x + dx, y: a.y + dy });
}

/**
 * Resizes an area by dw, dh (shares of the image) around its centre. A
 * circle stays round: its height follows its width.
 */
export function resizeArea(a: Area, dw: number, dh: number, aspect = 1): Area {
  if (a.shape === 'circle') {
    const d = dw !== 0 ? dw : dh / (aspect > 0 ? aspect : 1);
    const w = clamp(a.w + d, MIN_AREA, maxCircleWidth(aspect));
    return clampArea({ ...a, w, h: roundHeight(w, aspect) });
  }
  return clampArea({ ...a, w: a.w + dw, h: a.h + dh });
}

/** Changes the shape; a new circle is made round. */
export function setShape(a: Area, shape: Area['shape'], aspect = 1): Area {
  if (shape === a.shape) return a;
  if (shape === 'circle') {
    const w = Math.min(a.w, maxCircleWidth(aspect));
    return clampArea({ ...a, shape, w, h: roundHeight(w, aspect) });
  }
  return clampArea({ ...a, shape });
}

/** Whether p lies inside a (edges included), as the server decides. */
export function contains(a: Area, p: Point): boolean {
  const dx = Math.abs(p.x - a.x);
  const dy = Math.abs(p.y - a.y);
  const rx = a.w / 2;
  const ry = a.h / 2;
  const eps = 1e-9;
  if (a.shape === 'rect') return dx <= rx + eps && dy <= ry + eps;
  if (rx <= 0 || ry <= 0) return false;
  return (dx / rx) ** 2 + (dy / ry) ** 2 <= 1 + eps;
}

/** The handling of a key on an area in the editor: a new area, 'delete', or null when the key is not ours. */
export function areaKey(a: Area, e: { key: string; shiftKey?: boolean; ctrlKey?: boolean; metaKey?: boolean; altKey?: boolean }, aspect = 1): Area | 'delete' | null {
  const d = e.shiftKey ? 0.05 : 0.01;
  const dirs: Record<string, [number, number]> = { ArrowLeft: [-d, 0], ArrowRight: [d, 0], ArrowUp: [0, -d], ArrowDown: [0, d] };
  if (e.key === 'Delete' || e.key === 'Backspace') return 'delete';
  if (e.key === '+' || e.key === '=') return resizeArea(a, d, a.shape === 'circle' ? 0 : d, aspect);
  if (e.key === '-' || e.key === '_') return resizeArea(a, -d, a.shape === 'circle' ? 0 : -d, aspect);
  const m = dirs[e.key];
  if (!m) return null;
  // Ctrl/Cmd (or Alt) with an arrow resizes: right/down grow, left/up shrink.
  if (e.ctrlKey || e.metaKey || e.altKey) return resizeArea(a, m[0], m[1], aspect);
  return moveArea(a, m[0], m[1]);
}

/** Percent with at most one decimal, for fields and announcements. */
export function pct(v: number): number {
  return Math.round(v * 1000) / 10;
}

/**
 * Where a point lies in words: one of nine regions (a 3 × 3 grid), as an
 * i18n key suffix such as 'topLeft' or 'centre'.
 */
export function region(p: Point): string {
  const col = p.x < 1 / 3 ? 'Left' : p.x > 2 / 3 ? 'Right' : '';
  const row = p.y < 1 / 3 ? 'top' : p.y > 2 / 3 ? 'bottom' : 'middle';
  if (row === 'middle') return col ? 'middle' + col : 'centre';
  return row + (col || 'Centre');
}

/** Sample pins for editor previews: most inside the first areas, some outside. */
export function samplePins(areas: Area[], n = 24): PinMark[] {
  const out: PinMark[] = [];
  for (let i = 0; i < n; i++) {
    const a = areas[i % Math.max(1, areas.length)];
    const near = i % 4 !== 3 && a;
    const angle = (i * 137.5 * Math.PI) / 180;
    const k = ((i * 7) % 10) / 12;
    const p = near ? { x: r4(clamp(a.x + Math.cos(angle) * (a.w / 2) * k, 0, 1)), y: r4(clamp(a.y + Math.sin(angle) * (a.h / 2) * k, 0, 1)) } : { x: r4(0.1 + ((i * 37) % 80) / 100), y: r4(0.1 + ((i * 53) % 80) / 100) };
    out.push({ ...p, hit: areas.some((ar) => contains(ar, p)) ? 'correct' : 'wrong' });
  }
  return out;
}
