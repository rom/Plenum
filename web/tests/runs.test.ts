import { describe, expect, it } from 'vitest';
import {
  defaultRunFilter,
  idsParam,
  pageCount,
  runActions,
  runDuration,
  runExportURL,
  runName,
  runReportPath,
  runResultsPath,
  runStatsPath,
  runsURL,
  MAX_EXPORT_RUNS,
  type RunItem,
} from '../src/lib/runs';

const run = (id: string, pres: string, started = 1): RunItem => ({
  id, seq: 1, label: '', cohort: '', presentation_id: pres, presentation_title: 'T', access: 'owner',
  started_at: started, ended_at: 0, duration_ms: 0, status: 'ended', participants: 0, responses: 0, can_present: true,
});

describe('runs list query', () => {
  it('leaves defaults out', () => {
    expect(runsURL(defaultRunFilter())).toBe('/api/v1/sessions');
  });
  it('encodes every filter and clamps', () => {
    const u = runsURL({ q: ' Kurs & co ', status: 'live', sort: 'title', from: '2026-01-01', to: '2026-12-31', page: 3, limit: 500, all: true });
    const q = new URL(u, 'http://x').searchParams;
    expect(q.get('q')).toBe('Kurs & co');
    expect(q.get('status')).toBe('live');
    expect(q.get('sort')).toBe('title');
    expect(q.get('from')).toBe('2026-01-01');
    expect(q.get('to')).toBe('2026-12-31');
    expect(q.get('page')).toBe('3');
    expect(q.get('limit')).toBe('100');
    expect(q.get('scope')).toBe('all');
    expect(runsURL({ ...defaultRunFilter(), from: 'yesterday', q: 'x'.repeat(300) })).toBe('/api/v1/sessions?q=' + 'x'.repeat(200));
  });
  it('counts pages', () => {
    expect(pageCount(0, 25)).toBe(1);
    expect(pageCount(51, 25)).toBe(3);
    expect(pageCount(5, 0)).toBe(5);
  });
});

describe('runs formatting', () => {
  it('formats durations', () => {
    expect(runDuration(0)).toBe('');
    expect(runDuration(-5)).toBe('');
    expect(runDuration(45_000)).toBe('45 s');
    expect(runDuration(12 * 60_000)).toBe('12 min');
    expect(runDuration(65 * 60_000)).toBe('1 h 05 min');
  });
  it('names runs', () => {
    expect(runName({ seq: 3, label: '' })).toBe('#3');
    expect(runName({ seq: 3, label: ' Spring ' })).toBe('Spring');
  });
});

describe('runs actions', () => {
  it('depends on the selection', () => {
    expect(runActions([])).toEqual({ results: false, report: false, stats: false, export: false });
    expect(runActions([run('a', 'p')])).toEqual({ results: true, report: true, stats: true, export: true });
    expect(runActions([run('a', 'p'), run('b', 'p')])).toEqual({ results: false, report: true, stats: true, export: true });
    expect(runActions([run('a', 'p'), run('b', 'p'), run('c', 'p')]).stats).toBe(false);
    expect(runActions([run('a', 'p'), run('b', 'q')])).toEqual({ results: false, report: false, stats: false, export: true });
    const many = Array.from({ length: MAX_EXPORT_RUNS + 1 }, (_, i) => run('r' + i, 'p'));
    expect(runActions(many)).toEqual({ results: false, report: false, stats: false, export: false });
  });
  it('builds links', () => {
    expect(runResultsPath(run('r1', 'p1'))).toBe('/results/p1?run=r1');
    expect(runReportPath([run('b', 'p', 2), run('a', 'p', 1)])).toBe('/results/p?report=a,b#report');
    expect(runStatsPath([run('a', 'p')])).toBe('/analytics/p?session=a');
    expect(runStatsPath([run('b', 'p', 2), run('a', 'p', 1)])).toBe('/analytics/p?a=session%3Aa&b=session%3Ab');
    expect(runExportURL('p', 'csv')).toBe('/api/v1/presentations/p/results/export/csv');
    expect(runExportURL('p', 'pdf', 'r', true)).toBe('/api/v1/presentations/p/results/export/pdf?run=r&spread=1');
  });
  it('reads ids from the query', () => {
    expect(idsParam(null)).toEqual([]);
    expect(idsParam('a,b,a,../x,')).toEqual(['a', 'b']);
    expect(idsParam('a,b,c', 2)).toEqual(['a', 'b']);
  });
});
