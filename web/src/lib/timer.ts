// Voting timer helpers (see internal/live/timer.go). The server owns the
// countdown; clients only display it, correcting for clock skew with the
// frame's server_time.

import type { TimerView } from './types';

/** Allowed timer range in seconds (model.MinTimer / model.MaxTimer). */
export const timerLimits = { min: 10, max: 30 * 60 };

/** Preset durations offered in the editor, in seconds. */
export const timerPresets = [15, 30, 60, 120, 300];

/**
 * Whole seconds left on a timer. While running, the server deadline is
 * shifted by the offset between the server clock (serverTime, when the frame
 * was made) and the client clock (clientAt, when it arrived).
 */
export function timerSecondsLeft(t: TimerView, serverTime: number, clientAt: number, now: number): number {
  if (t.expired) return 0;
  if (!t.running || !t.deadline) return Math.max(0, Math.ceil(t.remaining / 1000));
  const ms = t.deadline - (now + (serverTime - clientAt));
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
 * Seconds at which the screen-reader announcement should fire: at each
 * full minute, at 30, 10 and 5 seconds and when time is up.
 */
export function timerMilestone(seconds: number): boolean {
  return seconds === 0 || seconds === 5 || seconds === 10 || seconds === 30 || (seconds > 0 && seconds % 60 === 0);
}

/** Index of the next (dir 1) or previous (dir -1) slide that is not hidden, or -1. */
export function visibleStep(index: number, dir: 1 | -1, count: number, hidden: readonly number[] = []): number {
  const skip = new Set(hidden);
  for (let i = index + dir; i >= 0 && i < count; i += dir) if (!skip.has(i)) return i;
  return -1;
}
