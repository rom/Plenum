// Sound start times (mirrors SoundStart in internal/model/sound.go): a
// slide's opening sound or soundtrack, and some event sounds, can start at
// an offset from an anchor: the slide opening ("+12 s"), the countdown
// reaching zero ("3 s before") or the reveal ("+2 s after").
//
// Every device schedules on the server clock (the frames' server_time
// offset, the same correction countdowns use), with anchors the server
// stamps: slide_at, reveal_at and the countdown deadline. So the big
// screen and phones start a sound together, and a pause, extra time, a
// reset or a slide change moves or cancels what is waiting.
//
// A device that joins after a start time does not play a short sound late
// (more than LATE_MS); a soundtrack starts at the position it would have
// reached (the players can seek).

import type { Slide, TimerView } from './types';

export type StartAnchor = 'slide' | 'countdown_end' | 'reveal';
export const START_ANCHORS: StartAnchor[] = ['slide', 'countdown_end', 'reveal'];

export interface SoundStart {
  at: StartAnchor;
  /** Seconds after the anchor (before it when negative: countdown_end only). */
  offset?: number;
}

/** Bound of an offset in seconds, both directions (model.MaxSoundOffset). */
export const MAX_OFFSET = 600;
/** How late a short sound may still start (network and timer jitter). */
export const LATE_MS = 1000;

/** Events whose sound can be moved, the anchor of each, and whether it may come before (model.eventOffsetNegative). */
export const OFFSET_EVENTS = {
  time_up: { anchor: 'countdown_end', negative: true },
  reveal: { anchor: 'reveal', negative: false },
  leaderboard: { anchor: 'slide', negative: false },
} as const satisfies Record<string, { anchor: StartAnchor; negative: boolean }>;
export type OffsetEvent = keyof typeof OFFSET_EVENTS;

/** Rounds an offset to 0.1 s (as the server does). */
export function roundOffset(v: number): number {
  const r = Math.round(v * 10) / 10;
  return r === 0 ? 0 : r;
}

/** Why an offset would be refused, or null: out of range, or negative where nothing is known ahead. */
export function offsetProblem(v: number | undefined, negative: boolean): string | null {
  if (v === undefined) return null;
  if (!Number.isFinite(v) || Math.abs(v) > MAX_OFFSET) return 'sound.problem.offset';
  if (v < 0 && !negative) return 'sound.problem.negative';
  return null;
}

type Anchored = Pick<Slide, 'type' | 'timer' | 'time_limit' | 'correct_value'>;

/** The anchors a slide offers: the opening always, the countdown's end with a countdown, the reveal with an answer to reveal. */
export function slideAnchors(s: Anchored | undefined): StartAnchor[] {
  if (!s) return ['slide'];
  const out: StartAnchor[] = ['slide'];
  // A countdown: the slide's timer (any type but a quiz, as timer.hasTimer) or a quiz's time limit.
  if (((s.timer ?? 0) > 0 && !!s.type && s.type !== 'quiz') || (s.type === 'quiz' && (s.time_limit ?? 0) > 0)) out.push('countdown_end');
  if (s.type === 'quiz' || ((s.type === 'number' || s.type === 'slider') && s.correct_value != null)) out.push('reveal');
  return out;
}

/** Problems that would make the server refuse a start on this slide (editor checks). */
export function startProblems(start: SoundStart | undefined, slide: Anchored | undefined): string[] {
  if (!start) return [];
  const p: string[] = [];
  if (!slideAnchors(slide).includes(start.at)) p.push('sound.problem.anchor');
  const o = offsetProblem(start.offset, start.at === 'countdown_end');
  if (o) p.push(o);
  return p;
}

/** The server times of the anchors on the current slide (null: not known yet, or not happening). */
export interface Anchors {
  slide: number | null;
  countdown_end: number | null;
  reveal: number | null;
}

/** When a sound starts (server ms), or null while its anchor is unknown. */
export function startTime(start: SoundStart, anchors: Anchors): number | null {
  const a = anchors[start.at];
  return a == null ? null : a + Math.round((start.offset ?? 0) * 1000);
}

export type StartPlan =
  /** The anchor is not known (no countdown running, not revealed yet). */
  | { kind: 'pending' }
  /** Start in delay ms (at, server ms). */
  | { kind: 'wait'; at: number; delay: number }
  /** Start now, seek seconds in (0 when on time). */
  | { kind: 'play'; seek: number }
  /** Too late for a short sound. */
  | { kind: 'skip' };

/** What to do about a start time now. seekable: the sound is a soundtrack that can start part way through. */
export function planStart(at: number | null, now: number, seekable: boolean, lateMs = LATE_MS): StartPlan {
  if (at == null || !Number.isFinite(at)) return { kind: 'pending' };
  if (at > now) return { kind: 'wait', at, delay: at - now };
  const late = now - at;
  if (late <= lateMs) return { kind: 'play', seek: 0 };
  return seekable ? { kind: 'play', seek: late / 1000 } : { kind: 'skip' };
}

/**
 * The countdown's end on the current slide, remembered across the end:
 * a quiz's time limit (unless it was revealed early), or the voting
 * timer's deadline while it runs and, once it ran out, the deadline it
 * had. A paused timer has no end yet.
 */
export function countdownEnd(
  quiz: { started_at: number; deadline: number; revealed: boolean } | undefined,
  revealAt: number | null | undefined,
  timer: Pick<TimerView, 'running' | 'deadline' | 'expired'> | undefined,
  lastDeadline: number | null,
): number | null {
  if (quiz && quiz.deadline > quiz.started_at) {
    if (!quiz.revealed) return quiz.deadline;
    return revealAt && revealAt >= quiz.deadline ? quiz.deadline : null;
  }
  if (timer?.running && timer.deadline) return timer.deadline;
  if (timer?.expired) return lastDeadline;
  return null;
}

/** Tracks the runs of a voting timer: a reset or the end starts a new run, so a sound tied to the end can play again. */
export interface TimerRun {
  run: number;
  /** The timer is back at its full duration and stopped. */
  reset: boolean;
  expired: boolean;
  /** The last deadline seen in this run. */
  deadline: number | null;
}

export function nextRun(prev: TimerRun | null, timer: Pick<TimerView, 'running' | 'deadline' | 'expired' | 'remaining' | 'duration'> | undefined): TimerRun {
  const p = prev ?? { run: 0, reset: false, expired: false, deadline: null };
  if (!timer) return { run: p.run, reset: false, expired: false, deadline: null };
  const reset = !timer.running && !timer.expired && timer.remaining >= timer.duration * 1000;
  const expired = !!timer.expired;
  // Back to the start, or a new countdown after the end (extra time).
  const run = (prev && reset && !p.reset) || (p.expired && !expired) ? p.run + 1 : p.run;
  const deadline = run !== p.run ? null : p.deadline;
  return { run, reset, expired, deadline: timer.running && timer.deadline ? timer.deadline : deadline };
}

/** A sound waiting for its start. */
export interface Timed {
  /** Identifies one start: the slide, the anchor's instance (slide_at, the countdown run, reveal_at) and the sound. */
  key: string;
  /** Server ms, or null while unknown. */
  at: number | null;
  /** A soundtrack that can start part way through when late. */
  seekable: boolean;
  /** Starts the sound, seek seconds in. */
  fire: (seek: number) => void;
}

export interface SchedulerDeps {
  setTimeout?: (f: () => void, ms: number) => unknown;
  clearTimeout?: (h: unknown) => void;
}

/**
 * Keeps one timeout per waiting sound and starts each once. sync() is
 * called with what should be waiting now (on every frame and countdown
 * tick): a start that moved is rescheduled, one whose anchor is gone is
 * cancelled, and a key that is no longer listed is forgotten (a new
 * slide, countdown run or reveal gets a new key and can play again).
 */
export class StartScheduler {
  private timers = new Map<string, { at: number; h: unknown }>();
  private done = new Set<string>();
  private st: (f: () => void, ms: number) => unknown;
  private ct: (h: unknown) => void;

  constructor(deps: SchedulerDeps = {}) {
    this.st = deps.setTimeout ?? ((f, ms) => setTimeout(f, ms));
    this.ct = deps.clearTimeout ?? ((h) => clearTimeout(h as ReturnType<typeof setTimeout>));
  }

  /** Whether the sound with this key has started (or was skipped as too late). */
  started(key: string): boolean {
    return this.done.has(key);
  }

  /** Keys waiting for their start time. */
  get waiting(): string[] {
    return [...this.timers.keys()];
  }

  private cancel(key: string) {
    const t = this.timers.get(key);
    if (t) {
      this.ct(t.h);
      this.timers.delete(key);
    }
  }

  sync(items: Timed[], now: number) {
    const keys = new Set(items.map((i) => i.key));
    for (const k of [...this.timers.keys()]) if (!keys.has(k)) this.cancel(k);
    for (const k of [...this.done]) if (!keys.has(k)) this.done.delete(k);
    for (const it of items) {
      if (this.done.has(it.key)) continue;
      const plan = planStart(it.at, now, it.seekable);
      switch (plan.kind) {
        case 'pending':
          this.cancel(it.key);
          break;
        case 'wait': {
          const t = this.timers.get(it.key);
          if (t && t.at === plan.at) break;
          this.cancel(it.key);
          const h = this.st(() => {
            this.timers.delete(it.key);
            this.done.add(it.key);
            it.fire(0);
          }, plan.delay);
          this.timers.set(it.key, { at: plan.at, h });
          break;
        }
        case 'play':
          this.cancel(it.key);
          this.done.add(it.key);
          it.fire(plan.seek);
          break;
        case 'skip':
          this.cancel(it.key);
          this.done.add(it.key);
          break;
      }
    }
  }

  /** Cancels everything (the page closes). */
  clear() {
    for (const k of [...this.timers.keys()]) this.cancel(k);
    this.done.clear();
  }
}
