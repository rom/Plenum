import { describe, expect, it } from 'vitest';
import { galleryQuery, templateCategories } from '../src/lib/gallery';
import en from '../src/i18n/en.json';

describe('galleryQuery', () => {
  it('is empty without filters', () => {
    expect(galleryQuery({ query: '  ', category: '', language: '' })).toBe('');
  });
  it('encodes the filters and bounds the search', () => {
    expect(galleryQuery({ query: ' åsa & co ', category: 'quiz', language: 'sv' })).toBe('?q=%C3%A5sa+%26+co&category=quiz&language=sv');
    const q = new URLSearchParams(galleryQuery({ query: 'x'.repeat(300), category: '', language: '' }).slice(1));
    expect(q.get('q')?.length).toBe(100);
  });
  it('has a translated label for every category', () => {
    for (const c of templateCategories) expect((en as Record<string, string>)['gallery.cat.' + c]).toBeTruthy();
  });
});
