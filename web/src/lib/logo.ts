// Placement and look of the presentation logo (internal/model/logo.go).
//
// The big screen (and every preview and embed of it) puts the logo in one
// of eight places, in three sizes, with its own opacity and an optional
// plate behind it. The stage keeps a band free for it on its side of the
// slide (SlideStage.svelte): top places sit below the join bar, bottom
// places above the screen controls and the progress meter (the reserved
// --ctl-reserve band), and the slide content (title, countdown, results)
// moves aside by the logo's size, so nothing is ever drawn over or under
// it. Phones keep the logo in their top bar with the same opacity and
// plate.
//
// "Remove white background" (removeWhite) turns a plain white background
// that touches the edges of a picture transparent, for JPEG logos with a
// white box; the editor runs it on a canvas and uploads the result as a
// new PNG.

import type { Settings, Slide } from './types';

export type LogoPosition =
  | 'top_left' | 'top_center' | 'top_right'
  | 'middle_left' | 'middle_right'
  | 'bottom_left' | 'bottom_center' | 'bottom_right';
export type LogoSize = 'small' | 'medium' | 'large';
export type LogoPlate = 'surface' | 'white' | 'black';

export interface LogoStyle {
  position: LogoPosition;
  size: LogoSize;
  /** Opacity of the logo, LOGO_MIN_OPACITY–100 %. */
  opacity: number;
  plate: LogoPlate;
  /** Opacity of the plate, 0 (none, left out) to 100 %. */
  plate_opacity?: number;
}

/** The places in reading order of a 3 × 3 grid (null: the slide itself). */
export const LOGO_GRID: (LogoPosition | null)[] = [
  'top_left', 'top_center', 'top_right',
  'middle_left', null, 'middle_right',
  'bottom_left', 'bottom_center', 'bottom_right',
];
export const LOGO_POSITIONS = LOGO_GRID.filter((p): p is LogoPosition => p !== null);
export const LOGO_SIZES: LogoSize[] = ['small', 'medium', 'large'];
export const LOGO_PLATES: LogoPlate[] = ['surface', 'white', 'black'];
export const LOGO_MIN_OPACITY = 10;
export const DEFAULT_LOGO_STYLE: LogoStyle = { position: 'bottom_right', size: 'medium', opacity: 100, plate: 'surface' };

const clampInt = (v: unknown, lo: number, hi: number, dflt: number) => {
  const n = typeof v === 'number' && Number.isFinite(v) ? Math.round(v) : dflt;
  return Math.min(hi, Math.max(lo, n));
};

/**
 * The logo's look with the defaults filled in, exactly as the server
 * stores it (unknown values become the defaults, numbers are clamped), so
 * a saved copy that comes back compares equal.
 */
export function logoStyleOf(s: Partial<LogoStyle> | null | undefined): LogoStyle {
  const v = s ?? {};
  const out: LogoStyle = {
    position: LOGO_POSITIONS.includes(v.position as LogoPosition) ? (v.position as LogoPosition) : DEFAULT_LOGO_STYLE.position,
    size: LOGO_SIZES.includes(v.size as LogoSize) ? (v.size as LogoSize) : DEFAULT_LOGO_STYLE.size,
    opacity: !v.opacity ? 100 : clampInt(v.opacity, LOGO_MIN_OPACITY, 100, 100),
    plate: LOGO_PLATES.includes(v.plate as LogoPlate) ? (v.plate as LogoPlate) : DEFAULT_LOGO_STYLE.plate,
  };
  const po = clampInt(v.plate_opacity, 0, 100, 0);
  if (po > 0) out.plate_opacity = po;
  return out;
}

/** The look with one value changed. */
export function withLogo<K extends keyof LogoStyle>(s: Partial<LogoStyle> | null | undefined, k: K, v: LogoStyle[K]): LogoStyle {
  return logoStyleOf({ ...logoStyleOf(s), [k]: v });
}

/** The row (top, middle, bottom) and column (left, center, right) of a place. */
export function logoPlace(p: LogoPosition): { v: 'top' | 'middle' | 'bottom'; h: 'left' | 'center' | 'right' } {
  const [v, h] = p.split('_') as ['top' | 'middle' | 'bottom', 'left' | 'center' | 'right'];
  return { v, h };
}

/** The CSS colour of the plate (transparent without one). */
export function plateColor(s: LogoStyle): string {
  const a = s.plate_opacity ?? 0;
  if (a <= 0) return 'transparent';
  if (s.plate === 'white') return `rgb(255 255 255 / ${a}%)`;
  if (s.plate === 'black') return `rgb(0 0 0 / ${a}%)`;
  return `color-mix(in srgb, var(--surface) ${a}%, transparent)`;
}

/** Whether the stage shows the logo on this slide (a start, pause or end screen over the deck always shows it). */
export function logoShown(settings: Pick<Settings, 'logo'>, slide: Pick<Slide, 'hide_logo'> | undefined | null, overlay = false): boolean {
  return !!settings.logo && (overlay || !slide?.hide_logo);
}

/** Whether "Remove white background" can work on the logo: an uploaded picture, not a library drawing or a link elsewhere. */
export const canRemoveWhite = (logo: string | undefined): boolean => /^\/media\/[A-Za-z0-9_-]+$/.test(logo ?? '');

/** The longest side of a processed logo (larger ones are scaled down). */
export const MAX_LOGO_SIDE = 2048;

/** The size to draw a w × h picture at, at most MAX_LOGO_SIDE on its longest side. */
export function logoCanvasSize(w: number, h: number, max = MAX_LOGO_SIDE): { w: number; h: number } {
  const k = Math.min(1, max / Math.max(w, h, 1));
  return { w: Math.max(1, Math.round(w * k)), h: Math.max(1, Math.round(h * k)) };
}

/**
 * Makes a plain white background transparent, in place, on RGBA pixels
 * (canvas ImageData). Only near-white pixels connected to the picture's
 * edges are removed (a flood fill), so white inside the logo stays; the
 * pixels along the cut get the white taken out of their colour and a
 * matching partial transparency, so the anti-aliased edge of a JPEG does
 * not leave a light halo. `tolerance` is how far from pure white (per
 * channel, 0–255) still counts as background. Returns the number of
 * pixels made fully transparent (0: no white background at the edges).
 */
export function removeWhite(px: Uint8ClampedArray, w: number, h: number, tolerance = 24, soft = 72): number {
  if (w <= 0 || h <= 0 || px.length < w * h * 4) return 0;
  const limit = 255 - tolerance;
  const isBg = (i: number) => px[i * 4 + 3] > 0 && px[i * 4] >= limit && px[i * 4 + 1] >= limit && px[i * 4 + 2] >= limit;
  const bg = new Uint8Array(w * h);
  const stack: number[] = [];
  const push = (i: number) => {
    if (!bg[i] && isBg(i)) {
      bg[i] = 1;
      stack.push(i);
    }
  };
  for (let x = 0; x < w; x++) {
    push(x);
    push((h - 1) * w + x);
  }
  for (let y = 0; y < h; y++) {
    push(y * w);
    push(y * w + w - 1);
  }
  let removed = 0;
  while (stack.length) {
    const i = stack.pop()!;
    removed++;
    const x = i % w;
    if (x > 0) push(i - 1);
    if (x < w - 1) push(i + 1);
    if (i >= w) push(i - w);
    if (i < w * (h - 1)) push(i + w);
  }
  if (!removed) return 0;
  // The edge: pixels next to the removed background lose their white.
  const edge: number[] = [];
  for (let i = 0; i < w * h; i++) {
    if (bg[i]) continue;
    const x = i % w;
    if ((x > 0 && bg[i - 1]) || (x < w - 1 && bg[i + 1]) || (i >= w && bg[i - w]) || (i < w * (h - 1) && bg[i + w])) edge.push(i);
  }
  for (const i of edge) {
    const o = i * 4;
    const lo = Math.min(px[o], px[o + 1], px[o + 2]);
    if (lo < 255 - soft) continue;
    // Colour to alpha against white: the least alpha that explains the colour.
    const a = 1 - lo / 255;
    if (a <= 0) {
      px[o + 3] = 0;
      continue;
    }
    for (let c = 0; c < 3; c++) px[o + c] = Math.round(Math.min(255, Math.max(0, (px[o + c] - 255 * (1 - a)) / a)));
    px[o + 3] = Math.round(px[o + 3] * a);
  }
  for (let i = 0; i < w * h; i++) {
    if (bg[i]) {
      px[i * 4] = px[i * 4 + 1] = px[i * 4 + 2] = 255;
      px[i * 4 + 3] = 0;
    }
  }
  return removed;
}
