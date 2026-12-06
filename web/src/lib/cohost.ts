// Co-host console and the presenter's co-host line (pure helpers).
import type { CohostActivity, CohostCan, CohostPresence } from './types';

/** How often the co-host console says it is still open (the server forgets it after 45 s). */
export const COHOST_BEAT_MS = 15_000;

/** Marks Q&A and follow-up requests sent from the co-host console (activity line). */
export const cohostHeaders: Record<string, string> = { 'X-Plenum-Console': 'cohost' };

export const cohostBase = (id: string) => `/api/v1/presentations/${encodeURIComponent(id)}/cohost`;

/** Activity kinds the server reports (internal/live/cohost.go). */
export const activityKinds = [
  'replies_approved',
  'replies_hidden',
  'words_hidden',
  'words_shown',
  'questions_approved',
  'questions_answered',
  'questions_hidden',
  'questions_replied',
  'questions_pinned',
  'questions_merged',
  'questions_updated',
  'followup',
  'slide',
] as const;

/** The i18n message of one activity entry ("Anna approved 3 replies"). */
export function activityMessage(a: CohostActivity): { key: string; params: Record<string, string | number> } {
  const kind = (activityKinds as readonly string[]).includes(a.kind) ? a.kind : 'other';
  return { key: 'cohost.act.' + kind, params: { name: a.name || '—', count: a.count } };
}

/** A key that changes whenever the newest activity entry does (new or merged). */
export function activityKey(list: CohostActivity[] | undefined): string {
  const a = list?.at(-1);
  return a ? `${a.user_id}|${a.kind}|${a.count}|${a.at}` : '';
}

/** The newest entries first, at most n. */
export function recentActivity(list: CohostActivity[] | undefined, n = 5): CohostActivity[] {
  return (list ?? []).slice(-n).reverse();
}

/** Names of the co-hosts present, without the viewer (a co-host sees the others). */
export function presentNames(list: CohostPresence[] | undefined, me = ''): string[] {
  return (list ?? []).filter((p) => p.id !== me).map((p) => p.name || '—');
}

/** Which panels the console shows, in order. */
export type CohostPanel = 'replies' | 'qa' | 'slides';

export function cohostPanels(can: CohostCan | undefined, slideType: string | undefined): CohostPanel[] {
  const out: CohostPanel[] = [];
  if (can?.replies && slideTakesModeration(slideType)) out.push('replies');
  if (can?.qa) out.push('qa');
  if (can?.slides) out.push('slides');
  return out;
}

/** Whether a slide has replies, notes or words a co-host can moderate. */
export function slideTakesModeration(type: string | undefined): boolean {
  return type === 'open_text' || type === 'quadrant_notes' || type === 'prediction' || type === 'word_cloud';
}
