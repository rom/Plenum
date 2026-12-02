import { describe, expect, it } from 'vitest';
import { estimateWidth, fontSize, hash, layoutCloud, sortWords } from '../src/lib/wordcloud';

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
  it('handles unicode words (encoding)', () => {
    const l = layoutCloud([{ text: 'smörgåsbord', count: 3 }, { text: '日本語', count: 2 }, { text: '🎉', count: 1 }], { width: 600, height: 300 });
    expect(l.words.map((w) => w.text)).toEqual(['smörgåsbord', '日本語', '🎉']);
  });
});
