import { describe, expect, it } from 'vitest';
import {
  breakdownExportURL,
  breakdownURL,
  cell,
  cellText,
  defaultReportSpec,
  defaultSpec,
  discriminationLevel,
  dispositionName,
  groupedBars,
  insightsExportURL,
  insightsURL,
  mergedNames,
  reportSections,
  rowLabel,
  sessionName,
  specProblems,
  timelinePath,
  toggle,
  unitTotals,
  usageQuery,
  validSpec,
  type BreakdownRow,
} from '../src/lib/breakdown';

const row = (over: Partial<BreakdownRow> = {}): BreakdownRow => ({
  key: 'o0',
  label: 'HR',
  kind: 'group',
  n: 10,
  counts: [6, 4],
  row_pct: [60, 40],
  col_pct: [50, 100],
  ...over,
});

describe('breakdown URLs', () => {
  it('encodes the spec and session', () => {
    expect(breakdownURL('p1', { source: 'a', target: 'b' })).toBe('/api/v1/presentations/p1/breakdown?source=a&target=b');
    expect(breakdownURL('p1', { source: 'a', target: 'b', statement: 's' }, 'x')).toBe('/api/v1/presentations/p1/breakdown?source=a&target=b&statement=s&session=x');
    expect(breakdownExportURL('p 1', 'csv', { source: 'a', target: 'b' })).toBe('/api/v1/presentations/p%201/breakdown/export/csv?source=a&target=b');
    expect(insightsURL('p')).toBe('/api/v1/presentations/p/insights');
    expect(insightsURL('p', 's&1')).toBe('/api/v1/presentations/p/insights?session=s%261');
    expect(insightsExportURL('p', 'xlsx', 's')).toBe('/api/v1/presentations/p/insights/export/xlsx?session=s');
  });
});

describe('rows and cells', () => {
  const tx = { noAnswer: 'No answer', other: 'Other', total: 'Total' };
  it('labels special rows', () => {
    expect(rowLabel(row(), tx)).toBe('HR');
    expect(rowLabel(row({ kind: 'no_answer' }), tx)).toBe('No answer');
    expect(rowLabel(row({ kind: 'other' }), tx)).toBe('Other');
    expect(rowLabel(row({ kind: 'total' }), tx)).toBe('Total');
    expect(mergedNames(row({ merged: ['IT', ''] }), 'No answer')).toBe('IT, No answer');
    expect(mergedNames(row(), 'x')).toBe('');
  });
  it('reads measures', () => {
    expect(cell(row(), 0, 'count')).toBe(6);
    expect(cell(row(), 1, 'row')).toBe(40);
    expect(cell(row(), 1, 'col')).toBe(100);
    expect(cell(row({ counts: null }), 0, 'count')).toBe(0);
    expect(cellText(row(), 0, 'row', 'en')).toBe('60 %');
    expect(cellText(row({ row_pct: [33.3, 0] }), 0, 'row', 'sv')).toBe('33,3 %');
    expect(cellText(row(), 0, 'count', 'en')).toBe('6');
  });
  it('lays out grouped bars', () => {
    const { bars, groupWidth } = groupedBars([row(), row({ row_pct: [150, -5] })], 2, 400, 100);
    expect(groupWidth).toBe(200);
    expect(bars).toHaveLength(4);
    expect(bars[0].height).toBe(60);
    expect(bars[0].y).toBe(40);
    expect(bars[2].height).toBe(100); // clamped
    expect(bars[3].height).toBe(0);
    expect(bars[2].x).toBeGreaterThan(200);
    expect(groupedBars([], 0, 100, 100).bars).toHaveLength(0);
  });
});

describe('specs', () => {
  it('picks defaults and validates', () => {
    const q = (id: string) => ({ slide_id: id, number: 1, title: id, type: 'multiple_choice' });
    expect(defaultSpec({ sources: [], targets: [] })).toBeNull();
    expect(defaultSpec({ sources: [q('a')], targets: [{ ...q('a'), kind: 'choice' }] })).toBeNull();
    expect(defaultSpec({ sources: [q('a')], targets: [{ ...q('a'), kind: 'choice' }, { ...q('b'), kind: 'scale' }] })).toEqual({ source: 'a', target: 'b' });
    expect(validSpec({ source: 'a', target: 'a' })).toBe(false);
    expect(validSpec({ source: 'a', target: '' })).toBe(false);
    expect(validSpec({ source: 'a', target: 'b' })).toBe(true);
  });
  it('builds report specs', () => {
    const s = defaultReportSpec();
    expect(specProblems(s)).toEqual([]);
    s.sections = toggle(s.sections, 'breakdowns', true, reportSections);
    expect(s.sections).toEqual(['summary', 'questions', 'breakdowns', 'qa']);
    expect(specProblems(s)).toEqual(['report.needBreakdown']);
    s.breakdowns = [{ source: 'a', target: 'b' }];
    expect(specProblems(s)).toEqual([]);
    expect(specProblems({ ...s, sections: [], sessions: [] })).toEqual(['report.needSection', 'report.needSession']);
    expect(toggle(['qa'], 'qa', false, reportSections)).toEqual([]);
  });
  it('reads file names', () => {
    expect(dispositionName('attachment; filename="x-report.pdf"', 'r')).toBe('x-report.pdf');
    expect(dispositionName(null, 'r.pdf')).toBe('r.pdf');
  });
});

describe('insights and usage', () => {
  it('grades discrimination', () => {
    expect(discriminationLevel(undefined)).toBe('none');
    expect(discriminationLevel(-0.1)).toBe('negative');
    expect(discriminationLevel(0.1)).toBe('low');
    expect(discriminationLevel(0.3)).toBe('ok');
    expect(discriminationLevel(0.5)).toBe('good');
  });
  it('draws timelines', () => {
    const pts = [
      { at: 0, joins: 2, answers: 0 },
      { at: 1, joins: 0, answers: 4 },
    ];
    expect(timelinePath(pts, 'answers', 100, 50, 4)).toBe('0,50 100,0');
    expect(timelinePath([], 'joins', 100, 50, 0)).toBe('');
    expect(timelinePath([pts[0]], 'joins', 100, 50, 0)).toBe('0,-50');
  });
  it('builds usage queries and totals', () => {
    expect(usageQuery('2026-01-01', '', 'week', 'u1')).toBe('interval=week&from=2026-01-01&unit=u1');
    const t = unitTotals([
      { unit_id: 'a', unit: 'A', period: '1', sessions: 1, participants: 5, presenters: 1 },
      { unit_id: 'b', unit: 'B', period: '1', sessions: 3, participants: 1, presenters: 1 },
      { unit_id: 'a', unit: 'A', period: '2', sessions: 1, participants: 5, presenters: 1 },
    ]);
    expect(t.map((x) => [x.unit, x.sessions, x.participants])).toEqual([
      ['B', 3, 1],
      ['A', 2, 10],
    ]);
  });
});

describe('session names', () => {
  it('falls back to the number', () => {
    expect(sessionName({ seq: 2, label: '' })).toBe('#2');
    expect(sessionName({ seq: 3, label: 'Spring' })).toBe('#3 Spring');
  });
});
