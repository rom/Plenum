// Rehearsal and demo runs: a private copy of a presentation, run on the
// server in a sandbox with a simulated audience. Nothing is stored.

import type { RehearsalMode, SlideType } from './types';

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
}

export interface RehearsalSummary {
  mode: RehearsalMode;
  seconds: number;
  synthetic: number;
  real_participants: number;
  stats: { joined: number; answers: number; changed: number; questions: number; upvotes: number; reactions: number; refused: number };
  slides: SlideSummary[];
  busiest: string[];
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
