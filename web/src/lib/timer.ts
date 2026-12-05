// Countdown helpers (see internal/live/timer.go). The server owns the
// countdown; clients only display it, correcting for clock skew with the
// frame's server_time.

import { isInteractive } from './slides';
import type { CountdownView, Slide, SlideType, TimerView } from './types';

/** Allowed timer range in seconds (model.MinTimer / model.MaxTimer). */
export const timerLimits = { min: 10, max: 30 * 60 };

/** Preset durations offered in the editor, in seconds. */
export const timerPresets = [15, 30, 60, 120, 300];

/** Longer presets offered on content slides (breaks, group work). */
export const contentPresets = [60, 300, 600, 900];

/**
 * Whole seconds left on a timer. While running, the server deadline is
 * shifted by the offset between the server clock (serverTime, when the frame
 * was made) and the client clock (clientAt, when it arrived). A clock
 * reading taken before the frame arrived counts as the arrival time, so the
 * first render never shows more time than the server sent.
 */
export function timerSecondsLeft(t: TimerView, serverTime: number, clientAt: number, now: number): number {
  if (t.expired) return 0;
  if (!t.running || !t.deadline) return Math.max(0, Math.ceil(t.remaining / 1000));
  const ms = t.deadline - (Math.max(now, clientAt) + (serverTime - clientAt));
  return Math.max(0, Math.ceil(ms / 1000));
}

/** Formats seconds as m:ss (or h:mm:ss). */
export function formatClock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const ss = String(s % 60).padStart(2, '0');
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

/**
 * Validates an editor input for the timer: '' or 0 turns it off; other
 * values must be whole seconds in range. Returns the value to store
 * (undefined = off) or null when invalid.
 */
export function parseTimer(input: string | number): number | undefined | null {
  const raw = typeof input === 'number' ? String(input) : input.trim();
  if (raw === '' || raw === '0') return undefined;
  if (!/^\d+$/.test(raw)) return null;
  const n = parseInt(raw, 10);
  return n >= timerLimits.min && n <= timerLimits.max ? n : null;
}

/**
 * Seconds at which the screen-reader announcement should fire: every five
 * minutes on a long countdown, each full minute from five minutes left, at
 * 30, 10 and 5 seconds and when time is up. Never every second.
 */
export function timerMilestone(seconds: number): boolean {
  if (seconds === 0 || seconds === 5 || seconds === 10 || seconds === 30) return true;
  return seconds > 0 && seconds % (seconds > 300 ? 300 : 60) === 0;
}

/** Index of the next (dir 1) or previous (dir -1) slide that is not hidden, or -1. */
export function visibleStep(index: number, dir: 1 | -1, count: number, hidden: readonly number[] = []): number {
  const skip = new Set(hidden);
  for (let i = index + dir; i >= 0 && i < count; i += dir) if (!skip.has(i)) return i;
  return -1;
}

// ---------- countdown options (model/timer.go) ----------

type Timed = Pick<Slide, 'type' | 'timer' | 'timer_start' | 'timer_end' | 'timer_show'>;

/** Whether a slide type can carry a countdown: every type except a quiz question. */
export function timerAllowed(type: SlideType | undefined): boolean {
  // Breaks have their own length and end screens no countdown.
  return !!type && type !== 'quiz' && type !== 'pause' && type !== 'end';
}

/** Whether the slide has a countdown. */
export function hasTimer(s: Timed | undefined): boolean {
  return !!s && !!s.timer && s.timer > 0 && timerAllowed(s.type);
}

/** Whether answers lock at zero (questions, unless they only show the clock). */
export function timerLocks(s: Timed | undefined): boolean {
  return hasTimer(s) && isInteractive(s!.type) && s!.timer_end !== 'show';
}

/** Whether the countdown starts by itself when the slide opens. */
export function timerAuto(s: Timed | undefined): boolean {
  return hasTimer(s) && s!.timer_start === 'auto';
}

/** Whether the big screen shows the countdown. */
export function timerOnScreen(s: Timed | undefined): boolean {
  return hasTimer(s) && s!.timer_show !== 'phones';
}

/** Whether phones show the countdown. */
export function timerOnPhones(s: Timed | undefined): boolean {
  return hasTimer(s) && s!.timer_show !== 'screen';
}

/**
 * Whether a slide runs a countdown per participant in a self-paced survey:
 * an automatic countdown on a question (shown on the phone wherever the
 * editor says, because there is no shared big screen for it).
 */
export function selfTimed(s: Timed | undefined): boolean {
  return timerAuto(s) && isInteractive(s!.type) && s!.type !== 'quiz';
}

/**
 * Sets one countdown option on a slide, storing the default as absent (the
 * server does the same), and drops the options when there is no countdown.
 */
export function setTimerOption(s: Timed, key: 'timer_start' | 'timer_end' | 'timer_show', value: string): void {
  const defaults: Record<typeof key, string> = { timer_start: 'manual', timer_end: 'lock', timer_show: 'both' };
  const rec = s as Record<string, unknown>;
  if (value === defaults[key] || value === '') delete rec[key];
  else rec[key] = value;
  cleanTimerOptions(s);
}

/** Drops countdown options that mean nothing on the slide (no countdown; "show" on content). */
export function cleanTimerOptions(s: Timed): void {
  const rec = s as Record<string, unknown>;
  if (!hasTimer(s)) {
    delete rec.timer_start;
    delete rec.timer_end;
    delete rec.timer_show;
  } else if (!isInteractive(s.type)) delete rec.timer_end;
}

/** A countdown the phone knows: the server's, or a local estimate while offline. */
export interface PhoneCountdown extends CountdownView {
  /** Client clock when server_time was read. */
  client_at: number;
  /** Started on the phone because the server could not be reached. */
  local?: boolean;
}

/** Wraps a server countdown with the moment it arrived. */
export function received(cd: CountdownView, clientAt: number): PhoneCountdown {
  return { ...cd, client_at: clientAt };
}

/**
 * A countdown started on the phone while the server cannot be reached. The
 * server starts its own when it first hears from the phone (the opening or
 * the answer), which is never earlier than this one.
 */
export function localCountdown(slideId: string, duration: number, lock: boolean, now: number): PhoneCountdown {
  return { slide_id: slideId, duration, started_at: now, deadline: now + duration * 1000, server_time: now, client_at: now, lock, local: true };
}

/** The phone's countdown as a TimerView for SlideTimer (running until the deadline). */
export function countdownTimer(cd: PhoneCountdown, now: number): TimerView {
  const left = cd.deadline - (now + (cd.server_time - cd.client_at));
  const running = left > 0;
  return {
    duration: cd.duration,
    running,
    deadline: running ? cd.deadline : undefined,
    remaining: Math.max(0, left),
    expired: !running,
    auto: true,
    lock: !!cd.lock,
  };
}

/** Whether the phone's countdown has run out. */
export function countdownOver(cd: PhoneCountdown | undefined, now: number): boolean {
  return !!cd && cd.deadline - (now + (cd.server_time - cd.client_at)) <= 0;
}
