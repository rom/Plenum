// Deterministic word-cloud layout: words sorted by count are placed along an
// Archimedean spiral from the centre, avoiding overlaps. When a previous
// layout is supplied, words keep their earlier positions if they still fit,
// so the cloud *grows* instead of reshuffling on every update.

export interface WordInput {
  text: string;
  count: number;
}

export interface PlacedWord {
  text: string;
  count: number;
  x: number; // centre
  y: number; // centre
  size: number; // font size px
  width: number;
  height: number;
  rotate: 0 | 90;
  color: number; // palette index
}

export interface LayoutOptions {
  width: number;
  height: number;
  minFont?: number;
  maxFont?: number;
  padding?: number;
  /** Legacy switch: true means the mixed layout when layout is unset. */
  rotate?: boolean;
  /** Word orientation: 'horizontal', '' or 'mixed' (~30% vertical), 'vertical'. */
  layout?: string;
  /** Seed of the orientation choice (the slide id), shared with the exports. */
  seed?: string;
  palette?: number;
  maxWords?: number;
  measure?: (text: string, size: number) => number;
  previous?: Map<string, PlacedWord> | PlacedWord[];
  /** Zoom factor of the big screen (1 = 100 %): word sizes follow it. */
  scale?: number;
}

export interface Layout {
  words: PlacedWord[];
  dropped: string[];
}

/** FNV-1a 32-bit hash, stable across runs and platforms. */
export function hash(s: string): number {
  let h = 0x811c9dc5;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h >>> 0;
}

/** Vertical words out of ten for a cloud layout ('' or 'mixed' ≈ 30%). */
export function verticalShare(layout: string | undefined): number {
  if (layout === 'horizontal') return 0;
  if (layout === 'vertical') return 6;
  return 3;
}

/**
 * Whether a word is drawn vertically (reading bottom to top). Mirrors
 * isVertical in internal/export/cloud.go so the screen and the PDF and PPTX
 * reports agree. The most frequent word always stays horizontal.
 */
export function isVertical(text: string, seed: string, layout: string | undefined, top: boolean): boolean {
  const share = verticalShare(layout);
  if (share === 0 || top) return false;
  return hash(seed + '\0' + text) % 10 < share;
}

const WIDE = /[MWmwÅÄÖÆØ@#%&]/;
const NARROW = /[iljtfI.,:;'!|1 ]/;

/** Approximate text width without a canvas (works in tests and SSR). */
export function estimateWidth(text: string, size: number): number {
  let w = 0;
  for (const ch of text) {
    if (WIDE.test(ch)) w += 0.9;
    else if (NARROW.test(ch)) w += 0.34;
    else if (/\p{Extended_Pictographic}/u.test(ch)) w += 1.15;
    else if (ch === ch.toUpperCase() && ch !== ch.toLowerCase()) w += 0.74;
    else w += 0.6;
  }
  return w * size;
}

export function sortWords(words: WordInput[]): WordInput[] {
  return words
    .filter((w) => w && typeof w.text === 'string' && w.text.trim() !== '' && Number.isFinite(w.count) && w.count > 0)
    .slice()
    .sort((a, b) => b.count - a.count || (a.text < b.text ? -1 : a.text > b.text ? 1 : 0));
}

/** Font size for a count, on a square-root scale between minFont and maxFont. */
export function fontSize(count: number, minC: number, maxC: number, minFont: number, maxFont: number): number {
  if (maxC <= minC) return Math.round((minFont + maxFont) / 2 + (maxFont - minFont) / 4);
  const t = Math.sqrt((count - minC) / (maxC - minC));
  return Math.round(minFont + (maxFont - minFont) * Math.min(1, Math.max(0, t)));
}

interface Rect {
  x0: number;
  y0: number;
  x1: number;
  y1: number;
}

function rectOf(x: number, y: number, w: number, h: number, pad: number): Rect {
  return { x0: x - w / 2 - pad, y0: y - h / 2 - pad, x1: x + w / 2 + pad, y1: y + h / 2 + pad };
}

function overlaps(a: Rect, b: Rect): boolean {
  return a.x0 < b.x1 && a.x1 > b.x0 && a.y0 < b.y1 && a.y1 > b.y0;
}

export function layoutCloud(input: WordInput[], o: LayoutOptions): Layout {
  const W = Math.max(0, o.width);
  const H = Math.max(0, o.height);
  const out: Layout = { words: [], dropped: [] };
  if (W < 10 || H < 10) {
    out.dropped = sortWords(input).map((w) => w.text);
    return out;
  }
  const words = sortWords(input).slice(0, o.maxWords ?? 120);
  if (words.length === 0) return out;
  const measure = o.measure ?? estimateWidth;
  const pad = o.padding ?? 4;
  const palette = Math.max(1, o.palette ?? 6);
  const maxC = words[0].count;
  const minC = words[words.length - 1].count;
  // Scale fonts to the area and number of words so few words look big and
  // many words still fit.
  // A zoomed screen scales the sizes too; zooming in fills more of the
  // canvas, so fewer of the rarest words may fit (they stay in the table).
  const zs = o.scale !== undefined && Number.isFinite(o.scale) && o.scale > 0 ? Math.min(3, Math.max(0.5, o.scale)) : 1;
  const areaFont = Math.sqrt((W * H) / Math.max(1, words.length)) * 0.55;
  const maxFont = Math.max(12, Math.min(Math.min(o.maxFont ?? H / 4, areaFont * 1.6, H / 3) * zs, H / 1.6));
  const minFont = Math.max(10, Math.min((o.minFont ?? Math.max(14, H / 24)) * zs, maxFont / 2.2));
  const prev = new Map<string, PlacedWord>();
  if (o.previous) for (const p of o.previous instanceof Map ? o.previous.values() : o.previous) prev.set(p.text, p);

  // Fit the total text area to ~45% of the canvas so the spiral can pack
  // everything: scale every size down when there are many or long words.
  let area = 0;
  for (const w of words) {
    const sz = fontSize(w.count, minC, maxC, minFont, maxFont);
    area += (Math.min(measure(w.text, sz), W) + 2 * pad) * (sz * 1.1 + 2 * pad);
  }
  const fit = Math.min(1, Math.sqrt((0.45 * Math.min(1.5, zs) * W * H) / Math.max(1, area)));
  const placed: Rect[] = [];
  const fits = (r: Rect) => r.x0 >= 0 && r.y0 >= 0 && r.x1 <= W && r.y1 <= H && !placed.some((p) => overlaps(p, r));
  const aspect = W / H;

  const layout = o.layout ?? (o.rotate ? '' : 'horizontal');
  const seed = o.seed ?? '';
  for (const [i, w] of words.entries()) {
    const h = hash(w.text);
    const rotate: 0 | 90 = isVertical(w.text, seed, layout, i === 0) ? 90 : 0;
    let size = Math.max(8, Math.round(fontSize(w.count, minC, maxC, minFont, maxFont) * fit));
    let done = false;
    for (let shrink = 0; shrink < 4 && !done; shrink++) {
      const tw = Math.min(measure(w.text, size), W * 0.98);
      const th = size * 1.1;
      const bw = rotate ? th : tw;
      const bh = rotate ? tw : th;
      const tryAt = (x: number, y: number) => {
        const r = rectOf(x, y, bw, bh, pad);
        if (!fits(r)) return false;
        placed.push(r);
        out.words.push({ text: w.text, count: w.count, x, y, size, width: bw, height: bh, rotate, color: h % palette });
        return true;
      };
      const p = prev.get(w.text);
      if (p && p.rotate === rotate && tryAt(p.x, p.y)) {
        done = true;
        break;
      }
      // Archimedean spiral, stretched to the container's aspect ratio. The
      // start angle depends on the word so clouds look organic but stable.
      const start = (h % 360) * (Math.PI / 180);
      // Adaptive step: roughly constant arc length (~6px) along the spiral.
      const maxR = Math.hypot(W, H) / 2;
      for (let t = 0; ; t += Math.min(0.35, 6 / Math.max(1, 2.2 * t))) {
        const r = 2.2 * t;
        if (r > maxR) break;
        const x = W / 2 + r * Math.cos(t + start) * Math.max(1, aspect * 0.9);
        const y = H / 2 + r * Math.sin(t + start);
        if (tryAt(x, y)) {
          done = true;
          break;
        }
      }
      if (!done) size = Math.max(8, Math.floor(size * 0.75));
    }
    if (!done) out.dropped.push(w.text);
  }
  return out;
}
