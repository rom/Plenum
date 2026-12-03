// "Ask follow-up" from the presenter console and the phone remote: the
// dialog's draft, its validation, prefilling from an AI suggestion and the
// insert request. The server does the real work (an idempotent "insert
// slide after X" that merges with concurrent edits, see
// internal/server/followup.go); this module keeps the client side pure so
// it is unit-tested.

import { ApiError, type Api } from './api';
import type { AIFollowUp, AIMeta } from './ai';
import type { Presentation, PresenterFrame, Slide } from './types';

export type FollowUpType = 'multiple_choice' | 'open_text';
export const followUpTypes: FollowUpType[] = ['multiple_choice', 'open_text'];

export const MIN_OPTIONS = 2;
export const MAX_OPTIONS = 8;
export const MAX_TITLE = 300;
export const MAX_OPTION = 200;

export interface FollowUpDraft {
  type: FollowUpType;
  title: string;
  options: string[];
  /** Multiple choice: participants may pick several options. */
  multiSelect: boolean;
  /** Open text: answers per participant (1–10). */
  maxEntries: number;
  /** Go to the new slide and open voting. */
  activate: boolean;
}

/** Where a prefilled draft came from (kept to audit AI-assisted inserts). */
export interface DraftOrigin {
  source: 'ai' | 'fallback';
  provider?: string;
  /** The draft as suggested, to tell whether the presenter edited it. */
  draft: FollowUpDraft;
}

export function emptyDraft(type: FollowUpType = 'multiple_choice'): FollowUpDraft {
  return { type, title: '', options: ['', ''], multiSelect: false, maxEntries: 3, activate: true };
}

export interface DraftError {
  /** "title", "options" or "options.<index>". */
  field: string;
  /** i18n key of the message. */
  key: string;
}

const clean = (s: string, max: number) => s.replace(/\s+/g, ' ').trim().slice(0, max);

/** Checks a draft as the server will; an empty list means it can be sent. */
export function validateDraft(d: FollowUpDraft): DraftError[] {
  const errs: DraftError[] = [];
  if (!clean(d.title, MAX_TITLE)) errs.push({ field: 'title', key: 'followup.errTitle' });
  if (d.type === 'multiple_choice') {
    if (d.options.length < MIN_OPTIONS || d.options.length > MAX_OPTIONS) errs.push({ field: 'options', key: 'followup.errOptions' });
    const seen = new Set<string>();
    d.options.forEach((o, i) => {
      const v = clean(o, MAX_OPTION);
      if (!v) errs.push({ field: 'options.' + i, key: 'followup.errOptionEmpty' });
      else if (seen.has(v.toLowerCase())) errs.push({ field: 'options.' + i, key: 'followup.errDuplicate' });
      seen.add(v.toLowerCase());
    });
  }
  return errs;
}

/** The dialog's draft for a suggestion, or null for types it cannot ask. */
export function draftFromSuggestion(s: AIFollowUp, base: FollowUpDraft = emptyDraft()): FollowUpDraft | null {
  const slide = s.slide;
  if (!slide || !followUpTypes.includes(slide.type as FollowUpType)) return null;
  const type = slide.type as FollowUpType;
  const d: FollowUpDraft = { ...base, type, title: clean(slide.title ?? '', MAX_TITLE) };
  if (type === 'multiple_choice') {
    const opts = (slide.options ?? []).map((o) => clean(o.label ?? '', MAX_OPTION)).filter(Boolean);
    const uniq = opts.filter((o, i) => opts.findIndex((x) => x.toLowerCase() === o.toLowerCase()) === i).slice(0, MAX_OPTIONS);
    while (uniq.length < MIN_OPTIONS) uniq.push('');
    d.options = uniq;
    d.multiSelect = !!slide.multi_select;
  } else {
    d.options = base.options.length >= MIN_OPTIONS ? base.options : ['', ''];
    d.maxEntries = slide.max_entries && slide.max_entries >= 1 && slide.max_entries <= 10 ? slide.max_entries : base.maxEntries;
  }
  return d;
}

/** Suggestions the dialog can use (open text and multiple choice). */
export function usableSuggestions(list: AIFollowUp[]): AIFollowUp[] {
  return list.filter((s) => draftFromSuggestion(s) !== null);
}

/** The question part of a draft (what the server stores), for comparisons. */
function questionOf(d: FollowUpDraft): unknown {
  const q: Record<string, unknown> = { type: d.type, title: clean(d.title, MAX_TITLE) };
  if (d.type === 'multiple_choice') {
    q.options = d.options.map((o) => clean(o, MAX_OPTION));
    q.multi = d.multiSelect;
  } else q.max = d.maxEntries;
  return q;
}

/** Whether the presenter changed a prefilled suggestion. */
export function isEdited(d: FollowUpDraft, origin: DraftOrigin): boolean {
  return JSON.stringify(questionOf(d)) !== JSON.stringify(questionOf(origin.draft));
}

export function originFrom(meta: AIMeta, draft: FollowUpDraft): DraftOrigin {
  return { source: meta.source === 'ai' ? 'ai' : 'fallback', provider: meta.provider || undefined, draft: { ...draft, options: [...draft.options] } };
}

/** A new idempotency key for one submission of the dialog. */
export function newRequestId(rand: () => number = Math.random): string {
  let s = 'fu';
  const abc = 'abcdefghijklmnopqrstuvwxyz0123456789';
  for (let i = 0; i < 20; i++) s += abc[Math.floor(rand() * abc.length) % abc.length];
  return s;
}

export interface FollowUpBody {
  request_id: string;
  after?: string;
  after_index?: number;
  type: FollowUpType;
  title: string;
  options?: string[];
  multi_select?: boolean;
  max_entries?: number;
  activate: boolean;
  ai?: { source: 'ai' | 'fallback'; provider?: string; edited: boolean };
}

/** The request body for a draft. */
export function requestBody(d: FollowUpDraft, o: { requestId: string; after?: string; afterIndex?: number; origin?: DraftOrigin | null }): FollowUpBody {
  const b: FollowUpBody = { request_id: o.requestId, type: d.type, title: clean(d.title, MAX_TITLE), activate: d.activate };
  if (o.after) b.after = o.after;
  if (o.afterIndex !== undefined && o.afterIndex >= 0) b.after_index = o.afterIndex;
  if (d.type === 'multiple_choice') {
    b.options = d.options.map((x) => clean(x, MAX_OPTION));
    if (d.multiSelect) b.multi_select = true;
  } else b.max_entries = Math.min(10, Math.max(1, Math.round(d.maxEntries) || 3));
  if (o.origin) b.ai = { source: o.origin.source, ...(o.origin.provider ? { provider: o.origin.provider } : {}), edited: isEdited(d, o.origin) };
  return b;
}

export type Anchor = 'found' | 'moved' | 'missing';

export interface FollowUpResult {
  slide_id: string;
  index: number;
  anchor?: Anchor;
  replayed: boolean;
  activated: boolean;
  revision: number;
  slide?: Slide;
  presentation?: Presentation;
  live?: PresenterFrame;
}

/** The i18n key and parameters announcing an insert. */
export function resultMessage(r: FollowUpResult): { key: string; params: Record<string, number> } {
  const n = r.index + 1;
  if (r.replayed) return { key: r.index < 0 ? 'followup.removed' : 'followup.replayed', params: { n } };
  if (r.anchor === 'missing') return { key: 'followup.missing', params: { n } };
  if (r.anchor === 'moved') return { key: 'followup.moved', params: { n } };
  return { key: r.activated ? 'followup.insertedActive' : 'followup.inserted', params: { n } };
}

/**
 * Sends the insert. A lost connection is retried with the same request id
 * (the server inserts once per id), so a flaky network never inserts twice.
 */
export async function sendFollowUp(api: Api, path: string, body: FollowUpBody, headers?: Record<string, string>, attempts = 3): Promise<FollowUpResult> {
  for (let i = 1; ; i++) {
    try {
      return await api.post<FollowUpResult>(path, body, headers);
    } catch (e) {
      if (!(e instanceof ApiError) || !e.retryable || i >= attempts) throw e;
      await new Promise((r) => setTimeout(r, 300 * i));
    }
  }
}

/** The console's endpoint for a presentation. */
export const consolePath = (id: string) => `/api/v1/presentations/${encodeURIComponent(id)}/live/followup`;
/** The phone remote's endpoint (authorised by the remote token header). */
export const remotePath = '/api/v1/remote/followup';
