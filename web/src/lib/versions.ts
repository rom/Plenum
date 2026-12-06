// Version history of a presentation (client side helpers). The server
// keeps the versions; see /api/v1/presentations/{id}/versions.

import { formatNumber } from './format';
import type { Presentation, SlideType } from './types';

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
