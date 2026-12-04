// Helpers of the exercise types (quadrant notes, prediction, before/after,
// best–worst, pairwise), two-axis positioning and confidence ratings.
// The schedules mirror internal/model/exercises.go exactly: the server
// rejects best–worst and pairwise answers that do not use the
// participant's own sets or pairs.
import type { Slide } from './types';
import { MATRIX_MAX } from './interactive';
import { locale } from './format';

/** Matrix coordinates run from 0 to MATRIX_MAX (10); people see them as 0–100. */
export { MATRIX_MAX };

/** Positioning presets (internal/model/positioning.go); '' is custom. */
export const matrixPresets = [
  'effort_impact', 'likelihood_consequence', 'urgency_importance', 'interest_influence', 'confidence_impact',
  'readiness_criticality', 'feasibility_desirability', 'knowledge_confidence', 'value_risk', 'detection_impact',
] as const;

/** Quadrant brainstorm presets; '' is custom. */
export const quadrantPresets = ['swot', 'start_stop', 'four_ls'] as const;


/** Confidence levels 1–4; ConfidentFrom and above count as confident. */
export const CONFIDENCE_LEVELS = [1, 2, 3, 4];
export const CONFIDENT_FROM = 3;

/** A matrix coordinate as shown to people (0–100). */
export const pos100 = (v: number) => Math.round(v * 100) / 10;

/** Snaps a matrix coordinate to the slide's grid (model.Slide.SnapMatrix). */
export function snapMatrix(s: Pick<Slide, 'steps'>, v: number): number {
  const steps = s.steps ?? 0;
  if (steps < 2) return Math.round(v * 10) / 10;
  const unit = MATRIX_MAX / (steps - 1);
  return Math.round(Math.round(v / unit) * unit * 1e4) / 1e4;
}

/** The keyboard step of a matrix axis. */
export function matrixStep(s: Pick<Slide, 'steps'>): number {
  const steps = s.steps ?? 0;
  return steps < 2 ? 0.5 : MATRIX_MAX / (steps - 1);
}

/** Deterministic generator shared with the server: FNV-1a seed over the key's code points, then mulberry32. */
export function rng(key: string): () => number {
  let x = 0x811c9dc5;
  for (const ch of key) x = Math.imul(x ^ ch.codePointAt(0)!, 0x01000193) >>> 0;
  return () => {
    x = (x + 0x6d2b79f5) >>> 0;
    let t = x;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return (t ^ (t >>> 14)) >>> 0;
  };
}

const scheduleKey = (s: Slide, pid: string, what: string) => `${pid}\0${s.id}\0${what}`;

function insertionSort(idx: number[], less: (a: number, b: number) => boolean) {
  for (let i = 1; i < idx.length; i++) {
    for (let j = i; j > 0 && less(idx[j], idx[j - 1]); j--) [idx[j], idx[j - 1]] = [idx[j - 1], idx[j]];
  }
}

/** Option ids shown to a participant in each round of a best–worst slide. */
export function bestWorstSets(s: Slide, pid: string): string[][] {
  const opts = s.options ?? [];
  const n = opts.length;
  const rounds = s.rounds ?? 0;
  if (s.type !== 'best_worst' || n === 0 || rounds <= 0) return [];
  const k = Math.min(Math.max(s.set_size ?? 1, 1), n);
  const next = rng(scheduleKey(s, pid, 'bw'));
  const cnt = new Array<number>(n).fill(0);
  const out: string[][] = [];
  for (let r = 0; r < rounds; r++) {
    const keys = opts.map(() => next());
    const idx = opts.map((_, i) => i);
    insertionSort(idx, (a, b) => (cnt[a] !== cnt[b] ? cnt[a] < cnt[b] : keys[a] < keys[b]));
    const set = idx.slice(0, k);
    for (const i of set) cnt[i]++;
    out.push(set.map((i) => opts[i].id));
  }
  return out;
}

/** The pairs (left, right option id) shown to a participant on a pairwise slide. */
export function pairwiseSchedule(s: Slide, pid: string): [string, string][] {
  const opts = s.options ?? [];
  const n = opts.length;
  if (s.type !== 'pairwise' || n < 2 || (s.rounds ?? 0) <= 0) return [];
  const next = rng(scheduleKey(s, pid, 'pairs'));
  const all: { i: number; j: number; key: number; used: boolean }[] = [];
  for (let i = 0; i < n; i++) for (let j = i + 1; j < n; j++) all.push({ i, j, key: 0, used: false });
  for (const p of all) p.key = next();
  const cnt = new Array<number>(n).fill(0);
  let prev = [-1, -1];
  const rounds = Math.min(s.rounds ?? 0, all.length);
  const cost = (p: (typeof all)[number]): [number, number] => [cnt[p.i] + cnt[p.j], prev.includes(p.i) || prev.includes(p.j) ? 1 : 0];
  const out: [string, string][] = [];
  for (let r = 0; r < rounds; r++) {
    let best: (typeof all)[number] | undefined;
    for (const p of all) {
      if (p.used) continue;
      if (!best) {
        best = p;
        continue;
      }
      const [c1, s1] = cost(p);
      const [c2, s2] = cost(best);
      if (c1 < c2 || (c1 === c2 && (s1 < s2 || (s1 === s2 && p.key < best.key)))) best = p;
    }
    best!.used = true;
    cnt[best!.i]++;
    cnt[best!.j]++;
    prev = [best!.i, best!.j];
    let a = opts[best!.i].id;
    let b = opts[best!.j].id;
    if ((next() & 1) === 1) [a, b] = [b, a];
    out.push([a, b]);
  }
  return out;
}

/** Best–worst score (−1..1) as a signed percentage text. */
export function scoreText(score: number, lang = 'en'): string {
  const v = Math.round(score * 100);
  const n = new Intl.NumberFormat(locale(lang), { signDisplay: 'exceptZero' }).format(v);
  return n.replace('-', '−');
}

/** Whether a slide type can ask for a confidence rating. */
export function confidenceAllowed(s: Pick<Slide, 'type'>): boolean {
  return s.type === 'quiz' || s.type === 'multiple_choice' || s.type === 'image_choice' || s.type === 'yes_no';
}

/** Default live phase of a phased slide ('' when the slide has none). */
export function phaseOf(s: Pick<Slide, 'type' | 'phase'>): string {
  if (s.type === 'prediction') return s.phase === 'reflect' ? 'reflect' : 'predict';
  if (s.type === 'before_after') return s.phase === 'after' ? 'after' : 'before';
  return '';
}

/** Scale values of a before/after slide. */
export function scaleValues(s: Pick<Slide, 'scale_min' | 'scale_max'>): number[] {
  const lo = s.scale_min ?? 1;
  const hi = s.scale_max ?? 5;
  return Array.from({ length: Math.max(0, hi - lo + 1) }, (_, i) => lo + i);
}
