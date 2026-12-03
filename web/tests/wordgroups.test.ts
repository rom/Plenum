import { describe, expect, it } from 'vitest';
import { exportURL, mergedGroups, reportFormats, themeViews } from '../src/lib/wordgroups';

describe('mergedGroups', () => {
  it('lists only words with other spellings, largest first', () => {
    const got = mergedGroups([
      { text: 'climate', count: 3, variants: [{ text: 'climate', count: 2 }, { text: 'climates', count: 1 }] },
      { text: 'solo', count: 9 },
      { text: 'city', count: 3, variants: [{ text: 'cities', count: 2 }, { text: 'city', count: 1 }] },
      { text: '🎉', count: 5, variants: [{ text: '🎉', count: 5 }] },
      { text: 'zeta', count: 4, variants: [{ text: 'zeta', count: 3 }, { text: 'zetas', count: 1 }] },
    ]);
    expect(got.map((g) => g.text)).toEqual(['zeta', 'city', 'climate']);
    expect(got[1].others).toEqual([{ text: 'cities', count: 2 }]);
  });
  it('sorts ties alphabetically', () => {
    const g = (text: string) => ({ text, count: 2, variants: [{ text, count: 1 }, { text: text + 's', count: 1 }] });
    expect(mergedGroups([g('b'), g('a'), g('c'), g('a')]).map((x) => x.text)).toEqual(['a', 'a', 'b', 'c']);
  });
  it('handles empty input', () => {
    expect(mergedGroups(undefined)).toEqual([]);
    expect(mergedGroups([])).toEqual([]);
  });
});

describe('themeViews', () => {
  const entries = [
    { id: '1', body: 'climate now', created_at: 1 },
    { id: '2', body: 'climate later', created_at: 2 },
    { id: '3', body: 'coffee', created_at: 3 },
    { id: '4', body: 'hidden climate', status: 'hidden', created_at: 4 },
    { id: '5', body: 'misc', status: 'visible', created_at: 5 },
    { id: '6', body: 'more climate', created_at: 6 },
  ];
  it('pairs themes with sample answers and counts the rest', () => {
    const v = themeViews([{ label: 'climate', keywords: ['now'], count: 4, ids: ['1', '2', 'gone', '6'] }], entries, 2);
    expect(v.themes).toEqual([{ label: 'climate', keywords: ['now'], count: 4, samples: ['climate now', 'climate later'] }]);
    expect(v.other).toBe(2); // coffee, misc (hidden one excluded)
  });
  it('tolerates missing fields', () => {
    expect(themeViews(undefined, undefined)).toEqual({ themes: [], other: 0 });
    // @ts-expect-error ids missing in malformed data
    expect(themeViews([{ label: 'x', count: 1 }], entries).themes[0]).toEqual({ label: 'x', keywords: [], count: 1, samples: [] });
  });
});

describe('export formats', () => {
  it('builds escaped URLs for every format', () => {
    expect(reportFormats.map((f) => f.format)).toEqual(['pdf', 'pptx', 'md', 'csv', 'xlsx']);
    expect(exportURL('abc', 'pdf')).toBe('/api/v1/presentations/abc/results/export/pdf');
    expect(exportURL('a/b?c', 'md')).toBe('/api/v1/presentations/a%2Fb%3Fc/results/export/md');
  });
});
