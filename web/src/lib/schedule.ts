// Scheduled and recurring sessions: the definition sent to the server,
// the form model of the Schedule dialog, and the participant countdown.
// The server expands and opens occurrences (internal/schedule,
// internal/server/scheduler.go); this module only builds and explains.

import { locale } from './format';

export type StartKind = 'absolute' | 'relative';
export type Anchor = 'saved' | 'occurrence' | 'session_end';
export type Freq = 'daily' | 'weekly' | 'monthly';
export type CatchUp = '' | 'skip' | 'late';
export type OccurrenceStatus = 'scheduled' | 'opening' | 'open' | 'closed' | 'skipped' | 'missed';

export interface ScheduleStart {
  kind: StartKind;
  at?: string;
  anchor?: Anchor;
  offset_minutes?: number;
  presentation?: string;
}

export interface Recurrence {
  freq: Freq;
  interval?: number;
  weekdays?: string[];
  count?: number;
  until?: string;
}

export interface ScheduleSpec {
  timezone: string;
  start: ScheduleStart;
  recurrence?: Recurrence;
  duration_minutes?: number;
  end_at?: string;
  auto_start?: boolean;
  reminder_minutes?: number;
  catch_up?: CatchUp;
  label?: string;
}

export interface ScheduleView {
  id: string;
  version: number;
  paused: boolean;
  updated_at: number;
  spec: ScheduleSpec;
}

export interface Occurrence {
  key: number;
  starts_at: number;
  ends_at?: number;
  status: OccurrenceStatus;
  session_id?: string;
  opened_at?: number;
  closed_at?: number;
  /** Not stored yet: expanded from the rule for display. */
  planned?: boolean;
}

export interface ScheduleResponse {
  schedule: ScheduleView | null;
  occurrences: Occurrence[];
  recipients: number;
  mail: boolean;
  can_edit: boolean;
  catch_up_default: 'skip' | 'late';
  scheduler_enabled: boolean;
  server_time: number;
}

export interface Recipient {
  id: string;
  email: string;
  lang: string;
  created_at: number;
  invited_at?: number;
}

export interface RecipientList {
  recipients: Recipient[];
  mail: boolean;
  max: number;
}

/** The schedule shown to participants on the waiting page. */
export interface ParticipantSchedule {
  status: 'upcoming' | 'open';
  starts_at: number;
  ends_at?: number;
  server_time: number;
}

/** The next start of a presentation in dashboard lists. */
export interface NextStart {
  starts_at: number;
  ends_at?: number;
  status: 'upcoming' | 'open';
}

export const WEEKDAYS = ['MO', 'TU', 'WE', 'TH', 'FR', 'SA', 'SU'] as const;

/** Limits mirrored from internal/schedule (the server checks them again). */
export const LIMITS = {
  offsetSaved: 366 * 24 * 60,
  offsetAnchor: 7 * 24 * 60,
  duration: 7 * 24 * 60,
  reminder: 7 * 24 * 60,
  interval: 99,
  count: 1000,
  label: 80,
  recipientsPerRequest: 100,
};

export type StartMode = 'at' | 'delay' | 'occurrence' | 'session_end';
export type CloseMode = 'none' | 'duration' | 'end_at';
export type RepeatEnd = 'never' | 'count' | 'until';

/** The Schedule dialog's form. */
export interface ScheduleForm {
  mode: StartMode;
  timezone: string;
  at: string;
  delay: number;
  presentation: string;
  offset: number;
  repeat: '' | Freq;
  interval: number;
  weekdays: string[];
  repeatEnd: RepeatEnd;
  count: number;
  until: string;
  close: CloseMode;
  duration: number;
  endAt: string;
  autoStart: boolean;
  reminder: number;
  catchUp: CatchUp;
  label: string;
}

/** The browser's time zone, or UTC. */
export function defaultTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  } catch {
    return 'UTC';
  }
}

/** IANA time zones for the select; always contains extra (the stored one). */
export function timezones(extra = ''): string[] {
  let list: string[] = [];
  try {
    list = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.('timeZone') ?? [];
  } catch {
    list = [];
  }
  const set = new Set(list.length ? list : ['UTC', 'Europe/Copenhagen', 'Europe/Helsinki', 'Europe/London', 'Europe/Oslo', 'Europe/Stockholm', 'America/New_York']);
  set.add('UTC');
  if (extra) set.add(extra);
  return [...set].sort();
}

function pad(n: number): string {
  return String(n).padStart(2, '0');
}

/** A timestamp as a local date-time ("2026-12-24T10:00") in a time zone. */
export function localInput(ms: number, timezone: string): string {
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone: timezone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(new Date(ms));
  const get = (k: string) => parts.find((p) => p.type === k)?.value ?? '00';
  return `${get('year')}-${get('month')}-${get('day')}T${get('hour')}:${get('minute')}`;
}

/** The next full hour as a local date-time, the default start. */
export function nextHourInput(now: number, timezone: string): string {
  return localInput(Math.ceil((now + 60_000) / 3_600_000) * 3_600_000, timezone);
}

export function emptyForm(now: number, timezone = defaultTimezone()): ScheduleForm {
  return {
    mode: 'at',
    timezone,
    at: nextHourInput(now, timezone),
    delay: 10,
    presentation: '',
    offset: 0,
    repeat: '',
    interval: 1,
    weekdays: [],
    repeatEnd: 'never',
    count: 10,
    until: '',
    close: 'none',
    duration: 60,
    endAt: '',
    autoStart: false,
    reminder: 0,
    catchUp: '',
    label: '',
  };
}

/** The form of a stored definition (a "saved" anchor is stored absolute). */
export function formFromSpec(spec: ScheduleSpec, now: number): ScheduleForm {
  const f = emptyForm(now, spec.timezone || defaultTimezone());
  const st = spec.start;
  if (st.kind === 'relative') {
    f.mode = st.anchor === 'occurrence' ? 'occurrence' : st.anchor === 'session_end' ? 'session_end' : 'delay';
    f.presentation = st.presentation ?? '';
    if (f.mode === 'delay') f.delay = st.offset_minutes ?? 0;
    else f.offset = st.offset_minutes ?? 0;
  } else {
    f.at = st.at ?? f.at;
  }
  if (spec.recurrence) {
    const r = spec.recurrence;
    f.repeat = r.freq;
    f.interval = r.interval || 1;
    f.weekdays = [...(r.weekdays ?? [])];
    if (r.count) {
      f.repeatEnd = 'count';
      f.count = r.count;
    } else if (r.until) {
      f.repeatEnd = 'until';
      f.until = r.until;
    }
  }
  if (spec.end_at) {
    f.close = 'end_at';
    f.endAt = spec.end_at;
  } else if (spec.duration_minutes) {
    f.close = 'duration';
    f.duration = spec.duration_minutes;
  }
  f.autoStart = !!spec.auto_start;
  f.reminder = spec.reminder_minutes ?? 0;
  f.catchUp = spec.catch_up ?? '';
  f.label = spec.label ?? '';
  return f;
}

/** Whether the start can repeat and have an absolute end. */
export function canRepeat(f: ScheduleForm): boolean {
  return f.mode === 'at' || f.mode === 'delay';
}

/** The definition to send. */
export function buildSpec(f: ScheduleForm): ScheduleSpec {
  const spec: ScheduleSpec = { timezone: f.timezone, start: { kind: 'absolute' } };
  switch (f.mode) {
    case 'at':
      spec.start = { kind: 'absolute', at: f.at };
      break;
    case 'delay':
      spec.start = { kind: 'relative', anchor: 'saved', offset_minutes: Math.round(f.delay) };
      break;
    default:
      spec.start = { kind: 'relative', anchor: f.mode, offset_minutes: Math.round(f.offset), presentation: f.presentation };
  }
  if (f.repeat && canRepeat(f)) {
    const r: Recurrence = { freq: f.repeat };
    if (f.interval > 1) r.interval = Math.round(f.interval);
    if (f.repeat === 'weekly' && f.weekdays.length) r.weekdays = WEEKDAYS.filter((d) => f.weekdays.includes(d));
    if (f.repeatEnd === 'count') r.count = Math.round(f.count);
    if (f.repeatEnd === 'until' && f.until) r.until = f.until;
    spec.recurrence = r;
  }
  if (f.close === 'duration') spec.duration_minutes = Math.round(f.duration);
  if (f.close === 'end_at' && f.mode === 'at' && !spec.recurrence) spec.end_at = f.endAt;
  if (f.autoStart) spec.auto_start = true;
  if (f.reminder > 0) spec.reminder_minutes = Math.round(f.reminder);
  if (f.catchUp) spec.catch_up = f.catchUp;
  if (f.label.trim()) spec.label = f.label.trim();
  return spec;
}

function intIn(v: number, lo: number, hi: number): boolean {
  return Number.isInteger(v) && v >= lo && v <= hi;
}

/**
 * Checks the form before sending: an i18n key of the first problem, or
 * null. The server validates again (and knows the current time).
 */
export function formError(f: ScheduleForm): string | null {
  if (!f.timezone) return 'schedule.err.timezone';
  switch (f.mode) {
    case 'at':
      if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(f.at)) return 'schedule.err.at';
      break;
    case 'delay':
      if (!intIn(f.delay, 0, LIMITS.offsetSaved)) return 'schedule.err.delay';
      break;
    default:
      if (!f.presentation) return 'schedule.err.presentation';
      if (!intIn(f.offset, f.mode === 'occurrence' ? -LIMITS.offsetAnchor : 0, LIMITS.offsetAnchor)) return 'schedule.err.offset';
  }
  if (f.repeat && canRepeat(f)) {
    if (!intIn(f.interval, 1, LIMITS.interval)) return 'schedule.err.interval';
    if (f.repeatEnd === 'count' && !intIn(f.count, 1, LIMITS.count)) return 'schedule.err.count';
    if (f.repeatEnd === 'until' && !/^\d{4}-\d{2}-\d{2}$/.test(f.until)) return 'schedule.err.until';
  }
  if (f.close === 'duration' && !intIn(f.duration, 1, LIMITS.duration)) return 'schedule.err.duration';
  if (f.close === 'end_at' && f.mode === 'at' && !f.repeat) {
    if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(f.endAt)) return 'schedule.err.endAt';
    if (f.endAt <= f.at) return 'schedule.err.endBefore';
  }
  if (!intIn(f.reminder, 0, LIMITS.reminder)) return 'schedule.err.reminder';
  if (f.label.length > LIMITS.label) return 'schedule.err.label';
  return null;
}

/** Splits an e-mail list typed or pasted into the recipients field. */
export function parseEmails(text: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const raw of text.split(/[\s,;]+/)) {
    const e = raw.trim().replace(/^<|>$/g, '').toLowerCase();
    if (!e || seen.has(e)) continue;
    seen.add(e);
    out.push(e);
  }
  return out;
}

/** A plausible address (the server parses it properly). */
export function plausibleEmail(e: string): boolean {
  return e.length <= 254 && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(e);
}

export function scheduleURL(presentation: string, suffix = ''): string {
  return `/api/v1/presentations/${encodeURIComponent(presentation)}/schedule${suffix}`;
}

/** Calendar download of the series, or of one occurrence. */
export function icsURL(presentation: string, key?: number): string {
  return scheduleURL(presentation, '/calendar.ics') + (key !== undefined ? `?occurrence=${key}` : '');
}

/** The analytics page focused on one occurrence's session. */
export function analyticsURL(presentation: string, session: string): string {
  return `/analytics/${encodeURIComponent(presentation)}?session=${encodeURIComponent(session)}`;
}

/** Occurrences that can still be skipped (or restored). */
export function canSkip(o: Occurrence): boolean {
  return o.status === 'scheduled';
}
export function canRestore(o: Occurrence, now: number): boolean {
  return o.status === 'skipped' && o.starts_at > now;
}

/** Whole time units left; negative values count as zero. */
export function countdownParts(ms: number): { days: number; hours: number; minutes: number; seconds: number } {
  let s = Math.max(0, Math.ceil(ms / 1000));
  const days = Math.floor(s / 86400);
  s -= days * 86400;
  const hours = Math.floor(s / 3600);
  s -= hours * 3600;
  const minutes = Math.floor(s / 60);
  return { days, hours, minutes, seconds: s - minutes * 60 };
}

/** The visible countdown: "2 d 03:04:05", "03:04:05" or "04:05". */
export function formatCountdown(ms: number, dayUnit = 'd'): string {
  const p = countdownParts(ms);
  const clock = p.days || p.hours ? `${pad(p.hours)}:${pad(p.minutes)}:${pad(p.seconds)}` : `${pad(p.minutes)}:${pad(p.seconds)}`;
  return p.days ? `${p.days} ${dayUnit} ${clock}` : clock;
}

/**
 * Seconds-left thresholds at which the countdown is announced to screen
 * readers, so it is not read out every second.
 */
export const MILESTONES = [86400, 3600, 1800, 600, 300, 120, 60, 30, 10, 0];

/**
 * The milestone crossed when the time left went from prev to next seconds
 * (null: none). The first reading (prev undefined) announces nothing:
 * the page states the start time once instead.
 */
export function crossedMilestone(prev: number | undefined, next: number): number | null {
  if (prev === undefined || next >= prev) return null;
  // The smallest one crossed: after a jump (a sleeping tab) the latest counts.
  for (const m of [...MILESTONES].reverse()) {
    if (prev > m && next <= m) return m;
  }
  return null;
}

/** The i18n key and parameters of an announcement for a milestone. */
export function milestoneText(m: number): { key: string; params: Record<string, number> } {
  if (m === 0) return { key: 'schedule.cd.now', params: {} };
  if (m >= 3600) return { key: m >= 86400 ? 'schedule.cd.days' : 'schedule.cd.hours', params: { count: m >= 86400 ? m / 86400 : m / 3600 } };
  if (m >= 60) return { key: 'schedule.cd.minutes', params: { count: m / 60 } };
  return { key: 'schedule.cd.seconds', params: { count: m } };
}

/** Upcoming or open starts, soonest first, for the dashboard. */
export function upcoming<T extends { next?: NextStart; archived?: boolean }>(list: T[], limit = 5): T[] {
  return list
    .filter((p) => p.next && !p.archived)
    .sort((a, b) => a.next!.starts_at - b.next!.starts_at)
    .slice(0, limit);
}

/** The token of an unsubscribe link ("/unsubscribe#t=…"), or null. */
export function parseUnsubscribeHash(hash: string): string | null {
  const tok = new URLSearchParams(hash.replace(/^#/, '')).get('t') ?? '';
  return /^[A-Za-z0-9_-]{1,64}\.[A-Za-z0-9_-]{16,128}$/.test(tok) ? tok : null;
}

/** A date and time in the schedule's time zone. */
export function formatIn(ms: number, lang: string, timezone: string): string {
  try {
    return new Intl.DateTimeFormat(locale(lang), { dateStyle: 'medium', timeStyle: 'short', timeZone: timezone }).format(new Date(ms));
  } catch {
    return new Date(ms).toISOString();
  }
}

/** Weekday names for the weekly rule (Monday first), in a language. */
export function weekdayNames(lang: string): string[] {
  // 2024-01-01 was a Monday.
  return WEEKDAYS.map((_, i) => new Intl.DateTimeFormat(locale(lang), { weekday: 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(2024, 0, 1 + i))));
}

/** The analytics pair for one occurrence: the one before it and itself. */
export function occurrencePair(sessions: { id: string }[], session: string): [string, string] | null {
  const i = sessions.findIndex((s) => s.id === session);
  if (i < 0) return null;
  const prev = i > 0 ? sessions[i - 1].id : session;
  return ['session:' + prev, 'session:' + session];
}
