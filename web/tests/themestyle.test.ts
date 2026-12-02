import { describe, expect, it } from 'vitest';
import { baseStyle, filterTemplates, themeStyleChanges, type TemplateLike } from '../src/lib/themestyle';

const futuristic = { font: 'orbitron', frame: 'glass' };
const cinematic = { font: 'oswald', frame: 'none', layout: 'focus' };

describe('themeStyleChanges', () => {
  it('applies a theme suggestion over the defaults', () => {
    expect(themeStyleChanges({ ...baseStyle }, undefined, futuristic)).toEqual({ font: 'orbitron', frame: 'glass' });
    expect(themeStyleChanges({}, { font: 'inter' }, cinematic)).toEqual({ font: 'oswald', layout: 'focus' });
  });
  it('replaces the previous theme suggestion', () => {
    const cur = { font: 'orbitron', frame: 'glass', layout: 'classic' };
    expect(themeStyleChanges(cur, futuristic, cinematic)).toEqual({ font: 'oswald', frame: 'none', layout: 'focus' });
  });
  it('falls back to the defaults for a theme without suggestions', () => {
    const cur = { font: 'oswald', frame: 'none', layout: 'focus' };
    expect(themeStyleChanges(cur, cinematic, {})).toEqual({ font: 'inter', layout: 'classic' });
    expect(themeStyleChanges(cur, cinematic, undefined)).toEqual({ font: 'inter', layout: 'classic' });
  });
  it('keeps values the user chose', () => {
    const cur = { font: 'lora', frame: 'polaroid', layout: 'split' };
    expect(themeStyleChanges(cur, undefined, futuristic)).toEqual({});
    expect(themeStyleChanges(cur, futuristic, cinematic)).toEqual({});
  });
  it('keeps pinned values even when they look like defaults', () => {
    expect(themeStyleChanges({ ...baseStyle }, undefined, cinematic, ['font', 'layout'])).toEqual({});
    expect(themeStyleChanges({ ...baseStyle }, undefined, futuristic, ['frame'])).toEqual({ font: 'orbitron' });
  });
});

describe('filterTemplates', () => {
  const tpl = (id: string, title: string, theme: string, types: string[], language = 'en'): TemplateLike => ({
    id,
    presentation: { title, settings: { theme, font: 'inter', language }, slides: types.map((type) => ({ type })) },
  });
  const list = [
    tpl('retro-trivia', '80s Team Trivia', 'retro', ['quiz', 'leaderboard']),
    tpl('gallery-feedback', 'Exhibition feedback', 'gallery', ['scale', 'open_text']),
    tpl('classroom-checkin', 'Lektionsstart', 'spring', ['word_cloud'], 'sv'),
  ];
  it('returns everything for an empty query', () => {
    expect(filterTemplates(list, '  ')).toBe(list);
  });
  it('matches every word across title, id, theme and types', () => {
    expect(filterTemplates(list, 'trivia').map((x) => x.id)).toEqual(['retro-trivia']);
    expect(filterTemplates(list, 'GALLERY scale').map((x) => x.id)).toEqual(['gallery-feedback']);
    expect(filterTemplates(list, 'quiz gallery')).toEqual([]);
    expect(filterTemplates(list, 'sv').map((x) => x.id)).toEqual(['classroom-checkin']);
  });
  it('is accent-insensitive and searches localised type names', () => {
    expect(filterTemplates(list, 'exhibitión').length).toBe(1);
    const label = (t: string) => ({ word_cloud: 'Ordmoln' })[t] ?? t;
    expect(filterTemplates(list, 'ordmoln', label).map((x) => x.id)).toEqual(['classroom-checkin']);
  });
});
