import { describe, expect, it } from 'vitest';
import { estimateWidth, fontSize, hash, isVertical, layoutCloud, sortWords, verticalShare } from '../src/lib/wordcloud';

const words = (n: number) => Array.from({ length: n }, (_, i) => ({ text: 'word' + i, count: (n - i) * 2 }));

function overlaps(a: { x: number; y: number; width: number; height: number }, b: typeof a) {
  return Math.abs(a.x - b.x) * 2 < a.width + b.width && Math.abs(a.y - b.y) * 2 < a.height + b.height;
}

describe('word cloud layout', () => {
  it('hash is stable (determinism)', () => {
    expect(hash('teamwork')).toBe(hash('teamwork'));
    expect(hash('a')).not.toBe(hash('b'));
    expect(hash('')).toBe(0x811c9dc5);
  });
  it('estimates widths for different glyph classes', () => {
    expect(estimateWidth('MW', 10)).toBeGreaterThan(estimateWidth('il', 10));
    expect(estimateWidth('ABC', 10)).toBeGreaterThan(estimateWidth('abc', 10));
    expect(estimateWidth('👍', 10)).toBeGreaterThan(10);
    expect(estimateWidth('', 10)).toBe(0);
  });
  it('sorts by count then text and drops junk (malformed input)', () => {
    const s = sortWords([
      { text: 'b', count: 2 },
      { text: 'a', count: 2 },
      { text: 'c', count: 5 },
      { text: '  ', count: 9 },
      { text: 'z', count: 0 },
      { text: 'n', count: NaN },
      null as never,
      { text: 5 as never, count: 1 },
    ]);
    expect(s.map((w) => w.text)).toEqual(['c', 'a', 'b']);
  });
  it('font size scale handles equal counts and clamps', () => {
    expect(fontSize(5, 5, 5, 10, 50)).toBe(40);
    expect(fontSize(1, 1, 9, 10, 50)).toBe(10);
    expect(fontSize(9, 1, 9, 10, 50)).toBe(50);
    expect(fontSize(100, 1, 9, 10, 50)).toBe(50);
  });
  it('places words without overlap inside the bounds', () => {
    const l = layoutCloud(words(40), { width: 900, height: 500 });
    expect(l.words.length + l.dropped.length).toBe(40);
    expect(l.words.length).toBeGreaterThan(30);
    for (const w of l.words) {
      expect(w.x - w.width / 2).toBeGreaterThanOrEqual(0);
      expect(w.y + w.height / 2).toBeLessThanOrEqual(500);
    }
    for (let i = 0; i < l.words.length; i++) for (let j = i + 1; j < l.words.length; j++) expect(overlaps(l.words[i], l.words[j])).toBe(false);
  });
  it('is deterministic', () => {
    expect(layoutCloud(words(25), { width: 800, height: 400 })).toEqual(layoutCloud(words(25), { width: 800, height: 400 }));
  });
  it('keeps previous positions when the cloud grows', () => {
    const a = layoutCloud(words(10), { width: 800, height: 400 });
    const b = layoutCloud([...words(10), { text: 'newcomer', count: 1 }], { width: 800, height: 400, previous: a.words });
    const pos = new Map(a.words.map((w) => [w.text, [w.x, w.y]]));
    const kept = b.words.filter((w) => pos.get(w.text)?.[0] === w.x && pos.get(w.text)?.[1] === w.y).length;
    expect(kept).toBeGreaterThanOrEqual(8);
    const c = layoutCloud(words(3), { width: 800, height: 400, previous: new Map(a.words.map((w) => [w.text, w])) });
    expect(c.words.length).toBe(3);
  });
  it('handles degenerate sizes and empty input (boundary)', () => {
    expect(layoutCloud([], { width: 800, height: 400 })).toEqual({ words: [], dropped: [] });
    expect(layoutCloud(words(3), { width: 0, height: 400 }).dropped).toHaveLength(3);
    expect(layoutCloud(words(3), { width: -5, height: -5 }).words).toHaveLength(0);
  });
  it('drops words that cannot fit (size/resource)', () => {
    const l = layoutCloud([{ text: 'x'.repeat(200), count: 3 }, ...words(300)], { width: 120, height: 60, maxWords: 500 });
    expect(l.dropped.length).toBeGreaterThan(0);
    expect(layoutCloud(words(300), { width: 800, height: 400 }).words.length + layoutCloud(words(300), { width: 800, height: 400 }).dropped.length).toBe(120);
  });
  it('supports rotation, palettes and custom measurement', () => {
    const l = layoutCloud(words(30), { width: 900, height: 600, rotate: true, palette: 3, measure: (t, s) => t.length * s * 0.5 });
    expect(l.words.some((w) => w.rotate === 90)).toBe(true);
    expect(l.words.every((w) => w.color >= 0 && w.color < 3)).toBe(true);
  });
  it('picks vertical words like the Go exports (cross-language determinism)', () => {
    // Same expectations as TestIsVerticalMatchesWeb in internal/export.
    const ws = ['kaffe', 'te', 'öl', 'vatten', 'juice', 'mjölk', 'läsk', 'saft', '🎉', 'Ärlig'];
    expect(ws.filter((w) => isVertical(w, 's1', '', false))).toEqual(['juice', '🎉']);
    expect(ws.filter((w) => isVertical(w, 's1', 'mixed', false))).toEqual(['juice', '🎉']);
    expect(ws.filter((w) => isVertical(w, 's1', 'vertical', false))).toEqual(['te', 'juice', 'saft', '🎉', 'Ärlig']);
    expect(ws.filter((w) => isVertical(w, 's1', 'horizontal', false))).toEqual([]);
    expect(isVertical('juice', 's1', 'vertical', true)).toBe(false);
    expect([verticalShare('horizontal'), verticalShare(''), verticalShare('mixed'), verticalShare('vertical')]).toEqual([0, 3, 3, 6]);
  });

  for (const layout of ['horizontal', '', 'vertical']) {
    it(`places rotated boxes without overlaps (${layout || 'mixed'})`, () => {
      const input = Array.from({ length: 80 }, (_, i) => ({ text: `ord${i}${'x'.repeat(i % 9)}`, count: 1 + ((i * 7) % 23) }));
      const opts = { width: 900, height: 500, layout, seed: 'slide-1', measure: (t: string, s: number) => t.length * s * 0.55 };
      const l = layoutCloud(input, opts);
      // Every word is either placed or reported as dropped.
      expect(l.words.length + l.dropped.length).toBe(input.length);
      expect(new Set([...l.words.map((w) => w.text), ...l.dropped]).size).toBe(input.length);
      for (let i = 0; i < l.words.length; i++) {
        const a = l.words[i];
        // Rotated words take a tall box: the width is the line height.
        if (a.rotate === 90) expect(a.height).toBeGreaterThan(a.width);
        expect(a.x - a.width / 2).toBeGreaterThanOrEqual(0);
        expect(a.y + a.height / 2).toBeLessThanOrEqual(500);
        for (let j = i + 1; j < l.words.length; j++) expect(overlaps(a, l.words[j])).toBe(false);
      }
      const vertical = l.words.filter((w) => w.rotate === 90).length;
      if (layout === 'horizontal') expect(vertical).toBe(0);
      else expect(vertical).toBeGreaterThan(0);
      if (layout === 'vertical') expect(vertical).toBeGreaterThan(l.words.length / 3);
      expect(l.words[0].rotate).toBe(0);
      // Deterministic with the same seed; another seed changes the choice.
      expect(layoutCloud(input, opts)).toEqual(l);
      if (layout !== 'horizontal') {
        const other = layoutCloud(input, { ...opts, seed: 'slide-2' });
        expect(other.words.map((w) => w.rotate)).not.toEqual(l.words.map((w) => w.rotate));
      }
    });
  }
  it('re-lays out a word whose orientation changed instead of reusing its spot', () => {
    const input = words(12);
    const a = layoutCloud(input, { width: 800, height: 400, layout: 'horizontal' });
    const b = layoutCloud(input, { width: 800, height: 400, layout: 'vertical', seed: 'x', previous: a.words });
    for (const w of b.words) expect([0, 90]).toContain(w.rotate);
    expect(b.words.some((w) => w.rotate === 90)).toBe(true);
  });
  it('handles unicode words (encoding)', () => {
    const l = layoutCloud([{ text: 'smörgåsbord', count: 3 }, { text: '日本語', count: 2 }, { text: '🎉', count: 1 }], { width: 600, height: 300 });
    expect(l.words.map((w) => w.text)).toEqual(['smörgåsbord', '日本語', '🎉']);
  });
  it('follows the big screen zoom', () => {
    const size = (scale?: number) => {
      const l = layoutCloud(words(6), { width: 1200, height: 700, scale });
      return Math.max(...l.words.map((w) => w.size));
    };
    expect(size(1)).toBe(size(undefined));
    expect(size(0.5)).toBeLessThan(size(1));
    expect(size(2)).toBeGreaterThan(size(1));
    // Junk factors are ignored; extreme ones are bounded.
    for (const bad of [0, -1, NaN, Infinity]) expect(size(bad)).toBe(size(1));
    expect(size(50)).toBe(size(3));
    // Zoomed in, everything still fits the canvas without overlaps.
    const l = layoutCloud(words(40), { width: 900, height: 500, scale: 3 });
    for (const w of l.words) {
      expect(w.x - w.width / 2).toBeGreaterThanOrEqual(0);
      expect(w.x + w.width / 2).toBeLessThanOrEqual(900);
    }
    for (let a = 0; a < l.words.length; a++) for (let b = a + 1; b < l.words.length; b++) expect(overlaps(l.words[a], l.words[b])).toBe(false);
  });
});
