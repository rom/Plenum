// Pure helpers for Q&A moderation and opening hours. The server enforces
// everything; these only shape the UI.

import type { FollowStatus, LabelView, QuestionView, ReplyView, Settings } from './types';
import { locale } from './format';

export const followStatuses: FollowStatus[] = ['open', 'in_progress', 'answered', 'wont_answer'];

/** Where now lies relative to the Q&A opening hours. */
export type QAPhase = 'none' | 'before' | 'open' | 'after';

function ms(iso: string | undefined): number | null {
  if (!iso) return null;
  const t = Date.parse(iso);
  return Number.isFinite(t) ? t : null;
}

export function qaPhase(s: Partial<Settings> | undefined, now: number): QAPhase {
  const o = ms(s?.qa_opens_at);
  const c = ms(s?.qa_closes_at);
  if (o === null && c === null) return 'none';
  if (o !== null && now < o) return 'before';
  if (c !== null && now >= c) return 'after';
  return 'open';
}

/** Whether participants may ask and vote now (mirrors the server's gate). */
export function qaCanAsk(s: Partial<Settings> | undefined, now: number, active: boolean): boolean {
  if (!s?.qa_enabled) return false;
  const p = qaPhase(s, now);
  return p === 'open' || (p === 'none' && active);
}

/** Milliseconds until the opening hours next begin or end (null: never). */
export function nextBoundary(s: Partial<Settings> | undefined, now: number): number | null {
  const next = [ms(s?.qa_opens_at), ms(s?.qa_closes_at)].filter((t): t is number => t !== null && t > now);
  return next.length ? Math.min(...next) - now : null;
}

/** Formats a time in the reader's language and time zone. */
export function formatWhen(iso: string | undefined, lang: string, timeZone?: string): string {
  const t = ms(iso);
  if (t === null) return '';
  try {
    return new Intl.DateTimeFormat(locale(lang), { dateStyle: 'medium', timeStyle: 'short', timeZone }).format(t);
  } catch {
    return new Date(t).toISOString();
  }
}

/** The i18n key and parameters of the participant status line ("Questions open until …"). */
export function qaStatus(s: Partial<Settings> | undefined, now: number, lang: string, timeZone?: string): { key: string; params?: Record<string, string> } | null {
  switch (qaPhase(s, now)) {
    case 'none':
      return null;
    case 'before':
      return { key: 'qa.status.opens', params: { when: formatWhen(s?.qa_opens_at, lang, timeZone) } };
    case 'after':
      return { key: 'qa.status.closed' };
  }
  return s?.qa_closes_at ? { key: 'qa.status.openUntil', params: { when: formatWhen(s.qa_closes_at, lang, timeZone) } } : { key: 'qa.status.open' };
}

const pad = (n: number) => String(n).padStart(2, '0');

/** RFC 3339 → the value of an <input type="datetime-local"> in local time. */
export function toLocalInput(iso: string | undefined): string {
  const t = ms(iso);
  if (t === null) return '';
  const d = new Date(t);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** A datetime-local value (local time) → RFC 3339 in UTC ("" when empty or invalid). */
export function fromLocalInput(v: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/.exec(v.trim());
  if (!m) return '';
  const d = new Date(+m[1], +m[2] - 1, +m[3], +m[4], +m[5]);
  return Number.isNaN(d.getTime()) ? '' : d.toISOString().replace(/\.\d{3}Z$/, 'Z');
}

/** The effective follow-up status of a question. */
export function followupOf(q: Pick<QuestionView, 'followup' | 'status'>): FollowStatus {
  return q.followup ?? (q.status === 'answered' ? 'answered' : 'open');
}

/** Replies shown to an audience: public ones (participant frames carry no visibility). */
export function publicReplies(replies: ReplyView[] | undefined): ReplyView[] {
  return (replies ?? []).filter((r) => !r.visibility || r.visibility === 'public');
}

/** Someone questions can be assigned to (GET …/qa/assignees). */
export interface Person {
  id: string;
  name?: string;
  email?: string;
}

export interface QAFilter {
  label?: string;
  /** A user id, "none" for unassigned, or "" for anyone. */
  assignee?: string;
  /** A moderation status (visible, pending, hidden, answered) or "". */
  status?: string;
  followup?: FollowStatus | '';
  text?: string;
}

export function filterQuestions(qs: QuestionView[], f: QAFilter): QuestionView[] {
  const text = (f.text ?? '').trim().toLocaleLowerCase();
  return qs.filter(
    (q) =>
      (!f.label || (q.labels ?? []).includes(f.label)) &&
      (!f.assignee || (f.assignee === 'none' ? !q.assignee : q.assignee === f.assignee)) &&
      (!f.status || q.status === f.status) &&
      (!f.followup || followupOf(q) === f.followup) &&
      (!text || q.body.toLocaleLowerCase().includes(text) || (q.merged ?? []).some((m) => m.body.toLocaleLowerCase().includes(text))),
  );
}

/** Labels of a question in the presentation's order. */
export function labelsOf(q: QuestionView, labels: LabelView[] | undefined): LabelView[] {
  const ids = new Set(q.labels ?? []);
  return (labels ?? []).filter((l) => ids.has(l.id));
}

/** Counts per follow-up status, for the follow-up summary. */
export function followupCounts(qs: QuestionView[]): Record<FollowStatus, number> {
  const out: Record<FollowStatus, number> = { open: 0, in_progress: 0, answered: 0, wont_answer: 0 };
  for (const q of qs) if (q.status !== 'hidden') out[followupOf(q)]++;
  return out;
}

/** The colour palette offered for labels (the server validates the key and supplies the colours). */
export const labelColors = ['blue', 'green', 'purple', 'orange', 'red', 'teal', 'pink', 'yellow', 'gray'] as const;
