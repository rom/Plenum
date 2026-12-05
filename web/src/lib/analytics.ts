// Analytics over time: types of the analytics API and the pure helpers the
// Analytics view uses (reference lists, metric choice, trend series, chart
// geometry and value formatting).

import type { TableFormat } from './exportformats';
import { formatNumber } from './format';

export interface RunSession {
  id: string;
  seq: number;
  label: string;
  cohort: string;
  started_at: number;
  ended_at: number;
  closed: boolean;
  created_at: number;
  open: boolean;
  participants: number;
  rounds: number;
  suppressed?: boolean;
}

export interface CohortSummary {
  label: string;
  sessions: number;
  participants: number;
  suppressed?: boolean;
}

export interface AnalyticsQuestion {
  slide_id: string;
  number: number;
  title: string;
  type: string;
}

export interface AnalyticsOverview {
  presentation: { id: string; title: string };
  min_group: number;
  sessions: RunSession[];
  cohorts: CohortSummary[];
  questions: AnalyticsQuestion[];
  can_edit: boolean;
  can_present: boolean;
}

export interface Group {
  ref: string;
  kind: 'session' | 'round' | 'cohort';
  label: string;
  sessions: number;
  started_at?: number;
  participants: number;
  suppressed?: boolean;
}

export interface Stat {
  id: string;
  label: string;
  count: number;
  mean: number;
  min: number;
  distribution: number[];
}

export interface QuestionResult {
  slide_id: string;
  respondents: number;
  participation: number;
  suppressed?: boolean;
  statements?: Stat[];
  /** How the answers are spread out; absent when suppressed. */
  spread?: import('./spread').Spread;
}

export interface Row {
  key: string;
  item: string;
  metric: string;
  a: number | null;
  b: number | null;
  delta: number | null;
}

export interface QuestionComparison {
  slide_id: string;
  number: number;
  title: string;
  type: string;
  a: QuestionResult;
  b: QuestionResult;
  rows: Row[];
}

export interface Comparison {
  a: Group;
  b: Group;
  questions: QuestionComparison[];
}

export interface Value {
  key: string;
  item: string;
  metric: string;
  value: number | null;
}

export interface TrendPoint {
  group: Group;
  values: Value[];
}

export interface Trend {
  slide_id: string;
  by: 'session' | 'cohort';
  min_group: number;
  points: TrendPoint[];
}

export interface RefOption {
  value: string;
  label: string;
  kind: 'session' | 'round' | 'cohort';
}

/** Metrics whose values are percentages (0–100). */
export const percentMetrics = new Set(['participation', 'share', 'correct', 'before_share', 'after_share', 'win_rate', 'confident']);

export function sessionLabel(s: Pick<RunSession, 'label' | 'seq'>): string {
  return s.label || '#' + s.seq;
}

export const sessionRef = (id: string) => 'session:' + id;
export const roundRef = (id: string, k: number) => `round:${id}:${k}`;
export const cohortRef = (label: string) => 'cohort:' + label;

/** Everything that can be compared: sessions, rounds of sessions that had
 * more than one, then cohorts. roundLabel formats "round k of session". */
export function refOptions(sessions: RunSession[], cohorts: CohortSummary[], roundLabel: (session: string, k: number) => string): RefOption[] {
  const out: RefOption[] = sessions.map((s) => ({ value: sessionRef(s.id), label: sessionLabel(s), kind: 'session' }));
  for (const s of sessions) {
    if (s.rounds < 2) continue;
    for (let k = 1; k <= Math.min(s.rounds, 50); k++) out.push({ value: roundRef(s.id, k), label: roundLabel(sessionLabel(s), k), kind: 'round' });
  }
  for (const c of cohorts) out.push({ value: cohortRef(c.label), label: c.label, kind: 'cohort' });
  return out;
}

/** The default comparison: the two latest sessions, or the first two rounds
 * of a single session, or the session with itself. */
export function defaultPair(sessions: RunSession[]): [string, string] | null {
  if (!sessions.length) return null;
  const last = sessions[sessions.length - 1];
  if (sessions.length > 1) return [sessionRef(sessions[sessions.length - 2].id), sessionRef(last.id)];
  if (last.rounds > 1) return [roundRef(last.id, 1), roundRef(last.id, 2)];
  return [sessionRef(last.id), sessionRef(last.id)];
}

/** Rows to show as figures: distributions are shown separately. */
export function figureRows(rows: Row[]): Row[] {
  return rows.filter((r) => !r.key.startsWith('dist:'));
}

/** The metrics a trend can plot, in first-seen order (no distributions). */
export function trendMetrics(points: TrendPoint[]): Value[] {
  const seen = new Set<string>();
  const out: Value[] = [];
  for (const p of points)
    for (const v of p.values) {
      if (seen.has(v.key) || v.key.startsWith('dist:')) continue;
      seen.add(v.key);
      out.push({ key: v.key, item: v.item, metric: v.metric, value: null });
    }
  return out;
}

export interface SeriesPoint {
  label: string;
  value: number | null;
  participants: number;
  suppressed: boolean;
  startedAt?: number;
}

export function series(points: TrendPoint[], key: string): SeriesPoint[] {
  return points.map((p) => ({
    label: p.group.label,
    value: p.values.find((v) => v.key === key)?.value ?? null,
    participants: p.group.participants,
    suppressed: !!p.group.suppressed,
    startedAt: p.group.started_at,
  }));
}

/** A round upper bound for an axis: 1, 2 or 5 × 10^n. */
export function niceMax(v: number): number {
  if (!Number.isFinite(v) || v <= 0) return 1;
  const p = Math.pow(10, Math.floor(Math.log10(v)));
  return [1, 2, 5].map((m) => m * p).find((x) => v <= x) ?? 10 * p;
}

export function axisMax(values: (number | null)[], metric: string): number {
  if (percentMetrics.has(metric)) return 100;
  const vals = values.filter((v): v is number => v !== null && Number.isFinite(v));
  const top = Math.max(0, ...vals.map(Math.abs));
  return niceMax(top);
}

export interface Bar {
  x: number;
  y: number;
  width: number;
  height: number;
  value: number | null;
  label: string;
}

/** Column geometry in a width × height box (bars grow from the bottom;
 * negative values are drawn as zero-height columns). */
export function bars(pts: SeriesPoint[], metric: string, width: number, height: number): { bars: Bar[]; max: number } {
  const max = axisMax(
    pts.map((p) => p.value),
    metric,
  );
  const n = Math.max(1, pts.length);
  const slot = width / n;
  const w = Math.max(2, Math.min(64, slot * 0.6));
  return {
    max,
    bars: pts.map((p, i) => {
      const v = p.value === null ? 0 : Math.max(0, Math.min(max, p.value));
      const h = (v / max) * height;
      return { x: i * slot + (slot - w) / 2, y: height - h, width: w, height: h, value: p.value, label: p.label };
    }),
  };
}

export function formatValue(v: number | null, metric: string, lang = 'en'): string {
  if (v === null || !Number.isFinite(v)) return '–';
  const n = formatNumber(v, lang, metric === 'respondents' || metric === 'count' ? 0 : 1);
  return percentMetrics.has(metric) ? n + (lang === 'en' ? '%' : ' %') : n;
}

/** A signed delta; percentages are in percentage points ("pp"). */
export function formatDelta(d: number | null, metric: string, lang = 'en'): string {
  if (d === null || !Number.isFinite(d)) return '–';
  const n = formatNumber(Math.abs(d), lang, metric === 'respondents' || metric === 'count' ? 0 : 1);
  const sign = d > 0 ? '+' : d < 0 ? '−' : '±';
  return sign + n + (percentMetrics.has(metric) ? ' pp' : '');
}

export type Direction = 'up' | 'down' | 'same' | 'none';

export function direction(d: number | null): Direction {
  if (d === null || !Number.isFinite(d)) return 'none';
  return d > 0 ? 'up' : d < 0 ? 'down' : 'same';
}

/** Arrow glyphs that carry the direction as text, not only as colour. */
export const arrows: Record<Direction, string> = { up: '▲', down: '▼', same: '=', none: '' };

export function analyticsExportURL(id: string, format: TableFormat, a: string, b: string): string {
  return `/api/v1/presentations/${encodeURIComponent(id)}/analytics/export/${format}?a=${encodeURIComponent(a)}&b=${encodeURIComponent(b)}`;
}

export function compareURL(id: string, a: string, b: string): string {
  return `/api/v1/presentations/${encodeURIComponent(id)}/analytics/compare?a=${encodeURIComponent(a)}&b=${encodeURIComponent(b)}`;
}

export function trendURL(id: string, slide: string, by: 'session' | 'cohort'): string {
  return `/api/v1/presentations/${encodeURIComponent(id)}/analytics/trend?slide=${encodeURIComponent(slide)}&by=${by}`;
}

/** A compact text form of a scale distribution: "1: 2 · 2: 5 · …". */
export function distributionText(st: Stat | undefined): string {
  if (!st || !st.distribution?.length) return '–';
  return st.distribution.map((c, i) => `${st.min + i}: ${c}`).join(' · ');
}
