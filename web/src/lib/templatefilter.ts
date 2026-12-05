// Filtering and sorting in the templates dialog.
//
// Built-in and organisation templates are turned into one kind of card
// (with the facets the server derives from their slides), then filtered by
// search words, purpose, content, length, language, audience and source.
// Within one group of filters the choices are alternatives (any of them),
// except content and audience, where every chosen item must be present
// ("has a quiz and Q&A"). Nothing is stored: the filters live only as long
// as the dialog.

import type { GalleryTemplate, SlideType, Template, TemplateFacets } from './types';

export type TemplateSource = 'builtin' | 'org';

export interface TemplateCard {
  /** Unique across sources: "builtin:<id>" or "org:<id>". */
  key: string;
  source: TemplateSource;
  id: string;
  title: string;
  description: string;
  category: string;
  tags: string[];
  language: string;
  theme: string;
  font: string;
  /** The text on the thumbnail. */
  preview: string;
  featured: boolean;
  createdAt: number;
  publisher: string;
  mine: boolean;
  facets: TemplateFacets;
  /** Position in the source's own order (featured and newest first for the
   *  organisation, file order for the built-in ones). */
  order: number;
}

/** Content groups offered as filters, each with the slide types it covers;
 *  labels are translated as `tplf.content.<group>`. */
export const contentGroups: Record<string, SlideType[]> = {
  quiz: ['quiz'],
  poll: ['multiple_choice', 'image_choice', 'yes_no', 'pin'],
  wordcloud: ['word_cloud'],
  qa: ['qa'],
  open: ['open_text', 'quadrant_notes', 'fill_blanks'],
  scale: ['scale', 'nps', 'slider', 'before_after'],
  prioritise: ['ranking', 'points', 'best_worst', 'pairwise', 'matrix', 'categorize'],
  estimate: ['number', 'prediction'],
  form: ['form'],
  puzzle: ['crossword', 'bingo', 'word_search', 'jigsaw', 'sudoku', 'nonogram'],
  content: ['content', 'start', 'pause', 'end'],
};

export const lengthBuckets = ['short', 'medium', 'long'] as const;
export type LengthBucket = (typeof lengthBuckets)[number];

export const audienceFlags = ['scored', 'anonymous', 'self_paced', 'teams'] as const;
export type AudienceFlag = (typeof audienceFlags)[number];

export const sortOrders = ['default', 'title', 'shortest', 'longest', 'newest'] as const;
export type SortOrder = (typeof sortOrders)[number];

export interface TemplateFilters {
  query: string;
  categories: string[];
  content: string[];
  lengths: LengthBucket[];
  languages: string[];
  audience: AudienceFlag[];
  sources: TemplateSource[];
  sort: SortOrder;
}

export function emptyFilters(): TemplateFilters {
  return { query: '', categories: [], content: [], lengths: [], languages: [], audience: [], sources: [], sort: 'default' };
}

/** The number of chosen filters (search and sort not counted). */
export function activeFilters(f: TemplateFilters): number {
  return f.categories.length + f.content.length + f.lengths.length + f.languages.length + f.audience.length + f.sources.length;
}

/** Adds or removes `value` in a list of chosen filters (a new list). */
export function toggle<T>(list: T[], value: T): T[] {
  return list.includes(value) ? list.filter((x) => x !== value) : [...list, value];
}

/** Short (up to 10 minutes), medium (up to 30) or long. */
export function lengthOf(minutes: number): LengthBucket {
  return minutes <= 10 ? 'short' : minutes <= 30 ? 'medium' : 'long';
}

/** The content groups a template has slides of. */
export function contentOf(types: string[]): string[] {
  return Object.keys(contentGroups).filter((g) => contentGroups[g].some((t) => types.includes(t)));
}

const emptyFacets = (): TemplateFacets => ({ types: [], slides: 0, minutes: 1, scored: false, anonymous: false, self_paced: false, teams: false });

export function fromBuiltin(t: Template, order: number): TemplateCard {
  const p = t.presentation;
  return {
    key: 'builtin:' + t.id,
    source: 'builtin',
    id: t.id,
    title: p.title,
    description: '',
    category: t.meta?.category || 'other',
    tags: t.meta?.tags ?? [],
    language: p.settings.language || 'en',
    theme: p.settings.theme,
    font: p.settings.font,
    preview: p.title,
    featured: false,
    createdAt: 0,
    publisher: '',
    mine: false,
    facets: t.facets ?? { ...emptyFacets(), types: [...new Set(p.slides.map((s) => s.type))], slides: p.slides.length },
    order,
  };
}

export function fromGallery(g: GalleryTemplate, order: number): TemplateCard {
  return {
    key: 'org:' + g.id,
    source: 'org',
    id: g.id,
    title: g.title,
    description: g.description,
    category: g.category,
    tags: g.tags ?? [],
    language: g.language,
    theme: g.theme,
    font: g.font,
    preview: g.first_slide || g.title,
    featured: g.featured,
    createdAt: g.created_at,
    publisher: g.publisher_name,
    mine: g.mine,
    facets: g.facets ?? { ...emptyFacets(), types: g.types, slides: g.slides },
    order,
  };
}

export const fold = (s: string) => s.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();

/** Labels used by the search, so people can search in their own language. */
export interface SearchLabels {
  category: (c: string) => string;
  type: (t: string) => string;
  language: (l: string) => string;
}

function haystack(c: TemplateCard, l?: SearchLabels): string {
  const parts = [c.id, c.title, c.description, c.publisher, c.preview, c.category, c.language, c.theme, c.font, ...c.tags, ...c.facets.types];
  if (l) parts.push(l.category(c.category), l.language(c.language), ...c.facets.types.map(l.type));
  return fold(parts.filter(Boolean).join('\n'));
}

function matches(c: TemplateCard, f: TemplateFilters, words: string[], l?: SearchLabels): boolean {
  if (f.sources.length && !f.sources.includes(c.source)) return false;
  if (f.categories.length && !f.categories.includes(c.category)) return false;
  if (f.languages.length && !f.languages.includes(c.language)) return false;
  if (f.lengths.length && !f.lengths.includes(lengthOf(c.facets.minutes))) return false;
  if (f.content.length) {
    const has = contentOf(c.facets.types);
    if (!f.content.every((g) => has.includes(g))) return false;
  }
  if (!f.audience.every((a) => c.facets[a])) return false;
  if (words.length) {
    const hay = haystack(c, l);
    if (!words.every((w) => hay.includes(w))) return false;
  }
  return true;
}

const sourceRank = (c: TemplateCard) => (c.source === 'org' ? (c.featured ? 0 : 1) : 2);

/** Filters and sorts the cards. The default order puts featured
 *  organisation templates first, then the other organisation templates,
 *  then the built-in ones, each in its own order. */
export function filterCards(cards: TemplateCard[], f: TemplateFilters, labels?: SearchLabels, locale?: string): TemplateCard[] {
  const words = fold(f.query).split(/\s+/).filter(Boolean);
  const out = cards.filter((c) => matches(c, f, words, labels));
  const byDefault = (a: TemplateCard, b: TemplateCard) => sourceRank(a) - sourceRank(b) || a.order - b.order;
  const byTitle = (a: TemplateCard, b: TemplateCard) => a.title.localeCompare(b.title, locale, { sensitivity: 'base' }) || byDefault(a, b);
  const cmp: Record<SortOrder, (a: TemplateCard, b: TemplateCard) => number> = {
    default: byDefault,
    title: byTitle,
    shortest: (a, b) => a.facets.minutes - b.facets.minutes || byTitle(a, b),
    longest: (a, b) => b.facets.minutes - a.facets.minutes || byTitle(a, b),
    newest: (a, b) => b.createdAt - a.createdAt || byDefault(a, b),
  };
  return out.sort(cmp[f.sort] ?? byDefault);
}

/** The filter values that occur in `cards` (so the dialog offers no
 *  choice that can never match), in the order of `all`. */
export function present<T extends string>(all: readonly T[], cards: TemplateCard[], get: (c: TemplateCard) => string[]): T[] {
  const seen = new Set(cards.flatMap(get));
  return all.filter((x) => seen.has(x));
}
