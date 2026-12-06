// Picture tools: the non-destructive transform of a background or a slide
// picture (internal/model/imagefx.go) and the maths that draws it. Every
// viewer (big screen, presenter preview, phones, embeds) lays the picture
// out with fxLayout for its own size, so a transformed picture looks the
// same everywhere, whatever the size of the screen.

import { luminance } from './color';

export type CropAspect = '16:9' | '4:3' | '1:1';
export const CROP_ASPECTS: CropAspect[] = ['16:9', '4:3', '1:1'];

/** A part of a picture, in fractions of its width and height. */
export interface CropRect {
  x: number;
  y: number;
  w: number;
  h: number;
  /** The shape the crop box keeps in the editor (absent: free). */
  aspect?: CropAspect;
}

export interface ImageFx {
  /** Degrees clockwise, -180–180: quarter turns plus a fine rotation. */
  rotate?: number;
  flip_h?: boolean;
  flip_v?: boolean;
  /** 1–5. */
  zoom?: number;
  /** -1–1: the left (top) edge, the centre (0) or the right (bottom) edge. */
  x?: number;
  y?: number;
  crop?: CropRect;
  /** -100–100 percent. */
  brightness?: number;
  contrast?: number;
  saturate?: number;
  /** 0–20 pixels of a 1920 pixel wide screen. */
  blur?: number;
  /** #rrggbb with tint_opacity 0.05–0.9. */
  tint?: string;
  tint_opacity?: number;
  /** Backgrounds: the theme colour over the picture, 0–0.95; absent is automatic. */
  overlay?: number;
}

export const FX = {
  zoomMax: 5,
  blurMax: 20,
  tintMin: 0.05,
  tintMax: 0.9,
  overlayMax: 0.95,
  cropMin: 0.05,
  fineMax: 45,
  /** The overlay of a background whose brightness is not known (uploads, web addresses). */
  defaultOverlay: 0.72,
  /** The text contrast an automatic overlay aims for (WCAG 1.4.3, normal text). */
  targetContrast: 4.5,
  /** The width blur is measured at. */
  refWidth: 1920,
} as const;

export interface Size {
  w: number;
  h: number;
}

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
const num = (v: unknown, def = 0) => (typeof v === 'number' && Number.isFinite(v) ? v : def);
const r4 = (v: number) => Math.round(v * 1e4) / 1e4;
const r2 = (v: number) => Math.round(v * 100) / 100;

/**
 * The canonical form of a transform, as the server stores it: values in
 * range and rounded, defaults left out; undefined when nothing changes.
 * background keeps the overlay.
 */
export function normalizeFx(fx: ImageFx | null | undefined, background = true): ImageFx | undefined {
  if (!fx) return undefined;
  const out: ImageFx = {};
  let rot = Math.round(clamp(num(fx.rotate), -180, 180) * 10) / 10;
  if (rot === -180) rot = 180;
  if (rot) out.rotate = rot;
  if (fx.flip_h) out.flip_h = true;
  if (fx.flip_v) out.flip_v = true;
  const zoom = r4(clamp(num(fx.zoom, 1), 1, FX.zoomMax));
  if (zoom !== 1) out.zoom = zoom;
  for (const k of ['x', 'y'] as const) {
    const v = r4(clamp(num(fx[k]), -1, 1));
    if (v) out[k] = v;
  }
  if (fx.crop) {
    const c = clampCrop(fx.crop);
    if (c.x || c.y || c.w !== 1 || c.h !== 1 || c.aspect) out.crop = c;
  }
  for (const k of ['brightness', 'contrast', 'saturate'] as const) {
    const v = Math.round(clamp(num(fx[k]), -100, 100));
    if (v) out[k] = v;
  }
  const blur = Math.round(clamp(num(fx.blur), 0, FX.blurMax) * 10) / 10;
  if (blur) out.blur = blur;
  if (fx.tint && /^#[0-9a-f]{6}$/i.test(fx.tint) && num(fx.tint_opacity) > 0) {
    out.tint = fx.tint.toLowerCase();
    out.tint_opacity = r4(clamp(num(fx.tint_opacity), FX.tintMin, FX.tintMax));
  }
  if (background && typeof fx.overlay === 'number' && Number.isFinite(fx.overlay)) out.overlay = r4(clamp(fx.overlay, 0, FX.overlayMax));
  return Object.keys(out).length ? out : undefined;
}

/** Whether a transform changes nothing. */
export function isIdentity(fx: ImageFx | null | undefined): boolean {
  return !normalizeFx(fx);
}

/** The rotation split into quarter turns (0–3) and a fine rotation (-45–45 degrees). */
export function splitRotation(rotate: number | undefined): { quarter: number; fine: number } {
  const r = num(rotate);
  const q = Math.round(r / 90);
  return { quarter: ((q % 4) + 4) % 4, fine: r2(r - q * 90) };
}

/** Joins quarter turns and a fine rotation into -180–180 degrees. */
export function joinRotation(quarter: number, fine: number): number {
  let r = (((quarter % 4) + 4) % 4) * 90 + clamp(fine, -FX.fineMax, FX.fineMax);
  if (r > 180) r -= 360;
  return Math.round(r * 10) / 10;
}

/** Turns the picture by a quarter (dir 1 clockwise, -1 anticlockwise), keeping the fine rotation. */
export function rotateQuarter(fx: ImageFx | undefined, dir: 1 | -1): number {
  const { quarter, fine } = splitRotation(fx?.rotate);
  return joinRotation(quarter + dir, fine);
}

/** The blur in pixels on a place this wide. */
export function blurPx(fx: ImageFx | undefined, width: number): number {
  return r2((num(fx?.blur) * width) / FX.refWidth);
}

/** The CSS filter of a transform on a place this wide ('' for none). */
export function fxFilter(fx: ImageFx | undefined, width: number): string {
  if (!fx) return '';
  const parts: string[] = [];
  const b = num(fx.brightness);
  const c = num(fx.contrast);
  const s = num(fx.saturate);
  if (b) parts.push(`brightness(${r2(1 + b / 100)})`);
  if (c) parts.push(`contrast(${r2(1 + c / 100)})`);
  if (s) parts.push(`saturate(${r2(1 + s / 100)})`);
  const px = blurPx(fx, width);
  if (px) parts.push(`blur(${px}px)`);
  return parts.join(' ');
}

export interface FxLayout {
  /** The crop window: its place in the box (before the transform) and the transform about its centre. */
  win: { left: number; top: number; width: number; height: number; transform: string };
  /** The whole picture inside the window. */
  img: { left: number; top: number; width: number; height: number };
  filter: string;
  /** The scale of the picture's pixels on screen. */
  scale: number;
}

/**
 * Lays a picture of size src out in a box with a transform. 'cover' fills
 * the box (backgrounds: no edge shows, also when rotated, blurred or
 * moved); 'contain' shows the whole (cropped, rotated) picture (slide
 * pictures). The window is the crop, rotated and mirrored about its centre.
 */
export function fxLayout(src: Size, box: Size, fx: ImageFx | undefined, mode: 'cover' | 'contain'): FxLayout {
  const f = fx ?? {};
  const c = f.crop ? clampCrop(f.crop) : { x: 0, y: 0, w: 1, h: 1 };
  const sw = Math.max(1, src.w);
  const sh = Math.max(1, src.h);
  const cw = c.w * sw;
  const ch = c.h * sh;
  const { quarter, fine } = splitRotation(f.rotate);
  const [vw, vh] = quarter % 2 ? [ch, cw] : [cw, ch];
  const phi = (Math.abs(fine) * Math.PI) / 180;
  const cos = Math.cos(phi);
  const sin = Math.sin(phi);
  const zoom = clamp(num(f.zoom, 1), 1, FX.zoomMax);
  const pan = { x: clamp(num(f.x), -1, 1), y: clamp(num(f.y), -1, 1) };
  let s: number;
  let ox: number;
  let oy: number;
  let transform: string;
  if (mode === 'cover') {
    // Blur fades the edges: cover a box larger by twice the blur.
    const pad = 2 * blurPx(f, box.w);
    const bw = box.w + 2 * pad;
    const bh = box.h + 2 * pad;
    // The box, turned into the picture's frame, must lie inside the picture.
    const needW = bw * cos + bh * sin;
    const needH = bw * sin + bh * cos;
    s = Math.max(needW / vw, needH / vh) * zoom;
    ox = -pan.x * Math.max(0, (vw * s - needW) / 2);
    oy = -pan.y * Math.max(0, (vh * s - needH) / 2);
    // Moved in the picture's (finely turned) frame, so it stays covered.
    transform = `rotate(${r2(fine)}deg) translate(${r2(ox)}px, ${r2(oy)}px) rotate(${quarter * 90}deg)`;
  } else {
    const bbW = vw * cos + vh * sin;
    const bbH = vw * sin + vh * cos;
    s = Math.min(box.w / bbW, box.h / bbH) * zoom;
    ox = -pan.x * Math.max(0, (bbW * s - box.w) / 2);
    oy = -pan.y * Math.max(0, (bbH * s - box.h) / 2);
    transform = `translate(${r2(ox)}px, ${r2(oy)}px) rotate(${r2(fine)}deg) rotate(${quarter * 90}deg)`;
  }
  if (f.flip_h || f.flip_v) transform += ` scale(${f.flip_h ? -1 : 1}, ${f.flip_v ? -1 : 1})`;
  const width = cw * s;
  const height = ch * s;
  return {
    win: { left: r2((box.w - width) / 2), top: r2((box.h - height) / 2), width: r2(width), height: r2(height), transform },
    img: { left: r2(-c.x * sw * s), top: r2(-c.y * sh * s), width: r2(sw * s), height: r2(sh * s) },
    filter: fxFilter(f, box.w),
    scale: s,
  };
}

/** The shape (width / height) of the transformed picture, for a place that takes its shape. */
export function fxAspect(src: Size, fx: ImageFx | undefined): number {
  const c = fx?.crop ? clampCrop(fx.crop) : { w: 1, h: 1 };
  const cw = c.w * Math.max(1, src.w);
  const ch = c.h * Math.max(1, src.h);
  const { quarter, fine } = splitRotation(fx?.rotate);
  const [vw, vh] = quarter % 2 ? [ch, cw] : [cw, ch];
  const phi = (Math.abs(fine) * Math.PI) / 180;
  return (vw * Math.cos(phi) + vh * Math.sin(phi)) / (vw * Math.sin(phi) + vh * Math.cos(phi));
}

// ---------- crop ----------

/** A crop inside the picture and at least FX.cropMin of it, rounded. */
export function clampCrop(c: CropRect): CropRect {
  const w = clamp(num(c.w, 1), FX.cropMin, 1);
  const h = clamp(num(c.h, 1), FX.cropMin, 1);
  const out: CropRect = { x: r4(clamp(num(c.x), 0, 1 - w)), y: r4(clamp(num(c.y), 0, 1 - h)), w: r4(w), h: r4(h) };
  if (c.aspect && CROP_ASPECTS.includes(c.aspect)) out.aspect = c.aspect;
  return out;
}

/** Width / height of an aspect preset. */
export function aspectRatio(a: CropAspect): number {
  const [w, h] = a.split(':').map(Number);
  return w / h;
}

/**
 * The largest crop of the given shape inside the picture, centred where
 * the current crop is (or on the picture).
 */
export function cropForAspect(src: Size, aspect: CropAspect | undefined, around?: CropRect): CropRect {
  const cur = around ? clampCrop(around) : { x: 0, y: 0, w: 1, h: 1 };
  if (!aspect) return { x: cur.x, y: cur.y, w: cur.w, h: cur.h };
  const r = aspectRatio(aspect);
  const pic = Math.max(1, src.w) / Math.max(1, src.h);
  // w*W / (h*H) = r
  let w = 1;
  let h = pic / r;
  if (h > 1) {
    h = 1;
    w = r / pic;
  }
  const cx = cur.x + cur.w / 2;
  const cy = cur.y + cur.h / 2;
  return clampCrop({ x: cx - w / 2, y: cy - h / 2, w, h, aspect });
}

/** Moves a crop by fractions of the picture, keeping it inside. */
export function moveCrop(c: CropRect, dx: number, dy: number): CropRect {
  return clampCrop({ ...c, x: c.x + dx, y: c.y + dy });
}

export type CropHandle = 'nw' | 'ne' | 'sw' | 'se';

/**
 * Drags a corner of a crop by fractions of the picture. The opposite
 * corner stays; with an aspect preset the height follows the width.
 */
export function resizeCrop(c: CropRect, handle: CropHandle, dx: number, dy: number, src: Size): CropRect {
  const left = handle === 'nw' || handle === 'sw';
  const topEdge = handle === 'nw' || handle === 'ne';
  let x0 = c.x;
  let y0 = c.y;
  let x1 = c.x + c.w;
  let y1 = c.y + c.h;
  if (left) x0 = clamp(x0 + dx, 0, x1 - FX.cropMin);
  else x1 = clamp(x1 + dx, x0 + FX.cropMin, 1);
  if (topEdge) y0 = clamp(y0 + dy, 0, y1 - FX.cropMin);
  else y1 = clamp(y1 + dy, y0 + FX.cropMin, 1);
  let w = x1 - x0;
  let h = y1 - y0;
  if (c.aspect) {
    const k = aspectRatio(c.aspect) * (Math.max(1, src.h) / Math.max(1, src.w));
    // h = w / k (fractions); shrink whichever side does not fit.
    h = w / k;
    const room = topEdge ? c.y + c.h : 1 - c.y;
    if (h > room) {
      h = room;
      w = h * k;
    }
    if (h < FX.cropMin) {
      h = FX.cropMin;
      w = h * k;
    }
    if (left) x0 = c.x + c.w - w;
    if (topEdge) y0 = c.y + c.h - h;
  }
  return clampCrop({ x: x0, y: y0, w, h, aspect: c.aspect });
}

/** Sets one crop field from a percentage (the numeric fields of the editor). */
export function setCropField(c: CropRect, field: 'x' | 'y' | 'w' | 'h', percent: number, src: Size): CropRect {
  const v = clamp(num(percent) / 100, 0, 1);
  const next = { ...c, [field]: v };
  if (c.aspect && (field === 'w' || field === 'h')) {
    const k = aspectRatio(c.aspect) * (Math.max(1, src.h) / Math.max(1, src.w));
    if (field === 'w') next.h = v / k;
    else next.w = v * k;
    if (next.w > 1) {
      next.w = 1;
      next.h = 1 / k;
    }
    if (next.h > 1) {
      next.h = 1;
      next.w = k;
    }
  }
  return clampCrop(next);
}

// ---------- readability: overlay and contrast ----------

/** The brightness of a picture: relative luminance at the 5th and 95th percentile. */
export interface PictureStats {
  lo: number;
  hi: number;
}

export interface StageColours {
  /** The theme's background colour (the overlay colour). */
  bg: string;
  /** The theme's text colour. */
  text: string;
}

const toLin = (v: number) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
const toSrgb = (l: number) => (l <= 0.0031308 ? l * 12.92 : 1.055 * l ** (1 / 2.4) - 0.055);
const ratio = (a: number, b: number) => (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);

/** The luminance of a picture pixel after the colour tools and the overlay (a grey estimate). */
export function shownLuminance(l: number, fx: ImageFx | undefined, overlayColour: number, overlay: number): number {
  let v = toSrgb(clamp(l, 0, 1));
  v *= 1 + num(fx?.brightness) / 100;
  v = (v - 0.5) * (1 + num(fx?.contrast) / 100) + 0.5;
  v = clamp(v, 0, 1);
  const tl = fx?.tint ? luminance(fx.tint) : null;
  if (tl !== null) {
    const a = clamp(num(fx?.tint_opacity), 0, 1);
    v = v * (1 - a) + toSrgb(tl) * a;
  }
  v = v * (1 - overlay) + toSrgb(overlayColour) * overlay;
  return toLin(clamp(v, 0, 1));
}

/** The lowest contrast of the theme's text on the picture with this overlay. */
export function textContrast(colours: StageColours, stats: PictureStats, fx: ImageFx | undefined, overlay: number): number {
  const bg = luminance(colours.bg) ?? 0;
  const text = luminance(colours.text) ?? 1;
  return Math.min(ratio(text, shownLuminance(stats.lo, fx, bg, overlay)), ratio(text, shownLuminance(stats.hi, fx, bg, overlay)));
}

/**
 * The automatic overlay: the lightest one that keeps the theme's text at
 * 4.5:1 or more on most of the picture (its 5th to 95th percentile), at
 * least 0.15 so details stay calm behind text. Without the picture's
 * brightness (an upload) it is FX.defaultOverlay.
 */
export function autoOverlay(colours: StageColours | undefined, stats: PictureStats | undefined, fx: ImageFx | undefined): number {
  if (!colours || !stats) return FX.defaultOverlay;
  for (let a = 0.15; a < FX.overlayMax; a += 0.01) {
    if (textContrast(colours, stats, fx, a) >= FX.targetContrast) return r2(a);
  }
  return FX.overlayMax;
}

/** The overlay drawn: the presenter's, or the automatic one. */
export function overlayOf(fx: ImageFx | undefined, colours: StageColours | undefined, stats: PictureStats | undefined): number {
  return typeof fx?.overlay === 'number' ? clamp(fx.overlay, 0, FX.overlayMax) : autoOverlay(colours, stats, fx);
}

/**
 * The brightness of RGBA pixels (a small copy of a picture drawn on a
 * canvas): the 5th and 95th percentile of their relative luminance, as
 * scripts/backgrounds.py measures the library pictures. Transparent pixels
 * are skipped; undefined when there are none.
 */
export function luminanceStats(rgba: ArrayLike<number>): PictureStats | undefined {
  const ls: number[] = [];
  for (let i = 0; i + 3 < rgba.length; i += 4) {
    if (rgba[i + 3] < 128) continue;
    ls.push(0.2126 * toLin(rgba[i] / 255) + 0.7152 * toLin(rgba[i + 1] / 255) + 0.0722 * toLin(rgba[i + 2] / 255));
  }
  if (!ls.length) return undefined;
  ls.sort((a, b) => a - b);
  const at = (p: number) => ls[Math.floor(p * (ls.length - 1))];
  return { lo: r4(at(0.05)), hi: r4(at(0.95)) };
}
