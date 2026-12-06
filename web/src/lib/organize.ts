// Dashboard organisation: tag normalisation (mirrors internal/model/
// organize.go so the UI can validate before saving), parsing of the tag
// input and filtering of the presentation list.

import type { PresentationSummary } from './types';

export const organizeLimits = { folders: 100, folderName: 60, tags: 10, tagLength: 32 };

const INVISIBLE = /[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F-\u009F­​-‏‪-‮⁠-⁤⁦-⁯﻿]/g;
const EDGE = /^[\p{P}\p{S}\s]+|[\p{P}\p{S}\s]+$/gu;
const ALLOWED = /^[\p{L}\p{N}\p{Mn} ._-]+$/u;

export type TagError = 'empty' | 'long' | 'chars' | 'count';

/** Canonical form of a tag, or an error code. */
export function normalizeTag(raw: string): { tag: string } | { error: TagError } {
  const t = raw.replace(INVISIBLE, '').replace(/\s+/g, ' ').toLowerCase().replace(EDGE, '');
  if (!t) return { error: 'empty' };
  if ([...t].length > organizeLimits.tagLength) return { error: 'long' };
  if (!ALLOWED.test(t)) return { error: 'chars' };
  return { tag: t };
}

/**
 * Parses comma-separated tags from an input field into a sorted, de-duplicated
 * list, or returns the first problem.
 */
export function parseTags(input: string): { tags: string[] } | { error: TagError; tag?: string } {
  const out = new Set<string>();
  for (const part of input.split(',')) {
    if (!part.trim()) continue;
    const n = normalizeTag(part);
    if ('error' in n) return { error: n.error, tag: part.trim() };
    out.add(n.tag);
  }
  if (out.size > organizeLimits.tags) return { error: 'count' };
  return { tags: [...out].sort() };
}

/** Cleans a folder name like the server; '' means invalid. */
export function cleanFolderName(raw: string): string {
  const n = raw.replace(INVISIBLE, '').replace(/\s+/g, ' ').trim();
  return [...n].length > organizeLimits.folderName ? '' : n;
}

export interface ListFilter {
  /** Folder id, 'none' for unfiled, '' for all. */
  folder: string;
  tag: string;
  query: string;
}

/** Applies folder, tag and search filters to the dashboard list. */
export function filterPresentations(list: readonly PresentationSummary[], f: ListFilter): PresentationSummary[] {
  const q = f.query.trim().toLowerCase();
  const code = q.replace(/\s/g, '');
  return list.filter((p) => {
    if (f.folder === 'none' && p.folder_id) return false;
    if (f.folder && f.folder !== 'none' && p.folder_id !== f.folder) return false;
    const tags = p.tags ?? [];
    if (f.tag && !tags.includes(f.tag)) return false;
    if (!q) return true;
    return p.title.toLowerCase().includes(q) || (code !== '' && p.code.includes(code)) || tags.some((t) => t.includes(q));
  });
}

/** Tags in use with counts, sorted by name. */
export function tagCounts(list: readonly PresentationSummary[]): { tag: string; count: number }[] {
  const m = new Map<string, number>();
  for (const p of list) for (const t of p.tags ?? []) m.set(t, (m.get(t) ?? 0) + 1);
  return [...m].map(([tag, count]) => ({ tag, count })).sort((a, b) => (a.tag < b.tag ? -1 : a.tag > b.tag ? 1 : 0));
}

/**
 * The folder colour palette (mirrors internal/theme/folders.go). Every
 * theme defines --folder-<name> with at least 3:1 contrast on its
 * backgrounds; '' is no colour.
 */
export const folderColors = ['red', 'orange', 'yellow', 'green', 'teal', 'blue', 'purple', 'pink', 'gray'] as const;
export type FolderColor = (typeof folderColors)[number];

/** The CSS colour of a folder symbol, or undefined for none/unknown. */
export function folderColorVar(color: string | undefined): string | undefined {
  return color && (folderColors as readonly string[]).includes(color) ? `var(--folder-${color})` : undefined;
}

/** People and groups a presentation is shared with, or null when not shared. */
export type SharedText = { people: number; groups: number } | null;

/** How many people and groups a presentation is shared with (owner lists only). */
export function sharedWith(p: Pick<PresentationSummary, 'shared_users' | 'shared_groups'>): SharedText {
  const people = Math.max(0, p.shared_users ?? 0);
  const groups = Math.max(0, p.shared_groups ?? 0);
  return people || groups ? { people, groups } : null;
}

/** Formats a sharedWith() result with a translator. */
export function sharedLabel(s: NonNullable<SharedText>, tr: (key: string, params?: Record<string, string | number>) => string): string {
  const people = s.people ? tr('dash.sharedPeople', { count: s.people }) : '';
  const groups = s.groups ? tr('dash.sharedGroups', { count: s.groups }) : '';
  return tr('dash.sharedWith', { who: people && groups ? tr('dash.sharedBoth', { people, groups }) : people || groups });
}

/** The usage counter text of a presentation (live runs, not rehearsals). */
export function runsLabel(runs: number | undefined, tr: (key: string, params?: Record<string, string | number>) => string): string {
  return runs && runs > 0 ? tr('dash.runs', { count: runs }) : tr('dash.runsNone');
}
