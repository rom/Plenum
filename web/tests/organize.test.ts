import { describe, expect, it } from 'vitest';
import { cleanFolderName, filterPresentations, normalizeTag, organizeLimits, parseTags, tagCounts } from '../src/lib/organize';
import type { PresentationSummary } from '../src/lib/types';

describe('normalizeTag', () => {
  it('normalises like the server', () => {
    const cases: [string, string][] = [
      ['  Workshop  ', 'workshop'],
      ['Team\tA B', 'team a b'],
      ['​hr‍', 'hr'],
      ['#planning!', 'planning'],
      ['<script>', 'script'],
      ['ÅÄÖ möte', 'åäö möte'],
      ['ÆØÅ', 'æøå'],
      ['v1.2_beta', 'v1.2_beta'],
      ['Q1-2026', 'q1-2026'],
      ['ö'.repeat(organizeLimits.tagLength), 'ö'.repeat(organizeLimits.tagLength)],
    ];
    for (const [input, want] of cases) expect(normalizeTag(input)).toEqual({ tag: want });
  });
  it('rejects empty, long and odd tags', () => {
    expect(normalizeTag('   ')).toEqual({ error: 'empty' });
    expect(normalizeTag('!!!')).toEqual({ error: 'empty' });
    expect(normalizeTag('x'.repeat(organizeLimits.tagLength + 1))).toEqual({ error: 'long' });
    expect(normalizeTag('a/b')).toEqual({ error: 'chars' });
    expect(normalizeTag('a<b')).toEqual({ error: 'chars' });
    expect(normalizeTag('party 🎉 time')).toEqual({ error: 'chars' });
  });
});

describe('parseTags', () => {
  it('splits, de-duplicates and sorts', () => {
    expect(parseTags('Workshop, hr ,HR,, möte')).toEqual({ tags: ['hr', 'möte', 'workshop'] });
    expect(parseTags('')).toEqual({ tags: [] });
  });
  it('reports the first problem and the count limit', () => {
    expect(parseTags('ok, a/b')).toEqual({ error: 'chars', tag: 'a/b' });
    expect(parseTags('a,b,c,d,e,f,g,h,i,j,k')).toEqual({ error: 'count' });
    expect(parseTags('a,b,c,d,e,f,g,h,i,j,J')).toEqual({ tags: ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'i', 'j'] });
  });
});

describe('cleanFolderName', () => {
  it('collapses whitespace and enforces the length', () => {
    expect(cleanFolderName('  Möten ​  2026\n')).toBe('Möten 2026');
    expect(cleanFolderName('å'.repeat(60))).toBe('å'.repeat(60));
    expect(cleanFolderName('å'.repeat(61))).toBe('');
    expect(cleanFolderName(' \t ')).toBe('');
  });
});

const p = (title: string, code: string, folder_id?: string, tags?: string[]): PresentationSummary => ({
  id: title, title, code, owner_id: 'u', slides: 1, theme: 'light', updated_at: 0, created_at: 0, archived: false, live: false, online: 0, folder_id, tags,
});

describe('filterPresentations', () => {
  const list = [p('Alpha', '123456', 'f1', ['hr']), p('Beta', '654321', 'f1', ['workshop', 'hr']), p('Gamma', '111222'), p('Delta', '999888', undefined, ['q1'])];
  const names = (l: PresentationSummary[]) => l.map((x) => x.title).join(',');
  it('filters by folder, unfiled, tag and search', () => {
    expect(names(filterPresentations(list, { folder: '', tag: '', query: '' }))).toBe('Alpha,Beta,Gamma,Delta');
    expect(names(filterPresentations(list, { folder: 'f1', tag: '', query: '' }))).toBe('Alpha,Beta');
    expect(names(filterPresentations(list, { folder: 'none', tag: '', query: '' }))).toBe('Gamma,Delta');
    expect(names(filterPresentations(list, { folder: '', tag: 'hr', query: '' }))).toBe('Alpha,Beta');
    expect(names(filterPresentations(list, { folder: 'f1', tag: 'workshop', query: '' }))).toBe('Beta');
    expect(names(filterPresentations(list, { folder: '', tag: '', query: 'ALP' }))).toBe('Alpha');
    expect(names(filterPresentations(list, { folder: '', tag: '', query: '111 222' }))).toBe('Gamma');
    expect(names(filterPresentations(list, { folder: '', tag: '', query: 'work' }))).toBe('Beta');
    expect(names(filterPresentations(list, { folder: '', tag: '', query: '   ' }))).toBe('Alpha,Beta,Gamma,Delta');
    expect(names(filterPresentations(list, { folder: 'nope', tag: '', query: '' }))).toBe('');
  });
  it('counts tags', () => {
    expect(tagCounts(list)).toEqual([
      { tag: 'hr', count: 2 },
      { tag: 'q1', count: 1 },
      { tag: 'workshop', count: 1 },
    ]);
    expect(tagCounts([p('Z', '1', undefined, ['b', 'a']), p('Y', '2', undefined, ['a'])])).toEqual([
      { tag: 'a', count: 2 },
      { tag: 'b', count: 1 },
    ]);
  });
});
