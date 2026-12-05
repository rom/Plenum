import { describe, expect, it } from 'vitest';
import {
  activeFilters,
  audienceFlags,
  contentGroups,
  contentOf,
  emptyFilters,
  filterCards,
  fromBuiltin,
  fromGallery,
  lengthOf,
  present,
  toggle,
  type TemplateCard,
} from '../src/lib/templatefilter';
import { templateCategories } from '../src/lib/gallery';
import type { GalleryTemplate, Template, TemplateFacets } from '../src/lib/types';
import en from '../src/i18n/en.json';
import { readFileSync } from 'node:fs';

const facets = (x: Partial<TemplateFacets>): TemplateFacets => ({ types: [], slides: 3, minutes: 5, scored: false, anonymous: false, self_paced: false, teams: false, ...x });

function builtin(id: string, title: string, category: string, language: string, f: Partial<TemplateFacets>, tags: string[] = []): Template {
  return {
    id,
    presentation: { title, settings: { theme: 'aurora', font: 'inter', language }, slides: [] } as unknown as Template['presentation'],
    meta: { category, tags },
    facets: facets(f),
  };
}

function org(id: string, title: string, extra: Partial<GalleryTemplate> = {}): GalleryTemplate {
  return {
    id,
    title,
    description: '',
    category: 'meeting',
    language: 'sv',
    featured: false,
    publisher_name: 'Åsa',
    mine: false,
    created_at: 100,
    slides: 2,
    theme: 'dark',
    font: 'inter',
    first_slide: 'Hej',
    types: ['qa'],
    tags: [],
    facets: facets({ types: ['qa', 'scale'], minutes: 40, anonymous: true }),
    ...extra,
  };
}

const cards: TemplateCard[] = [
  ...[
    builtin('nordic-quiz', 'Nordic quiz', 'quiz', 'en', { types: ['content', 'quiz', 'leaderboard'], minutes: 8, scored: true }, ['trivia']),
    builtin('town-hall', 'Town hall Q&A', 'meeting', 'en', { types: ['qa', 'word_cloud'], minutes: 12, anonymous: true }),
    builtin('retro', 'Team retrospective', 'retrospective', 'da', { types: ['open_text', 'ranking'], minutes: 25, self_paced: true }),
    builtin('sports', 'Sports trivia', 'quiz', 'en', { types: ['quiz', 'crossword'], minutes: 35, scored: true, teams: true }),
  ].map(fromBuiltin),
  ...[org('o1', 'Ledningsmöte'), org('o2', 'Featured workshop', { featured: true, category: 'workshop', created_at: 50, facets: undefined, types: ['poll' as never] })].map(fromGallery),
];
const ids = (l: TemplateCard[]) => l.map((c) => c.id);

describe('template cards', () => {
  it('unifies built-in and organisation templates', () => {
    const b = cards[0];
    expect(b).toMatchObject({ key: 'builtin:nordic-quiz', source: 'builtin', category: 'quiz', language: 'en', tags: ['trivia'], preview: 'Nordic quiz' });
    const o = cards[4];
    expect(o).toMatchObject({ key: 'org:o1', source: 'org', publisher: 'Åsa', preview: 'Hej', createdAt: 100 });
    // Older servers without facets: derived from what the list has.
    expect(cards[5].facets).toMatchObject({ types: ['poll'], slides: 2, minutes: 1 });
    const bare = fromBuiltin({ id: 'x', presentation: { title: 'X', settings: { theme: 't', font: 'f' }, slides: [{ type: 'quiz' }, { type: 'quiz' }] } as unknown as Template['presentation'] }, 0);
    expect(bare).toMatchObject({ category: 'other', language: 'en', tags: [] });
    expect(bare.facets.types).toEqual(['quiz']);
    expect(fromGallery({ ...org('z', 'Z'), first_slide: '', tags: undefined }, 0)).toMatchObject({ preview: 'Z', tags: [] });
  });
});

describe('filterCards', () => {
  it('shows everything by default, organisation (featured first) then built-in', () => {
    expect(ids(filterCards(cards, emptyFilters()))).toEqual(['o2', 'o1', 'nordic-quiz', 'town-hall', 'retro', 'sports']);
  });
  it('searches title, tags, publisher and localised labels, accent-insensitive', () => {
    const f = { ...emptyFilters(), query: 'TRIVIA' };
    expect(ids(filterCards(cards, f))).toEqual(['nordic-quiz', 'sports']);
    expect(ids(filterCards(cards, { ...f, query: 'ledningsmote' }))).toEqual(['o1']);
    expect(ids(filterCards(cards, { ...f, query: 'asa' }))).toEqual(['o2', 'o1']);
    const labels = { category: (c: string) => 'cat-' + c, type: (x: string) => 'Ordmoln' + x, language: (l: string) => (l === 'da' ? 'Dansk' : l) };
    expect(ids(filterCards(cards, { ...f, query: 'dansk' }, labels))).toEqual(['retro']);
    expect(ids(filterCards(cards, { ...f, query: 'cat-retrospective' }, labels))).toEqual(['retro']);
    expect(ids(filterCards(cards, { ...f, query: 'dansk quiz' }, labels))).toEqual([]);
  });
  it('purpose, language, length and source are alternatives', () => {
    expect(ids(filterCards(cards, { ...emptyFilters(), categories: ['quiz', 'retrospective'] }))).toEqual(['nordic-quiz', 'retro', 'sports']);
    expect(ids(filterCards(cards, { ...emptyFilters(), languages: ['da', 'sv'] }))).toEqual(['o2', 'o1', 'retro']);
    expect(ids(filterCards(cards, { ...emptyFilters(), lengths: ['short'] }))).toEqual(['o2', 'nordic-quiz']);
    expect(ids(filterCards(cards, { ...emptyFilters(), lengths: ['medium', 'long'] }))).toEqual(['o1', 'town-hall', 'retro', 'sports']);
    expect(ids(filterCards(cards, { ...emptyFilters(), sources: ['org'] }))).toEqual(['o2', 'o1']);
    expect(ids(filterCards(cards, { ...emptyFilters(), sources: ['builtin'], categories: ['meeting'] }))).toEqual(['town-hall']);
  });
  it('content and audience need every chosen item', () => {
    expect(ids(filterCards(cards, { ...emptyFilters(), content: ['quiz'] }))).toEqual(['nordic-quiz', 'sports']);
    expect(ids(filterCards(cards, { ...emptyFilters(), content: ['quiz', 'puzzle'] }))).toEqual(['sports']);
    expect(ids(filterCards(cards, { ...emptyFilters(), content: ['qa'] }))).toEqual(['o1', 'town-hall']);
    expect(ids(filterCards(cards, { ...emptyFilters(), audience: ['anonymous'] }))).toEqual(['o1', 'town-hall']);
    expect(ids(filterCards(cards, { ...emptyFilters(), audience: ['scored', 'teams'] }))).toEqual(['sports']);
    expect(ids(filterCards(cards, { ...emptyFilters(), audience: ['self_paced'] }))).toEqual(['retro']);
  });
  it('sorts', () => {
    const s = (sort: ReturnType<typeof emptyFilters>['sort']) => ids(filterCards(cards, { ...emptyFilters(), sort }, undefined, 'en'));
    expect(s('title')).toEqual(['o2', 'o1', 'nordic-quiz', 'sports', 'retro', 'town-hall']);
    expect(s('shortest')).toEqual(['o2', 'nordic-quiz', 'town-hall', 'retro', 'sports', 'o1']);
    expect(s('longest')).toEqual(['o1', 'sports', 'retro', 'town-hall', 'nordic-quiz', 'o2']);
    expect(s('newest')).toEqual(['o1', 'o2', 'nordic-quiz', 'town-hall', 'retro', 'sports']);
    expect(ids(filterCards(cards, { ...emptyFilters(), sort: 'bogus' as never }))).toEqual(s('default'));
  });
  it('does not change the input', () => {
    const copy = [...cards];
    filterCards(cards, { ...emptyFilters(), sort: 'title' });
    expect(cards).toEqual(copy);
  });
});

describe('helpers', () => {
  it('buckets the running time', () => {
    expect([1, 10, 11, 30, 31, 600].map(lengthOf)).toEqual(['short', 'short', 'medium', 'medium', 'long', 'long']);
  });
  it('maps slide types to content groups', () => {
    expect(contentOf(['quiz', 'word_cloud', 'leaderboard'])).toEqual(['quiz', 'wordcloud']);
    expect(contentOf([])).toEqual([]);
  });
  it('covers every slide type except the leaderboard', () => {
    const src = readFileSync(new URL('../src/lib/types.ts', import.meta.url), 'utf8');
    const union = src.slice(src.indexOf('export type SlideType ='), src.indexOf(';', src.indexOf('export type SlideType =')));
    const all = [...union.matchAll(/'([a-z_]+)'/g)].map((m) => m[1]);
    const grouped = Object.values(contentGroups).flat();
    for (const t of all) if (t !== 'leaderboard') expect(grouped, t).toContain(t);
    for (const t of grouped) expect(all, t).toContain(t);
  });
  it('counts and toggles filters', () => {
    const f = { ...emptyFilters(), query: 'x', categories: ['quiz'], audience: [...audienceFlags] };
    expect(activeFilters(f)).toBe(5);
    expect(activeFilters(emptyFilters())).toBe(0);
    expect(toggle(['a', 'b'], 'a')).toEqual(['b']);
    expect(toggle(['a'], 'c')).toEqual(['a', 'c']);
  });
  it('offers only values that occur', () => {
    expect(present(templateCategories, cards, (c) => [c.category])).toEqual(['meeting', 'quiz', 'retrospective', 'workshop']);
  });
  it('has a translated label for every filter value', () => {
    const d = en as Record<string, string>;
    for (const g of Object.keys(contentGroups)) expect(d['tplf.content.' + g], g).toBeTruthy();
    for (const a of audienceFlags) expect(d['tplf.audience.' + a], a).toBeTruthy();
    for (const l of ['short', 'medium', 'long']) expect(d['tplf.length.' + l], l).toBeTruthy();
    for (const s of ['default', 'title', 'shortest', 'longest', 'newest']) expect(d['tplf.sort.' + s], s).toBeTruthy();
  });
});
