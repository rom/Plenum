// Progress meter on participant screens (pure helpers). Mirrors
// internal/model/progress.go (settings) and internal/live/progress.go
// (the presenter-paced position the server sends). Self-paced phones count
// their own answers from the slides they already have.

import { locale } from './format';

/** The designs, in the order the settings show them (model.ProgressDesigns). */
export const PROGRESS_DESIGNS = ['bar', 'steps', 'numbers', 'percent', 'dots', 'ring', 'road', 'gauge'] as const;
export type ProgressDesign = (typeof PROGRESS_DESIGNS)[number];

export interface ProgressSettings {
  enabled: boolean;
  design: ProgressDesign;
  /** "interactive": questions only; "all": every visible slide. */
  count: 'interactive' | 'all';
  position: 'top' | 'bottom';
  /** Also on the big screen. */
  on_screen?: boolean;
  /** Hide while a quiz countdown runs. */
  hide_countdown?: boolean;
}

/** The server's presenter-paced position (live.ProgressView). */
export interface ProgressView {
  current: number;
  total: number;
  counted: boolean;
}

/** What a meter draws. */
export interface Progress {
  /** 1-based number of the item shown now (0: none yet). */
  current: number;
  total: number;
  /** How much is filled: the current position (presenter pace) or the answered questions (self-paced). */
  done: number;
  /** Whether the item shown now is itself counted (false on a content slide between questions). */
  counted: boolean;
  unit: 'question' | 'slide';
  /** The total is an estimate (self-paced skip logic). */
  estimate: boolean;
  /** Self-paced: the participant answers at their own pace, so the text names answered questions. */
  selfPaced: boolean;
}

/** Most segments, dots or milestones drawn one by one; longer decks draw a continuous track. */
export const MAX_STEPS = 20;
export const MAX_MILESTONES = 12;

export function defaultProgress(): ProgressSettings {
  return { enabled: true, design: 'bar', count: 'interactive', position: 'top' };
}

export function isDesign(d: unknown): d is ProgressDesign {
  return typeof d === 'string' && (PROGRESS_DESIGNS as readonly string[]).includes(d);
}

/** Settings with defaults applied, or null when the meter is off. */
export function progressSettings(s: Partial<ProgressSettings> | undefined | null): ProgressSettings | null {
  return s?.enabled ? withDefaults(s) : null;
}

/** Settings with defaults applied (switched off ones keep their choices). */
export function withDefaults(s: Partial<ProgressSettings> | undefined | null): ProgressSettings {
  s = s ?? {};
  const out: ProgressSettings = {
    enabled: !!s.enabled,
    design: isDesign(s.design) ? s.design : 'bar',
    count: s.count === 'all' ? 'all' : 'interactive',
    position: s.position === 'bottom' ? 'bottom' : 'top',
  };
  // The optional switches are left out when off, as the server stores them.
  if (s.on_screen) out.on_screen = true;
  if (s.hide_countdown) out.hide_countdown = true;
  return out;
}

const clampInt = (n: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, Math.round(Number.isFinite(n) ? n : lo)));

/** The meter for the presenter pace, from the server's position. */
export function fromView(v: ProgressView | undefined | null, count: ProgressSettings['count']): Progress | null {
  if (!v || !(v.total > 0)) return null;
  const total = clampInt(v.total, 1, 100000);
  const current = clampInt(v.current, 0, total);
  return { current, total, done: current, counted: !!v.counted && current > 0, unit: count === 'all' ? 'slide' : 'question', estimate: false, selfPaced: false };
}

/**
 * The meter for a self-paced survey: index is the 0-based question shown,
 * total the questions on the participant's path, answered how many of them
 * they answered. With skip logic the path can still change, so the total is
 * an estimate.
 */
export function selfPaced(index: number, total: number, answered: number, estimate: boolean): Progress | null {
  if (!(total > 0)) return null;
  const t = clampInt(total, 1, 100000);
  return { current: clampInt(index + 1, 1, t), total: t, done: clampInt(answered, 0, t), counted: true, unit: 'question', estimate, selfPaced: true };
}

/** Filled share, 0–1. */
export function fraction(p: Progress): number {
  return p.total > 0 ? Math.max(0, Math.min(1, p.done / p.total)) : 0;
}

/** Filled share in whole percent. */
export function percent(p: Progress): number {
  return Math.round(fraction(p) * 100);
}

type Tr = (key: string, params?: Record<string, string | number>) => string;

/** A locale-formatted percentage ("38 %" in Swedish, "38%" in English). */
export function formatPercent(p: Progress, lang: string): string {
  try {
    return new Intl.NumberFormat(locale(lang), { style: 'percent', maximumFractionDigits: 0 }).format(percent(p) / 100);
  } catch {
    return percent(p) + ' %';
  }
}

/**
 * The full sentence for screen readers (aria-valuetext) and the numbers
 * design: "Question 3 of 8", "2 of 8 questions done" between questions,
 * "Question 3 of about 8, 2 answered" in a self-paced survey with skip logic.
 */
export function progressText(p: Progress, t: Tr): string {
  const total = p.total;
  if (p.selfPaced) {
    const key = p.estimate ? 'progress.selfPacedAbout' : 'progress.selfPaced';
    return t(key, { n: p.current, total, answered: p.done });
  }
  if (!p.counted) return t(p.unit === 'slide' ? 'progress.slidesDone' : 'progress.questionsDone', { n: p.current, total });
  return t(p.unit === 'slide' ? 'progress.slideOf' : 'progress.questionOf', { n: p.current, total });
}

/** The short visible figure next to a graphical meter ("3/8", "3/~8"). */
export function shortText(p: Progress): string {
  return `${p.selfPaced ? p.done : p.current}/${p.estimate ? '~' : ''}${p.total}`;
}

export type StepState = 'done' | 'current' | 'todo';

/**
 * One state per counted item (steps and dots designs), or null when there
 * are too many to draw one by one. Presenter pace: items before the current
 * one are done; self-paced: the answered count is done and the shown
 * question is current.
 */
export function steps(p: Progress, max = MAX_STEPS): StepState[] | null {
  if (p.total > max) return null;
  const out: StepState[] = [];
  for (let i = 1; i <= p.total; i++) {
    if (p.selfPaced) out.push(i <= p.done ? 'done' : i === p.current ? 'current' : 'todo');
    else out.push(i < p.current || (i === p.current && !p.counted) ? 'done' : i === p.current ? 'current' : 'todo');
  }
  return out;
}

/** Ring design: circumference and dash offset of a circle of radius r. */
export function ring(p: Progress, r = 16): { circumference: number; offset: number } {
  const c = 2 * Math.PI * r;
  return { circumference: c, offset: c * (1 - fraction(p)) };
}

/** Milestones along a road: positions in percent of the road's length, or null for a long deck. */
export function milestones(p: Progress, max = MAX_MILESTONES): { at: number; state: StepState }[] | null {
  const st = steps(p, max);
  if (!st) return null;
  return st.map((state, i) => ({ at: st.length === 1 ? 100 : (i / (st.length - 1)) * 100, state }));
}

/**
 * Gauge design: a half circle from -90° (empty) to +90° (full); returns the
 * needle angle and the end point of the filled arc on a circle of radius r
 * centred at (cx, cy).
 */
export function gauge(p: Progress, r = 40, cx = 50, cy = 50): { angle: number; x: number; y: number; large: 0 | 1 } {
  const f = fraction(p);
  const angle = -90 + 180 * f;
  const rad = ((angle - 90) * Math.PI) / 180;
  return { angle, x: round2(cx + r * Math.cos(rad)), y: round2(cy + r * Math.sin(rad)), large: 0 };
}

const round2 = (n: number) => Math.round(n * 100) / 100;

/**
 * Whether the meter is hidden right now: while a countdown runs, when the
 * presenter asked for that. That is a quiz countdown, or a running slide
 * countdown (the presenter's clock, or a participant's own clock in a
 * self-paced survey).
 */
export function hiddenNow(
  s: ProgressSettings,
  slideType: string | undefined,
  quiz: { revealed: boolean } | undefined | null,
  timer?: { running: boolean } | null,
): boolean {
  if (!s.hide_countdown) return false;
  if (slideType === 'quiz') return !!quiz && !quiz.revealed;
  return !!timer?.running;
}

/** A sample for the settings previews: question 3 of 8. */
export const SAMPLE: Progress = { current: 3, total: 8, done: 3, counted: true, unit: 'question', estimate: false, selfPaced: false };
