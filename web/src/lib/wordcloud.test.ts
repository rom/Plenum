import { describe, it, expect } from 'vitest';
import { layoutCloud } from './wordcloud';

const words = Array.from({ length: 40 }, (_, i) => ({ text: 'word' + i, count: 40 - i }));

describe('layoutCloud', () => {
  it('is deterministic', () => {
    expect(layoutCloud(words, 800, 500)).toEqual(layoutCloud(words, 800, 500));
  });
  it('is order independent', () => {
    expect(layoutCloud([...words].reverse(), 800, 500)).toEqual(layoutCloud(words, 800, 500));
  });
  it('never overlaps and stays in bounds', () => {
    const p = layoutCloud(words, 800, 500);
    for (const a of p) {
      expect(a.x).toBeGreaterThanOrEqual(0);
      expect(a.y).toBeGreaterThanOrEqual(0);
      expect(a.x + a.w).toBeLessThanOrEqual(800.0001);
      expect(a.y + a.h).toBeLessThanOrEqual(500.0001);
      for (const b of p) if (a !== b) expect(a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y).toBe(false);
    }
  });
  it('biggest word is largest', () => {
    const p = layoutCloud(words, 800, 500);
    expect(p[0].text).toBe('word0');
    expect(p[0].size).toBeGreaterThanOrEqual(p[p.length - 1].size);
  });
  it('handles edge cases', () => {
    expect(layoutCloud([], 800, 500)).toEqual([]);
    expect(layoutCloud(words, 0, 0)).toEqual([]);
    expect(layoutCloud([{ text: 'åäö 🎉', count: 1 }], 300, 200)).toHaveLength(1);
  });
});
