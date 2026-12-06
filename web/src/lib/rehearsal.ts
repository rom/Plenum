// Rehearsal and demo runs: a private copy of a presentation, run on the
// server in a sandbox with a simulated audience. Nothing is stored.

import type { LeaderEntry, RehearsalMode, Slide, SlideType } from './types';
import { isInteractive, slideProblems } from './slides';

export interface RehearsalSettings {
  enabled: boolean;
  demo_enabled: boolean;
  max_participants: number;
  default_participants: number;
  default_skill: number;
  real_joiners: number;
}

export interface RehearsalRun {
  id: string;
  presentation_id: string;
  title: string;
  code: string;
  mode: RehearsalMode;
  allow_join: boolean;
  participants: number;
  started_at: number;
  expires_at: number;
}

export interface RehearsalStart {
  mode: RehearsalMode;
  participants: number;
  /** 0..1: share of quiz answers a typical participant gets right. */
  skill: number;
  allow_join: boolean;
  seed?: number;
}

export interface SlideSummary {
  index: number;
  id: string;
  title: string;
  type: SlideType;
  seconds: number;
  responses: number;
  interactions: number;
  /** The countdown or quiz time limit in seconds (absent: none). */
  planned?: number;
  hidden?: boolean;
  /** The most chosen options or words (at most four). */
  mini?: { label: string; count: number; correct?: boolean }[];
}

export interface RehearsalSummary {
  mode: RehearsalMode;
  seconds: number;
  synthetic: number;
  real_participants: number;
  stats: { joined: number; answers: number; changed: number; questions: number; upvotes: number; reactions: number; refused: number };
  slides: SlideSummary[];
  busiest: string[];
  /** A sample of the quiz leaderboard (top five). */
  leaders?: LeaderEntry[];
}

export const MIN_PARTICIPANTS = 5;
export const SPEEDS = [0.5, 1, 2, 4, 8] as const;

/** Base path of a run's API (console, stream, control, projector, Q&A). */
export function runBase(rid: string): string {
  return '/api/v1/rehearsals/' + encodeURIComponent(rid);
}

export function consoleURL(rid: string): string {
  return '/rehearse/' + encodeURIComponent(rid);
}

export function screenURL(rid: string): string {
  return consoleURL(rid) + '/screen';
}

/** Clamps a requested audience size to what the server allows. */
export function clampParticipants(n: number, max: number): number {
  const hi = Math.max(MIN_PARTICIPANTS, max || 500);
  if (!Number.isFinite(n)) return Math.min(30, hi);
  return Math.min(hi, Math.max(MIN_PARTICIPANTS, Math.round(n)));
}

/** Audience skill presets (fraction of quiz answers right). */
export const SKILLS = [
  { key: 'low', value: 0.3 },
  { key: 'medium', value: 0.6 },
  { key: 'high', value: 0.9 },
] as const;

export function skillKey(v: number): 'low' | 'medium' | 'high' {
  let best: (typeof SKILLS)[number] = SKILLS[0];
  for (const s of SKILLS) if (Math.abs(s.value - v) < Math.abs(best.value - v)) best = s;
  return best.key;
}

/** "1m 05s" style duration for the summary. */
export function duration(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const r = s % 60;
  if (h) return `${h}h ${String(m).padStart(2, '0')}m`;
  if (m) return `${m}m ${String(r).padStart(2, '0')}s`;
  return `${r}s`;
}

/** Slides of the summary the presenter showed or that got answers, in deck order. */
export function shownSlides(sum: RehearsalSummary): SlideSummary[] {
  return (sum.slides ?? []).filter((s) => s.seconds > 0 || s.responses > 0);
}

/** The busiest slides as summary rows, in the server's order. */
export function busiestSlides(sum: RehearsalSummary): SlideSummary[] {
  const byId = new Map((sum.slides ?? []).map((s) => [s.id, s]));
  return (sum.busiest ?? []).map((id) => byId.get(id)).filter((s): s is SlideSummary => !!s);
}

/** Share (0..100) of the longest slide time, for the summary bars. */
export function barWidth(s: SlideSummary, all: SlideSummary[]): number {
  const max = Math.max(0, ...all.map((x) => x.seconds));
  return max > 0 ? Math.round((s.seconds / max) * 100) : 0;
}

/** i18n key for a start error code from the server ('' when not specific). */
export function startErrorKey(code: string | undefined): string {
  switch (code) {
    case 'rehearsal_disabled':
      return 'rehearsal.disabled';
    case 'demo_disabled':
      return 'rehearsal.demoDisabled';
    case 'rehearsal_busy':
      return 'rehearsal.busy';
    case 'rate_limited':
      return 'rehearsal.tooMany';
    default:
      return '';
  }
}

// ---------- the richer summary ----------

/** Seconds a slide is expected to take when it has no countdown, by kind. */
export const EXPECTED = { content: 30, question: 60, quizReveal: 15, other: 20 } as const;

/** The expected time of a slide: its countdown, a quiz's time limit plus the reveal, or a typical time for its kind. */
export function expectedSeconds(s: Pick<SlideSummary, 'type' | 'planned'>): number {
  if (s.type === 'quiz') return (s.planned || 20) + EXPECTED.quizReveal;
  if (s.planned) return s.planned;
  if (s.type === 'content') return EXPECTED.content;
  return isInteractive(s.type) ? EXPECTED.question : EXPECTED.other;
}

/** The estimate of the whole run: the expected time of every slide that is not hidden. */
export function estimateSeconds(sum: RehearsalSummary): number {
  return (sum.slides ?? []).filter((s) => !s.hidden).reduce((a, s) => a + expectedSeconds(s), 0);
}

export type Pace = 'over' | 'under' | 'ok' | 'none';

/** How the time spent compares with the plan: over a quarter more, under half, or about right ('none' without a plan or not shown). */
export function paceOf(spent: number, planned: number): Pace {
  if (!(planned > 0) || !(spent > 0)) return 'none';
  if (spent > planned * 1.25) return 'over';
  if (spent < planned * 0.5) return 'under';
  return 'ok';
}

/** Slides that were neither shown nor answered, split into hidden ones and skipped visible ones. */
export function notShown(sum: RehearsalSummary): { hidden: SlideSummary[]; skipped: SlideSummary[] } {
  const rest = (sum.slides ?? []).filter((s) => !(s.seconds > 0) && !(s.responses > 0));
  return { hidden: rest.filter((s) => s.hidden), skipped: rest.filter((s) => !s.hidden) };
}

/** Text limits above which a slide is hard to read on the big screen. */
export const LONG = { title: 120, body: 600, option: 80 } as const;

export interface SlideProblem {
  index: number;
  id: string;
  title: string;
  /** i18n keys of the problems. */
  keys: string[];
}

/**
 * Problems found in the deck: the editor's slideProblems (empty options,
 * missing answers, …) plus pictures without a text alternative, slides
 * without a countdown in a deck that is otherwise timed, and texts too long
 * to read on the big screen.
 */
export function deckProblems(slides: Slide[]): SlideProblem[] {
  const timable = slides.filter((s) => isInteractive(s.type) && s.type !== 'quiz' && !s.hidden);
  const timed = timable.filter((s) => (s.timer ?? 0) > 0).length;
  const timedDeck = timed > 0 && timed >= timable.length / 2;
  const out: SlideProblem[] = [];
  slides.forEach((s, index) => {
    const keys = [...slideProblems(s)];
    const add = (k: string) => !keys.includes(k) && keys.push(k);
    if (s.image && !(s.image_alt ?? '').trim()) add('rehearsal.problem.alt');
    if ((s.options ?? []).some((o) => o.image && !(o.alt ?? '').trim())) add('rehearsal.problem.optionAlt');
    if (timedDeck && !s.hidden && isInteractive(s.type) && s.type !== 'quiz' && !((s.timer ?? 0) > 0)) add('rehearsal.problem.noTimer');
    if ([...(s.title ?? '')].length > LONG.title) add('rehearsal.problem.longTitle');
    if ([...(s.body ?? '')].length > LONG.body) add('rehearsal.problem.longBody');
    if ((s.options ?? []).some((o) => [...(o.label ?? '')].length > LONG.option)) add('rehearsal.problem.longOption');
    if (keys.length) out.push({ index, id: s.id, title: s.title, keys });
  });
  return out;
}

/** Tips (i18n keys) from what the run showed. */
export function rehearsalTips(sum: RehearsalSummary, problems: SlideProblem[]): string[] {
  const tips: string[] = [];
  const est = estimateSeconds(sum);
  if (est > 0 && sum.seconds > est * 1.25) tips.push('rehearsal.tip.overTime');
  if ((sum.slides ?? []).some((s) => paceOf(s.seconds, s.planned ?? 0) === 'over')) tips.push('rehearsal.tip.overSlide');
  if (notShown(sum).skipped.length) tips.push('rehearsal.tip.skipped');
  const joined = sum.stats?.joined ?? 0;
  if (joined > 0 && (sum.slides ?? []).some((s) => isInteractive(s.type) && s.seconds > 0 && s.responses < joined / 2)) tips.push('rehearsal.tip.lowResponses');
  if (problems.length) tips.push('rehearsal.tip.problems');
  if (!tips.length) tips.push('rehearsal.tip.allGood');
  return tips;
}

/** The per-slide table as CSV (for download): slide, title, type, seconds, planned, responses, top answer. */
export function summaryCSV(sum: RehearsalSummary): string {
  const q = (v: string | number) => {
    const s = String(v);
    // Cells that a spreadsheet would run as a formula are quoted with a leading apostrophe.
    const safe = /^[=+\-@\t\r]/.test(s) ? "'" + s : s;
    return /[",\n;]/.test(safe) ? '"' + safe.replace(/"/g, '""') + '"' : safe;
  };
  const rows = [['slide', 'title', 'type', 'seconds', 'planned', 'hidden', 'responses', 'top answer']];
  for (const s of sum.slides ?? []) {
    const top = s.mini?.[0];
    rows.push([String(s.index + 1), s.title, s.type, String(Math.round(s.seconds)), String(s.planned ?? ''), s.hidden ? 'yes' : '', String(s.responses), top ? `${top.label} (${top.count})` : '']);
  }
  return rows.map((r) => r.map(q).join(',')).join('\n') + '\n';
}
