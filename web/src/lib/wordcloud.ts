// Deterministic word-cloud layout: words sorted by weight are placed on an
// Archimedean spiral at the first position that does not overlap already
// placed words. Same input → same output (no randomness).

export interface CloudWord { text: string; count: number }
export interface Placed { text: string; count: number; x: number; y: number; size: number; w: number; h: number; rotate: number; rank: number }

export type Measure = (text: string, size: number) => number;

/** Fallback width estimate when no canvas is available (tests, SSR). */
export const estimate: Measure = (text, size) => text.length * size * 0.56;

export function layoutCloud(words: CloudWord[], width: number, height: number, measure: Measure = estimate, opts: { minSize?: number; maxSize?: number; rotate?: boolean } = {}): Placed[] {
  if (!words.length || width <= 0 || height <= 0) return [];
  const sorted = [...words].sort((a, b) => b.count - a.count || a.text.localeCompare(b.text));
  const maxC = sorted[0].count;
  const minC = sorted[sorted.length - 1].count;
  const area = width * height;
  // Scale fonts so the cloud roughly fills the box.
  const maxSize = opts.maxSize ?? Math.min(height * 0.28, width / Math.max(4, sorted[0].text.length * 0.62));
  const minSize = opts.minSize ?? Math.max(12, Math.min(maxSize * 0.22, Math.sqrt(area / Math.max(1, sorted.length)) * 0.22));
  const placed: Placed[] = [];
  const cx = width / 2;
  const cy = height / 2;
  for (let i = 0; i < sorted.length; i++) {
    const w0 = sorted[i];
    const norm = maxC === minC ? 1 : (w0.count - minC) / (maxC - minC);
    let size = minSize + Math.sqrt(norm) * (maxSize - minSize);
    let attempts = 0;
    let done = false;
    while (!done && attempts < 4) {
      const rotate = opts.rotate && i % 5 === 3 ? -90 : 0;
      const tw = measure(w0.text, size) + size * 0.25;
      const th = size * 1.05;
      const [bw, bh] = rotate ? [th, tw] : [tw, th];
      // Spiral search
      for (let t = 0; t < 2400; t++) {
        const ang = t * 0.23;
        const rad = 2.2 * Math.sqrt(t) * (size / 12 + 1);
        const x = cx + rad * Math.cos(ang) * (width / height) * 0.9 - bw / 2;
        const y = cy + rad * Math.sin(ang) - bh / 2;
        if (x < 0 || y < 0 || x + bw > width || y + bh > height) {
          if (rad > Math.max(width, height)) break;
          continue;
        }
        let hit = false;
        for (const p of placed) {
          if (x < p.x + p.w && x + bw > p.x && y < p.y + p.h && y + bh > p.y) {
            hit = true;
            break;
          }
        }
        if (!hit) {
          placed.push({ text: w0.text, count: w0.count, x, y, size, w: bw, h: bh, rotate, rank: i });
          done = true;
          break;
        }
      }
      if (!done) {
        size *= 0.75;
        attempts++;
      }
    }
  }
  return placed;
}
