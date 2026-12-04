// The content catalogue (client side helpers): search queries, inserting
// catalogue slides into a deck, and the per-participant question order of
// self-paced presentations.
import type { CatalogueItem, Slide } from './types';
import { isInteractive, seededShuffle } from './slides';

export const catalogueKinds = ['question', 'slide', 'quiz', 'template'] as const;
export const catalogueStatuses = ['draft', 'review', 'approved', 'retired'] as const;
export const catalogueScopes = ['personal', 'unit', 'org'] as const;
export const catalogueSorts = ['relevance', 'recent', 'used', 'title'] as const;
/** Quality flags of question statistics; labels are `catalogue.flag.<name>`. */
export const statFlags = ['small_sample', 'too_easy', 'too_hard', 'ambiguous', 'low_discrimination'] as const;

export const maxDifficulty = 5;

type Tr = (key: string, params?: Record<string, string | number>) => string;

/**
 * An item's status line: "Approved · version 2", or with an approved
 * earlier version "In review · version 3 (version 2 is approved)". The
 * approved version is only mentioned when it is not the one shown.
 */
export function statusLine(item: Pick<CatalogueItem, 'status' | 'version' | 'approved_version'>, tr: Tr): string {
  const status = tr('catalogue.status.' + item.status);
  const approved = item.approved_version;
  if (approved && !(item.status === 'approved' && approved === item.version)) {
    return tr('catalogue.statusLineApproved', { status, version: item.version, approved });
  }
  return tr('catalogue.statusLine', { status, version: item.version });
}
export const pageSize = 20;

export interface CatalogueFilter {
  q?: string;
  kind?: string;
  slideType?: string;
  quizKind?: string;
  language?: string;
  topic?: string;
  difficulty?: number;
  status?: string;
  scope?: string;
  owner?: string;
  tags?: string[];
  sort?: string;
  offset?: number;
  limit?: number;
  /** Only what the caller may insert (approved, when the organisation says so). */
  usable?: boolean;
}

/** The query string for GET /api/v1/catalogue ("" when unfiltered). */
export function catalogueQuery(f: CatalogueFilter): string {
  const p = new URLSearchParams();
  const q = (f.q ?? '').trim().slice(0, 200);
  if (q) p.set('q', q);
  const put = (k: string, v: string | undefined) => {
    if (v) p.set(k, v);
  };
  put('kind', f.kind);
  put('slide_type', f.slideType);
  put('quiz_kind', f.quizKind);
  put('language', f.language);
  put('topic', f.topic?.trim());
  if (f.difficulty && f.difficulty > 0 && f.difficulty <= maxDifficulty) p.set('difficulty', String(f.difficulty));
  put('status', f.status);
  put('scope', f.scope);
  put('owner', f.owner);
  const tags = (f.tags ?? []).map((x) => x.trim()).filter(Boolean);
  if (tags.length) p.set('tags', tags.join(','));
  if (f.sort && f.sort !== 'relevance') p.set('sort', f.sort);
  if (f.offset && f.offset > 0) p.set('offset', String(Math.floor(f.offset)));
  if (f.limit && f.limit > 0) p.set('limit', String(Math.floor(f.limit)));
  if (f.usable) p.set('usable', '1');
  const s = p.toString();
  return s ? '?' + s : '';
}

/** Splits a comma separated tag field ("geo, capitals") into tags. */
export function parseTags(s: string): string[] {
  const out: string[] = [];
  for (const raw of s.split(/[,;]/)) {
    const v = raw.trim().toLowerCase().replace(/\s+/g, ' ');
    if (v && !out.includes(v)) out.push(v);
  }
  return out;
}

/**
 * Inserts slides after index `after` (-1: at the start) and returns the
 * new list and the index of the first inserted slide.
 */
export function insertAfter(slides: Slide[], after: number, add: Slide[]): { slides: Slide[]; index: number } {
  const at = Math.max(0, Math.min(after + 1, slides.length));
  return { slides: [...slides.slice(0, at), ...add, ...slides.slice(at)], index: at };
}

/**
 * Replaces the slide with the same id as `next` (updating a catalogue
 * slide to a newer version); the list is unchanged when there is none.
 */
export function replaceSlide(slides: Slide[], next: Slide): Slide[] {
  return slides.map((s) => (s.id === next.id ? next : s));
}

/** Whether a self-paced deck may shuffle its questions (no skip logic). */
export function canShuffleQuestions(slides: Slide[]): boolean {
  return !slides.some((s) => (s.branching?.rules?.length ?? 0) > 0 || !!s.branching?.otherwise);
}

/**
 * The participant's own order of a self-paced path: questions swap places
 * among themselves (seeded on the participant, so the order survives a
 * reload), content slides stay where they are. Answers keep the canonical
 * slide ids.
 */
export function questionOrder(path: string[], slides: Slide[], participant: string): string[] {
  if (!participant || path.length < 2) return path;
  const byID = new Map(slides.map((s) => [s.id, s]));
  const isQ = (id: string) => {
    const s = byID.get(id);
    return !!s && isInteractive(s.type);
  };
  const qs = path.filter(isQ);
  if (qs.length < 2) return path;
  const mixed = seededShuffle(qs, `${participant}\0order`);
  let k = 0;
  return path.map((id) => (isQ(id) ? mixed[k++] : id));
}

/** Percentages for statistics ("–" when unknown). */
export function pct(v: number | undefined): string {
  return v === undefined || v === null || Number.isNaN(v) ? '–' : `${Math.round(v)} %`;
}

/** Seconds with one decimal from milliseconds ("–" when unknown). */
export function seconds(ms: number | undefined): string {
  return ms === undefined || ms === null ? '–' : (ms / 1000).toFixed(1);
}

/** Whether the item has an approved version newer than the slide's. */
export function newerApproved(item: Pick<CatalogueItem, 'approved_version' | 'status'>, version: number): boolean {
  return item.status !== 'retired' && item.approved_version > version;
}

type Translatable = Pick<CatalogueItem, 'id' | 'language' | 'can_use' | 'translations'>;

/**
 * The id of the version of an item to insert into a presentation in
 * `lang`: the item itself when it is in that language (or has no usable
 * translation in it), otherwise its usable translation.
 */
export function versionFor(item: Translatable, lang: string): string {
  if (!lang || item.language === lang) return item.id;
  const tr = (item.translations ?? []).find((x) => x.language === lang && x.can_use);
  return tr ? tr.id : item.id;
}

/**
 * The ids to insert for the selected items: with `lang`, each one swapped
 * for its version in that language; the same content picked in several
 * languages is inserted once. Unknown ids are kept as they are.
 */
export function insertIDs(selected: string[], known: Map<string, Translatable>, lang = ''): string[] {
  const out: string[] = [];
  for (const id of selected) {
    const it = known.get(id);
    const v = it && lang ? versionFor(it, lang) : id;
    if (!out.includes(v)) out.push(v);
  }
  return out;
}

/** The languages an item also exists in, in the order of `order`. */
export function otherLanguages(item: Pick<CatalogueItem, 'translations'>, order: readonly string[]): string[] {
  const have = new Set((item.translations ?? []).map((x) => x.language));
  return order.filter((l) => have.has(l));
}
