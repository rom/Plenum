// Version history of a presentation (client side helpers). The server
// keeps the versions; see /api/v1/presentations/{id}/versions.

import { formatNumber } from './format';
import type { Presentation, Slide, SlideType } from './types';

/** Counts of differences against the version before (or another version). */
export interface DiffSummary {
  added?: number;
  removed?: number;
  changed?: number;
  moved?: number;
  settings?: boolean;
  title?: boolean;
}

export interface VersionMeta {
  id: string;
  presentation_id: string;
  seq: number;
  kind: 'auto' | 'named';
  /** edit, session, import, before_restore, template or manual. */
  reason: string;
  name: string;
  author: string;
  author_id: string;
  revision: number;
  title: string;
  slides: number;
  size: number;
  summary: DiffSummary;
  saved_at: number;
  created_at: number;
}

export interface VersionList {
  versions: VersionMeta[];
  revision: number;
  limits: { enabled: boolean; max_auto: number; max_named: number };
}

export interface VersionDoc {
  version: VersionMeta;
  presentation: Pick<Presentation, 'title' | 'settings' | 'slides'>;
}

export type DiffKind = 'added' | 'removed' | 'changed' | 'moved';

export interface SlideDiff {
  kind: DiffKind;
  id: string;
  type: SlideType;
  title: string;
  /** 1-based positions; 0 when the slide is not in that version. */
  from: number;
  to: number;
  moved?: boolean;
}

export interface Diff {
  summary: DiffSummary;
  slides: SlideDiff[];
  setting_keys: string[];
  old_title: string;
  new_title: string;
}

/** Reasons of automatic versions that have a label (`versions.reason.<r>`). */
export const versionReasons = ['edit', 'session', 'import', 'before_restore', 'template', 'manual'];

/** The i18n key describing why a version exists. */
export function reasonKey(v: Pick<VersionMeta, 'reason'>): string {
  return 'versions.reason.' + (versionReasons.includes(v.reason) ? v.reason : 'edit');
}

/** One translatable part of a change summary: an i18n key and its count. */
export interface SummaryPart {
  key: string;
  count?: number;
}

/**
 * The parts of a change summary in a fixed order, as i18n keys under
 * `versions.sum.` (slide counts use plural forms). Empty when nothing
 * changed.
 */
export function summaryParts(s: DiffSummary | undefined): SummaryPart[] {
  if (!s) return [];
  const out: SummaryPart[] = [];
  for (const k of ['added', 'removed', 'changed', 'moved'] as const) {
    const n = s[k] ?? 0;
    if (n > 0) out.push({ key: 'versions.sum.' + k, count: n });
  }
  if (s.title) out.push({ key: 'versions.sum.title' });
  if (s.settings) out.push({ key: 'versions.sum.settings' });
  return out;
}

/** Whether a summary records any change. */
export function hasChanges(s: DiffSummary | undefined): boolean {
  return summaryParts(s).length > 0;
}

/** A byte size for people (KB with one decimal under 10). */
export function formatSize(bytes: number, lang = 'en'): string {
  const fmt = (n: number, d: number) => formatNumber(n, lang, d);
  if (bytes < 1024) return fmt(Math.max(0, bytes), 0) + ' B';
  const kb = bytes / 1024;
  if (kb < 1024) return fmt(kb, kb < 10 ? 1 : 0) + ' KB';
  const mb = kb / 1024;
  return fmt(mb, mb < 10 ? 1 : 0) + ' MB';
}

/** How many of the versions are named. */
export function namedCount(list: VersionMeta[]): number {
  return list.filter((v) => v.kind === 'named').length;
}

/** Whether another named version may be saved under the limits. */
export function canSaveNamed(list: VersionList | null): boolean {
  if (!list || !list.limits.enabled) return false;
  return namedCount(list.versions) < list.limits.max_named;
}

/** The i18n key of a slide difference kind (`versions.diff.<kind>`). */
export function diffKey(d: Pick<SlideDiff, 'kind'>): string {
  return 'versions.diff.' + d.kind;
}

/** Splits a comparison into its groups, in the order they are shown. */
export function groupDiff(d: Diff): Record<DiffKind, SlideDiff[]> {
  const out: Record<DiffKind, SlideDiff[]> = { added: [], removed: [], changed: [], moved: [] };
  for (const s of d.slides) out[s.kind]?.push(s);
  return out;
}

// ---------- slide history ----------

/** One version in the history of a slide (GET …/slides/{sid}/history). */
export interface SlideChange {
  version: VersionMeta;
  /** added (first seen or back again), changed or removed. */
  kind: 'added' | 'changed' | 'removed';
  /** The slide in that version; for "removed" its content before. */
  slide: Slide;
  /** 1-based position in that version (for "removed": where it was). */
  position: number;
  /** Id of the slide before it in that version ("" when first). */
  after: string;
}

export interface SlideHistory {
  slide_id: string;
  /** Whether the slide is in the presentation now. */
  current: boolean;
  changes: SlideChange[];
}

/** The i18n key of a slide history entry (`versions.slide.<kind>`). */
export function slideChangeKey(c: Pick<SlideChange, 'kind'>): string {
  return 'versions.slide.' + c.kind;
}

/** The id of the slide before `id` in `slides` ("" when first or missing). */
export function afterOf(slides: Pick<Slide, 'id'>[], id: string): string {
  const i = slides.findIndex((s) => s.id === id);
  return i > 0 ? slides[i - 1].id : '';
}

export interface RestoredSlide {
  slides: Slide[];
  /** Index of the restored slide. */
  index: number;
  /** True when the slide was not in the deck and was put back. */
  inserted: boolean;
}

/**
 * Puts a slide from a version back into `slides`: it replaces the slide
 * with the same id, or, when that slide was deleted since, goes back to its
 * former place: after the slide that preceded it (`after`), else at its
 * former 1-based `position` (clamped), at the start when it was first.
 */
export function restoreSlideInto(slides: Slide[], slide: Slide, after: string, position: number): RestoredSlide {
  const copy = structuredClone(slide);
  const out = slides.slice();
  const at = out.findIndex((s) => s.id === slide.id);
  if (at >= 0) {
    out[at] = copy;
    return { slides: out, index: at, inserted: false };
  }
  let index: number;
  const prev = after ? out.findIndex((s) => s.id === after) : -1;
  if (prev >= 0) index = prev + 1;
  else if (!after) index = 0;
  else index = Math.max(0, Math.min(out.length, Math.floor(position) - 1));
  out.splice(index, 0, copy);
  return { slides: out, index, inserted: true };
}
