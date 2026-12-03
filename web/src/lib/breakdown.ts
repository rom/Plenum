// "Break down by…", session insights, the report builder and the usage
// dashboard: API types and the pure helpers their views use (URLs, row
// labels, chart geometry, report specs). The server suppresses small
// groups; nothing here can show more than it sends.

import type { TableFormat } from './exportformats';
import { formatNumber } from './format';

export interface BreakdownQuestion {
  slide_id: string;
  number: number;
  title: string;
  type: string;
}

export interface BreakdownColumn {
  id: string;
  label: string;
  correct?: boolean;
}

export interface BreakdownTarget extends BreakdownQuestion {
  kind: 'choice' | 'scale';
  statements?: BreakdownColumn[];
}

export interface SessionRef {
  id: string;
  seq: number;
  label: string;
  started_at: number;
}

export interface BreakdownOptions {
  sources: BreakdownQuestion[];
  targets: BreakdownTarget[];
  sessions: SessionRef[];
  min_group: number;
  org_min_group: number;
  can_edit: boolean;
  can_present: boolean;
}

export type RowKind = 'group' | 'no_answer' | 'other' | 'total';

export interface BreakdownRow {
  key: string;
  label: string;
  kind: RowKind;
  n: number;
  counts: number[] | null;
  row_pct: number[] | null;
  col_pct: number[] | null;
  mean?: number;
  median?: number;
  nps?: number;
  merged?: string[];
}

export interface Breakdown {
  session_id: string;
  session_label: string;
  source: BreakdownQuestion;
  target: BreakdownQuestion;
  statement?: string;
  statement_label?: string;
  kind: 'choice' | 'scale';
  min_group: number;
  columns: BreakdownColumn[];
  rows: BreakdownRow[];
  total: BreakdownRow;
  source_only: number;
  target_only: number;
  suppressed?: boolean;
}

export interface BreakdownSpec {
  source: string;
  target: string;
  statement?: string;
}

/** Query string of a breakdown request. */
export function breakdownQuery(spec: BreakdownSpec, session = ''): string {
  const q = new URLSearchParams({ source: spec.source, target: spec.target });
  if (spec.statement) q.set('statement', spec.statement);
  if (session) q.set('session', session);
  return q.toString();
}

export function breakdownURL(id: string, spec: BreakdownSpec, session = ''): string {
  return `/api/v1/presentations/${encodeURIComponent(id)}/breakdown?${breakdownQuery(spec, session)}`;
}

export function breakdownExportURL(id: string, format: TableFormat, spec: BreakdownSpec, session = ''): string {
  return `/api/v1/presentations/${encodeURIComponent(id)}/breakdown/export/${format}?${breakdownQuery(spec, session)}`;
}

/** Texts a row label needs, in the UI language. */
export interface RowTexts {
  noAnswer: string;
  other: string;
  total: string;
}

export function rowLabel(r: BreakdownRow, tx: RowTexts): string {
  if (r.kind === 'no_answer') return tx.noAnswer;
  if (r.kind === 'other') return tx.other;
  if (r.kind === 'total') return tx.total;
  return r.label;
}

/** The names of the groups merged into "Other", "" being "No answer". */
export function mergedNames(r: BreakdownRow, noAnswer: string): string {
  return (r.merged ?? []).map((m) => m || noAnswer).join(', ');
}

/** Default source and target: the first source and the first other target. */
export function defaultSpec(o: Pick<BreakdownOptions, 'sources' | 'targets'>): BreakdownSpec | null {
  const src = o.sources[0];
  if (!src) return null;
  const tgt = o.targets.find((t) => t.slide_id !== src.slide_id);
  return tgt ? { source: src.slide_id, target: tgt.slide_id } : null;
}

/** Whether a spec is complete and names two different questions. */
export function validSpec(s: BreakdownSpec): boolean {
  return !!s.source && !!s.target && s.source !== s.target;
}

export type Measure = 'count' | 'row' | 'col';

/** The value of cell j of row r for a measure. */
export function cell(r: BreakdownRow, j: number, m: Measure): number {
  const arr = m === 'count' ? r.counts : m === 'row' ? r.row_pct : r.col_pct;
  return arr?.[j] ?? 0;
}

export function cellText(r: BreakdownRow, j: number, m: Measure, lang: string): string {
  const v = cell(r, j, m);
  return m === 'count' ? formatNumber(v, lang) : `${formatNumber(v, lang, 1)} %`;
}

export interface GroupedBar {
  x: number;
  y: number;
  width: number;
  height: number;
  series: number; // column index (colour)
  group: number; // row index
  value: number;
}

/**
 * Geometry of a grouped bar chart: one group of bars per row, one bar per
 * column, showing the row percentages (0–100) in a w × h box.
 */
export function groupedBars(rows: BreakdownRow[], columns: number, w: number, h: number): { bars: GroupedBar[]; groupWidth: number } {
  const n = Math.max(1, rows.length);
  const groupWidth = w / n;
  const pad = Math.min(16, groupWidth * 0.15);
  const bw = Math.max(2, (groupWidth - 2 * pad) / Math.max(1, columns));
  const bars: GroupedBar[] = [];
  rows.forEach((r, g) => {
    for (let j = 0; j < columns; j++) {
      const v = Math.max(0, Math.min(100, r.row_pct?.[j] ?? 0));
      const height = (v / 100) * h;
      bars.push({ x: g * groupWidth + pad + j * bw, y: h - height, width: Math.max(1, bw - 2), height, series: j, group: g, value: v });
    }
  });
  return { bars, groupWidth };
}

// ---- insights ----

export interface QuestionQuality {
  slide_id: string;
  number: number;
  title: string;
  type: string;
  respondents: number;
  response_rate: number;
  retention: number;
  drop_off: number;
  median_seconds?: number;
  difficulty?: number;
  discrimination?: number;
}

export interface TimelinePoint {
  at: number;
  joins: number;
  answers: number;
}

export interface QAStats {
  questions: number;
  answered: number;
  answered_rate: number;
  pending: number;
  hidden: number;
  upvotes: number;
  mean_upvotes: number;
  askers: number;
  voters: number;
  top: { body: string; votes: number; status: string }[];
  per_bucket: { at: number; questions: number }[];
}

export interface Insights {
  session_id: string;
  session_label: string;
  min_group: number;
  participants: number;
  joined: number;
  questions: QuestionQuality[];
  bucket_ms: number;
  timeline: TimelinePoint[];
  qa: QAStats;
}

export function insightsURL(id: string, session = ''): string {
  const q = session ? `?session=${encodeURIComponent(session)}` : '';
  return `/api/v1/presentations/${encodeURIComponent(id)}/insights${q}`;
}

export function insightsExportURL(id: string, format: TableFormat, session = ''): string {
  const q = session ? `?session=${encodeURIComponent(session)}` : '';
  return `/api/v1/presentations/${encodeURIComponent(id)}/insights/export/${format}${q}`;
}

/** Discrimination in words: how well a quiz question separates strong and weak participants. */
export function discriminationLevel(d: number | undefined): 'none' | 'low' | 'ok' | 'good' | 'negative' {
  if (d === undefined || d === null) return 'none';
  if (d < 0) return 'negative';
  if (d < 0.2) return 'low';
  if (d < 0.4) return 'ok';
  return 'good';
}

/** Polyline points of a timeline series in a w × h box. */
export function timelinePath(points: TimelinePoint[], key: 'joins' | 'answers', w: number, h: number, maxV: number): string {
  if (!points.length) return '';
  const step = points.length > 1 ? w / (points.length - 1) : 0;
  const m = Math.max(1, maxV);
  return points.map((p, i) => `${Math.round(i * step * 10) / 10},${Math.round((h - (p[key] / m) * h) * 10) / 10}`).join(' ');
}

// ---- report builder ----

export const reportSections = ['summary', 'questions', 'breakdowns', 'quiz', 'qa', 'themes', 'insights', 'ai'] as const;
export type ReportSection = (typeof reportSections)[number];
export const reportFormatsAll = ['pdf', 'pptx', 'docx', 'rtf', 'xlsx', 'csv', 'md', 'svg', 'jpg'] as const;
export type ReportFormat = (typeof reportFormatsAll)[number];

export interface ReportSpec {
  format: ReportFormat;
  sections: ReportSection[];
  sessions: string[];
  breakdowns: BreakdownSpec[];
  data_tables: boolean;
}

export interface SavedReport {
  id: string;
  name: string;
  created_by: string;
  created_at: number;
  updated_at: number;
  spec: ReportSpec;
}

export function defaultReportSpec(): ReportSpec {
  return { format: 'pdf', sections: ['summary', 'questions', 'qa'], sessions: ['current'], breakdowns: [], data_tables: true };
}

/** Toggles v in list, keeping the canonical order of all. */
export function toggle<T extends string>(list: readonly T[], v: T, on: boolean, all: readonly T[]): T[] {
  const set = new Set(list);
  if (on) set.add(v);
  else set.delete(v);
  return all.filter((x) => set.has(x));
}

/** Problems that keep a spec from being built (keys of i18n texts). */
export function specProblems(s: ReportSpec): string[] {
  const out: string[] = [];
  if (!s.sections.length) out.push('report.needSection');
  if (!s.sessions.length) out.push('report.needSession');
  if (s.sections.includes('breakdowns') && !s.breakdowns.some(validSpec)) out.push('report.needBreakdown');
  return out;
}

/** The file name of a downloaded report from a Content-Disposition header. */
export function dispositionName(h: string | null, fallback: string): string {
  const m = /filename="([^"]+)"/.exec(h ?? '');
  return m ? m[1] : fallback;
}

// ---- usage dashboard ----

export interface UsageRow {
  unit_id: string;
  unit: string;
  period: string;
  sessions: number;
  participants: number;
  presenters: number;
}

export interface UsageReport {
  from: string;
  to: string;
  interval: 'day' | 'week' | 'month';
  periods: string[];
  units: { id: string; name: string }[];
  rows: UsageRow[];
  totals: UsageRow[];
}

export function usageQuery(from: string, to: string, interval: string, unit = ''): string {
  const q = new URLSearchParams({ interval });
  if (from) q.set('from', from);
  if (to) q.set('to', to);
  if (unit) q.set('unit', unit);
  return q.toString();
}

/** Sums the rows of one unit over all periods. */
export function unitTotals(rows: UsageRow[]): { unit_id: string; unit: string; sessions: number; participants: number }[] {
  const m = new Map<string, { unit_id: string; unit: string; sessions: number; participants: number }>();
  for (const r of rows) {
    const cur = m.get(r.unit_id) ?? { unit_id: r.unit_id, unit: r.unit, sessions: 0, participants: 0 };
    cur.sessions += r.sessions;
    cur.participants += r.participants;
    m.set(r.unit_id, cur);
  }
  return [...m.values()].sort((a, b) => b.sessions - a.sessions || a.unit.localeCompare(b.unit));
}

/** A session's name in lists: "#2 Spring run", or "#2" without a label. */
export function sessionName(s: Pick<SessionRef, 'seq' | 'label'>): string {
  return s.label ? `#${s.seq} ${s.label}` : `#${s.seq}`;
}
