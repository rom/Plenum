import { describe, expect, it } from 'vitest';
import en from '../src/i18n/en.json';
import type { Slide } from '../src/lib/types';
import { afterOf, canSaveNamed, diffKey, formatSize, groupDiff, hasChanges, namedCount, reasonKey, restoreSlideInto, slideChangeKey, summaryParts, versionReasons, type Diff, type VersionList, type VersionMeta } from '../src/lib/versions';

const dict = en as Record<string, string>;

function meta(over: Partial<VersionMeta> = {}): VersionMeta {
  return {
    id: 'v1', presentation_id: 'p', seq: 1, kind: 'auto', reason: 'edit', name: '', author: 'Ada', author_id: 'u', revision: 1,
    title: 'Deck', slides: 2, size: 100, summary: {}, saved_at: 0, created_at: 0, ...over,
  };
}

describe('version labels', () => {
  it('has a translated label for every reason and falls back for unknown ones', () => {
    for (const r of versionReasons) expect(dict[reasonKey({ reason: r })]).toBeTruthy();
    expect(reasonKey({ reason: 'future' })).toBe('versions.reason.edit');
  });
  it('has translated diff kinds', () => {
    for (const k of ['added', 'removed', 'changed', 'moved'] as const) expect(dict[diffKey({ kind: k })]).toBeTruthy();
  });
});

describe('summaryParts', () => {
  it('lists counts in a fixed order, then title and settings', () => {
    expect(summaryParts({ moved: 1, added: 2, settings: true, title: true, removed: 0 })).toEqual([
      { key: 'versions.sum.added', count: 2 },
      { key: 'versions.sum.moved', count: 1 },
      { key: 'versions.sum.title' },
      { key: 'versions.sum.settings' },
    ]);
  });
  it('is empty without changes', () => {
    expect(summaryParts(undefined)).toEqual([]);
    expect(summaryParts({})).toEqual([]);
    expect(hasChanges({})).toBe(false);
    expect(hasChanges({ changed: 1 })).toBe(true);
  });
  it('every part has plural or plain translations', () => {
    for (const p of summaryParts({ added: 1, removed: 1, changed: 1, moved: 1, title: true, settings: true })) {
      if (p.count !== undefined) {
        expect(dict[p.key + '.one']).toContain('{count}');
        expect(dict[p.key + '.other']).toContain('{count}');
      } else expect(dict[p.key]).toBeTruthy();
    }
  });
});

describe('formatSize', () => {
  it('uses bytes, kilobytes and megabytes', () => {
    expect(formatSize(-5)).toBe('0 B');
    expect(formatSize(512)).toBe('512 B');
    expect(formatSize(1536)).toBe('1.5 KB');
    expect(formatSize(200 * 1024)).toBe('200 KB');
    expect(formatSize(3.25 * 1024 * 1024)).toBe('3.3 MB');
    expect(formatSize(50 * 1024 * 1024)).toBe('50 MB');
    expect(formatSize(1536, 'sv')).toBe('1,5 KB');
  });
});

describe('named limits', () => {
  const list = (n: number, max: number, enabled = true): VersionList => ({
    versions: [meta({ kind: 'named' }), meta({ id: 'v2' }), ...Array.from({ length: n - 1 }, (_, i) => meta({ id: 'n' + i, kind: 'named' }))],
    revision: 3,
    limits: { enabled, max_auto: 50, max_named: max },
  });
  it('counts named versions and checks the limit', () => {
    expect(namedCount(list(2, 3).versions)).toBe(2);
    expect(canSaveNamed(list(2, 3))).toBe(true);
    expect(canSaveNamed(list(3, 3))).toBe(false);
    expect(canSaveNamed(list(1, 3, false))).toBe(false);
    expect(canSaveNamed(null)).toBe(false);
  });
});

describe('groupDiff', () => {
  it('groups slide differences by kind', () => {
    const d: Diff = {
      summary: { added: 1, removed: 1 },
      slides: [
        { kind: 'added', id: 'a', type: 'content', title: 'A', from: 0, to: 1 },
        { kind: 'changed', id: 'b', type: 'content', title: 'B', from: 2, to: 2 },
        { kind: 'removed', id: 'c', type: 'content', title: 'C', from: 3, to: 0 },
      ],
      setting_keys: [],
      old_title: 'x',
      new_title: 'x',
    };
    const g = groupDiff(d);
    expect(g.added.map((s) => s.id)).toEqual(['a']);
    expect(g.changed.map((s) => s.id)).toEqual(['b']);
    expect(g.removed.map((s) => s.id)).toEqual(['c']);
    expect(g.moved).toEqual([]);
  });
});

describe('slide history', () => {
  const sl = (id: string, title = id) => ({ id, type: 'content', title }) as Slide;
  it('labels every kind', () => {
    for (const k of ['added', 'changed', 'removed'] as const) expect(dict[slideChangeKey({ kind: k })]).toBeTruthy();
  });
  it('finds the slide before', () => {
    const s = [sl('a'), sl('b'), sl('c')];
    expect(afterOf(s, 'b')).toBe('a');
    expect(afterOf(s, 'a')).toBe('');
    expect(afterOf(s, 'x')).toBe('');
  });
  it('replaces a slide that is still there', () => {
    const s = [sl('a'), sl('b'), sl('c')];
    const old = sl('b', 'Old B');
    const r = restoreSlideInto(s, old, 'a', 2);
    expect(r).toMatchObject({ index: 1, inserted: false });
    expect(r.slides.map((x) => x.title)).toEqual(['a', 'Old B', 'c']);
    expect(r.slides[1]).not.toBe(old);
    expect(s[1].title).toBe('b');
  });
  it('re-inserts a deleted slide after its former neighbour', () => {
    const s = [sl('c'), sl('a'), sl('d')];
    const r = restoreSlideInto(s, sl('b'), 'a', 2);
    expect(r).toMatchObject({ index: 2, inserted: true });
    expect(r.slides.map((x) => x.id)).toEqual(['c', 'a', 'b', 'd']);
  });
  it('falls back to the former position, or the start when it was first', () => {
    const s = [sl('c'), sl('d')];
    expect(restoreSlideInto(s, sl('b'), 'gone', 2).slides.map((x) => x.id)).toEqual(['c', 'b', 'd']);
    expect(restoreSlideInto(s, sl('b'), 'gone', 9).index).toBe(2);
    expect(restoreSlideInto(s, sl('b'), 'gone', 0).index).toBe(0);
    expect(restoreSlideInto(s, sl('b'), '', 3).slides.map((x) => x.id)).toEqual(['b', 'c', 'd']);
    expect(restoreSlideInto([], sl('b'), 'x', 4)).toMatchObject({ index: 0, inserted: true });
  });
});
