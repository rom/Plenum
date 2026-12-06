// Sessions (runs) of presentations: the Sessions list, its query, the
// actions on selected runs and links to the results of one run (see
// internal/server/runs.go).

import { exportURL, type ReportFormat } from './wordgroups';

/** One run in the Sessions list. */
export interface RunItem {
  id: string;
  seq: number;
  label: string;
  cohort: string;
  presentation_id: string;
  presentation_title: string;
  access: string;
  started_at: number;
  ended_at: number;
  duration_ms: number;
  status: RunStatus;
  participants: number;
  responses: number;
  can_present: boolean;
}

export type RunStatus = 'live' | 'ended' | 'open';

export interface RunsPage {
  items: RunItem[];
  total: number;
  page: number;
  limit: number;
  scope_all: boolean;
}

export const runSorts = ['newest', 'oldest', 'title', 'longest'] as const;
export type RunSort = (typeof runSorts)[number];

export interface RunFilter {
  q: string;
  status: '' | RunStatus;
  sort: RunSort;
  from: string;
  to: string;
  page: number;
  limit: number;
  all: boolean;
}

export const defaultRunFilter = (): RunFilter => ({ q: '', status: '', sort: 'newest', from: '', to: '', page: 1, limit: 25, all: false });

const DATE = /^\d{4}-\d{2}-\d{2}$/;

/** The list URL of a filter (empty and default values are left out). */
export function runsURL(f: RunFilter): string {
  const q = new URLSearchParams();
  if (f.q.trim()) q.set('q', f.q.trim().slice(0, 200));
  if (f.status) q.set('status', f.status);
  if (f.sort !== 'newest') q.set('sort', f.sort);
  if (DATE.test(f.from)) q.set('from', f.from);
  if (DATE.test(f.to)) q.set('to', f.to);
  if (f.page > 1) q.set('page', String(Math.floor(f.page)));
  if (f.limit !== 25) q.set('limit', String(Math.min(100, Math.max(1, Math.floor(f.limit)))));
  if (f.all) q.set('scope', 'all');
  const s = q.toString();
  return '/api/v1/sessions' + (s ? '?' + s : '');
}

/** Number of pages of a list (at least 1). */
export function pageCount(total: number, limit: number): number {
  return Math.max(1, Math.ceil(total / Math.max(1, limit)));
}

/** "1 h 05 min", "12 min", "45 s"; '' for unknown (0). */
export function runDuration(ms: number): string {
  if (!(ms > 0)) return '';
  const s = Math.round(ms / 1000);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  if (h) return `${h} h ${String(m).padStart(2, '0')} min`;
  if (m) return `${m} min`;
  return `${s} s`;
}

/** The name of a run: its label, or "#seq". */
export function runName(r: { seq: number; label: string }): string {
  return r.label.trim() || '#' + r.seq;
}

/** What can be done with a selection of runs. */
export interface RunActions {
  /** Open the results page of the one selected run. */
  results: boolean;
  /** Build a report: runs of one presentation, at most 10. */
  report: boolean;
  /** Analytics: one run, or two runs of one presentation compared. */
  stats: boolean;
  /** Download each run's results: 1 to 20 runs. */
  export: boolean;
}

export const MAX_REPORT_RUNS = 10;
export const MAX_EXPORT_RUNS = 20;

export function runActions(sel: readonly RunItem[]): RunActions {
  const one = new Set(sel.map((r) => r.presentation_id)).size === 1;
  return {
    results: sel.length === 1,
    report: one && sel.length <= MAX_REPORT_RUNS,
    stats: one && (sel.length === 1 || sel.length === 2),
    export: sel.length > 0 && sel.length <= MAX_EXPORT_RUNS,
  };
}

const enc = encodeURIComponent;

/** The results page of one run. */
export function runResultsPath(r: Pick<RunItem, 'presentation_id' | 'id'>): string {
  return `/results/${enc(r.presentation_id)}?run=${enc(r.id)}`;
}

/** The results page with the report builder preset to these runs. */
export function runReportPath(sel: readonly Pick<RunItem, 'presentation_id' | 'id' | 'started_at'>[]): string {
  const ids = [...sel].sort((a, b) => a.started_at - b.started_at).map((r) => r.id);
  return `/results/${enc(sel[0].presentation_id)}?report=${ids.map(enc).join(',')}#report`;
}

/** Analytics of one run (compared with the one before) or of two runs. */
export function runStatsPath(sel: readonly Pick<RunItem, 'presentation_id' | 'id' | 'started_at'>[]): string {
  const base = `/analytics/${enc(sel[0].presentation_id)}`;
  if (sel.length === 1) return `${base}?session=${enc(sel[0].id)}`;
  const [a, b] = [...sel].sort((x, y) => x.started_at - y.started_at);
  return `${base}?a=${enc('session:' + a.id)}&b=${enc('session:' + b.id)}`;
}

/** The download URL of a run's results (live results without a run). */
export function runExportURL(presentation: string, format: ReportFormat, run = '', spread = false): string {
  const q = new URLSearchParams();
  if (run) q.set('run', run);
  if (spread) q.set('spread', '1');
  const s = q.toString();
  return exportURL(presentation, format) + (s ? '?' + s : '');
}

/** The ids of a "report=" or "run=" query value that look like ids. */
export function idsParam(v: string | null, max = MAX_REPORT_RUNS): string[] {
  if (!v) return [];
  return [...new Set(v.split(',').filter((x) => /^[A-Za-z0-9_-]{1,32}$/.test(x)))].slice(0, max);
}
