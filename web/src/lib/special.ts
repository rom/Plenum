// Start, pause and end screens (pure helpers).
//
// A start, pause or end slide shows a calm screen on the big screen and on
// phones; the presenter can also show one at any time over the deck
// (actions special_show / special_hide / break_add). The server sends the
// screen as `special` in every frame; times are server milliseconds.

import type { Slide, SlideType, SpecialKind, SpecialView } from './types';

export const specialKinds: SpecialKind[] = ['start', 'pause', 'end'];

/** Limits (internal/model/special.go). */
export const MAX_AGENDA_ITEMS = 12;
export const DEFAULT_BREAK_MINUTES = 10;
export const MAX_BREAK_MINUTES = 240;
export const MAX_FEEDBACK_URL = 500;
export const MAX_CONTACT = 500;
/** Steps of the "+ / − minutes" buttons (the server accepts −60 to 120). */
export const BREAK_STEP = 5;

/** Sounds offered for the end of a break ('' is none). */
export const breakSounds = ['', 'library:chime', 'library:gong', 'library:bell', 'library:ding', 'library:harp', 'library:fanfare'];

export function isSpecial(t: SlideType | string | undefined): t is SpecialKind {
  return t === 'start' || t === 'pause' || t === 'end';
}

/** The i18n key of a screen's default title. */
export function defaultTitleKey(kind: SpecialKind): string {
  return 'special.title.' + kind;
}

/** Seconds left until `until` (server ms) at server time `serverNow`; 0 when over. */
export function secondsUntil(until: number | undefined, serverNow: number): number {
  if (!until) return 0;
  return Math.max(0, Math.ceil((until - serverNow) / 1000));
}

/** m:ss, or h:mm:ss from an hour. */
export function clock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const ss = String(s % 60).padStart(2, '0');
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

/**
 * The local time of day a break ends ("10:45"), for the "back at" line:
 * `until` is server time, `skew` the server's clock minus this device's,
 * so the instant is shown in this device's own time zone (or `timeZone`).
 * Rounded to the nearest minute.
 */
export function backAt(until: number, skew: number, locale: string, timeZone?: string): string {
  const local = Math.round((until - skew) / 60_000) * 60_000;
  try {
    return new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit', timeZone }).format(new Date(local));
  } catch {
    return new Intl.DateTimeFormat('en', { hour: '2-digit', minute: '2-digit', hour12: false }).format(new Date(local));
  }
}

/**
 * Parses the length of a break typed by the presenter: "15", "15 min",
 * "1:30" (hours and minutes) or "1 h". Returns whole minutes within
 * 1–MAX_BREAK_MINUTES, or null.
 */
export function parseMinutes(raw: string): number | null {
  const s = raw.trim().toLowerCase().replace(',', '.');
  let m: number;
  const hm = /^(\d{1,2}):(\d{2})$/.exec(s);
  const h = /^(\d+(?:\.\d+)?)\s*(h|hr|hrs|hour|hours|t|tim|timme|timmar|time|timer|tunti|tuntia)$/.exec(s);
  const mins = /^(\d+)\s*(m|min|mins|minute|minutes|minuter|minutter|minuutti|minuuttia)?$/.exec(s);
  if (hm) m = parseInt(hm[1], 10) * 60 + parseInt(hm[2], 10);
  else if (h) m = Math.round(parseFloat(h[1]) * 60);
  else if (mins) m = parseInt(mins[1], 10);
  else return null;
  return m >= 1 && m <= MAX_BREAK_MINUTES ? m : null;
}

/** Whether a feedback link is acceptable (absolute http(s), no credentials). */
export function feedbackLinkOK(raw: string | undefined): boolean {
  const s = (raw ?? '').trim();
  if (!s) return true;
  if (s.length > MAX_FEEDBACK_URL || /[\s<>"]/.test(s)) return false;
  try {
    const u = new URL(s);
    return (u.protocol === 'https:' || u.protocol === 'http:') && !!u.hostname && !u.username && !u.password;
  } catch {
    return false;
  }
}

/** Longest agenda item in characters (model.MaxLabelRunes). */
export const MAX_AGENDA_ITEM = 200;

// Characters the server's text cleaning (internal/textutil) drops: control
// characters other than whitespace, soft hyphens, zero-width and bidi
// formatting, BOMs, interlinear annotations, tag and private-use characters.
const INVISIBLE = /[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F-\u009F­᠎​-‏‪-‮⁠-⁯﻿￹-￻-]|\uDB40[\uDC00-\uDC7F]|[\uDB80-\uDBFF][\uDC00-\uDFFF]|[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/g;

/**
 * One agenda item cleaned the way the server stores it (textutil.Line):
 * invisible characters removed, whitespace collapsed to single spaces and
 * trimmed, at most MAX_AGENDA_ITEM characters.
 */
export function cleanAgendaItem(raw: string): string {
  const s = raw.replace(INVISIBLE, '').replace(/\s+/gu, ' ').trim();
  const chars = Array.from(s);
  return chars.length > MAX_AGENDA_ITEM ? chars.slice(0, MAX_AGENDA_ITEM).join('').trimEnd() : s;
}

/**
 * The agenda a slide stores for the rows of the editor: each row cleaned,
 * blank rows left out. The editor keeps its rows (with a new, still empty
 * one and the spaces being typed) apart from the slide, and saves exactly
 * what the server would keep, so the saved copy that comes back never
 * differs from it and never replaces the rows being edited.
 */
export function agendaOf(rows: string[]): string[] {
  return rows.map(cleanAgendaItem).filter((a) => a !== '');
}

/** Whether two agendas are the same list (a missing one is empty). */
export function sameAgenda(a: string[] | undefined, b: string[] | undefined): boolean {
  const x = a ?? [];
  const y = b ?? [];
  return x.length === y.length && x.every((v, i) => v === y[i]);
}

/** Problems that would make the server reject a special slide (i18n keys). */
export function specialProblems(s: Slide): string[] {
  const p: string[] = [];
  if (s.type === 'start' && (s.agenda ?? []).filter((a) => a.trim()).length > MAX_AGENDA_ITEMS) p.push('special.problem.agenda');
  if (s.type === 'pause') {
    const m = s.break_minutes ?? DEFAULT_BREAK_MINUTES;
    if (!Number.isInteger(m) || m < 1 || m > MAX_BREAK_MINUTES) p.push('special.problem.minutes');
  }
  if (s.type === 'end' && !feedbackLinkOK(s.feedback_url)) p.push('special.problem.link');
  return p;
}

/** The screen of a special slide as the server would send it (editor previews). */
export function viewOfSlide(s: Slide, serverNow: number): SpecialView | undefined {
  if (!isSpecial(s.type)) return undefined;
  const v: SpecialView = { kind: s.type, overlay: false, slide_id: s.id, title: s.title, body: s.body, image: s.image, image_alt: s.image_alt, image_fx: s.image_fx };
  if (s.type === 'start') v.agenda = (s.agenda ?? []).filter((a) => a.trim());
  if (s.type === 'pause') {
    v.minutes = s.break_minutes || DEFAULT_BREAK_MINUTES;
    v.until = serverNow + v.minutes * 60_000;
    v.break_sound = s.break_sound;
  }
  if (s.type === 'end') {
    v.feedback_url = s.feedback_url;
    v.contact = s.contact;
    if (s.show_summary) v.summary = { participants: 0 };
  }
  return v;
}

/** The deck's first slide of a kind (the default content of a shortcut). */
export function deckSlide(slides: Slide[] | undefined, kind: SpecialKind): Slide | undefined {
  return (slides ?? []).find((s) => s.type === kind);
}

/** True when the break just ran out between two clock readings (plays the end-of-break sound once). */
export function breakEnded(prevLeft: number | null, left: number): boolean {
  return prevLeft !== null && prevLeft > 0 && left === 0;
}
