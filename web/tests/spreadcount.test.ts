import { describe, expect, it } from 'vitest';
import { binFont, binLabel, binsText } from '../src/lib/spread';

describe('spread counts', () => {
  it('labels bins by value or range', () => {
    expect(binLabel({ from: 3, to: 3, count: 1 })).toBe('3');
    expect(binLabel({ from: 1.5, to: 2.25, count: 1 }, 'en')).toBe('1.5–2.25');
    expect(binLabel({ from: 1.5, to: 2.25, count: 1 }, 'sv')).toBe('1,5–2,25');
  });

  it('lists how many gave each value, leaving out empty bins', () => {
    const bins = [
      { from: 1, to: 1, count: 3 },
      { from: 2, to: 2, count: 0 },
      { from: 3, to: 3, count: 1200 },
    ];
    expect(binsText(bins, 'en')).toBe('1: 3 · 3: 1,200');
    expect(binsText([{ from: 1, to: 1, count: 0 }])).toBe('–');
    expect(binsText(undefined)).toBe('–');
  });

  it('fits the number over a bar', () => {
    expect(binFont(5, 30)).toBe(10);
    expect(binFont(123, 14.3)).toBeLessThan(10);
    expect(binFont(123, 14.3) * 3 * 0.6).toBeLessThanOrEqual(14.3);
    expect(binFont(99999, 2)).toBe(4);
    expect(binFont(-1, 30)).toBe(10);
  });
});

describe('grouped replies in themes', () => {
  it('counts a grouped reply without a theme as all its answers', async () => {
    const { themeViews } = await import('../src/lib/wordgroups');
    const entries = [
      { id: 'a', body: 'Yes', created_at: 1, count: 3 },
      { id: 'b', body: 'Climate', created_at: 2, count: 2 },
      { id: 'c', body: 'Hidden', created_at: 3, status: 'hidden', count: 4 },
      { id: 'd', body: 'No', created_at: 4 },
    ];
    const v = themeViews([{ label: 'climate', keywords: [], count: 2, ids: ['b'] }], entries);
    expect(v.other).toBe(4);
    expect(v.themes[0].samples).toEqual(['Climate']);
  });
});
