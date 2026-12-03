import { describe, expect, it } from 'vitest';
import {
  analyticsExportURL,
  arrows,
  axisMax,
  bars,
  cohortRef,
  compareURL,
  defaultPair,
  direction,
  distributionText,
  figureRows,
  formatDelta,
  formatValue,
  niceMax,
  refOptions,
  roundRef,
  series,
  sessionLabel,
  sessionRef,
  trendMetrics,
  trendURL,
  type RunSession,
  type TrendPoint,
} from '../src/lib/analytics';
import { match, needsAuth } from '../src/lib/router';

const s = (id: string, seq: number, extra: Partial<RunSession> = {}): RunSession => ({
  id,
  seq,
  label: '',
  cohort: '',
  started_at: seq * 1000,
  ended_at: 0,
  closed: false,
  created_at: 0,
  open: false,
  participants: 10,
  rounds: 1,
  ...extra,
});

const point = (label: string, values: [string, number | null][], suppressed = false): TrendPoint => ({
  group: { ref: 'session:' + label, kind: 'session', label, sessions: 1, participants: suppressed ? 2 : 10, suppressed, started_at: 5 },
  values: values.map(([key, value]) => ({ key, item: key, metric: key.split(':')[0] === 'share' ? 'share' : key.split(':')[0], value })),
});

describe('references', () => {
  it('labels sessions by label or sequence', () => {
    expect(sessionLabel(s('a', 3))).toBe('#3');
    expect(sessionLabel(s('a', 3, { label: 'Vår 2027' }))).toBe('Vår 2027');
  });
  it('lists sessions, rounds of multi-round sessions and cohorts', () => {
    const opts = refOptions([s('a', 1), s('b', 2, { rounds: 2, label: 'Pilot' })], [{ label: 'Spring', sessions: 2, participants: 20 }], (x, k) => `${x} R${k}`);
    expect(opts.map((o) => o.value)).toEqual(['session:a', 'session:b', 'round:b:1', 'round:b:2', 'cohort:Spring']);
    expect(opts[3].label).toBe('Pilot R2');
    expect(opts.map((o) => o.kind)).toEqual(['session', 'session', 'round', 'round', 'cohort']);
  });
  it('bounds the number of rounds offered (size)', () => {
    expect(refOptions([s('a', 1, { rounds: 500 })], [], () => '').length).toBe(51);
  });
  it('picks a sensible default pair (edge)', () => {
    expect(defaultPair([])).toBeNull();
    expect(defaultPair([s('a', 1)])).toEqual(['session:a', 'session:a']);
    expect(defaultPair([s('a', 1, { rounds: 3 })])).toEqual(['round:a:1', 'round:a:2']);
    expect(defaultPair([s('a', 1), s('b', 2), s('c', 3)])).toEqual(['session:b', 'session:c']);
  });
  it('builds references and URLs with encoding', () => {
    expect(sessionRef('x')).toBe('session:x');
    expect(roundRef('x', 2)).toBe('round:x:2');
    expect(cohortRef('Kurs & vår')).toBe('cohort:Kurs & vår');
    expect(compareURL('p', 'cohort:a&b=c', 'session:x')).toBe('/api/v1/presentations/p/analytics/compare?a=cohort%3Aa%26b%3Dc&b=session%3Ax');
    expect(analyticsExportURL('p', 'xlsx', 'a', 'b')).toBe('/api/v1/presentations/p/analytics/export/xlsx?a=a&b=b');
    expect(trendURL('p/x', 'mc', 'cohort')).toBe('/api/v1/presentations/p%2Fx/analytics/trend?slide=mc&by=cohort');
  });
});

describe('figures and trends', () => {
  it('separates distribution rows', () => {
    const rows = [
      { key: 'respondents', item: '', metric: 'respondents', a: 1, b: 2, delta: 1 },
      { key: 'dist:o:1', item: 'x = 1', metric: 'count', a: 1, b: 1, delta: 0 },
    ];
    expect(figureRows(rows).map((r) => r.key)).toEqual(['respondents']);
  });
  it('collects trend metrics in order without distributions', () => {
    const pts = [point('#1', [['respondents', 5], ['share:a', 50], ['dist:s:1', 2]]), point('#2', [['respondents', 6], ['word:hej', 3]])];
    expect(trendMetrics(pts).map((m) => m.key)).toEqual(['respondents', 'share:a', 'word:hej']);
    expect(trendMetrics([])).toEqual([]);
  });
  it('builds a series with gaps for missing and suppressed values', () => {
    const pts = [point('#1', [['share:a', 50]]), point('#2', [['share:a', null]], true), point('#3', [])];
    const ser = series(pts, 'share:a');
    expect(ser.map((p) => p.value)).toEqual([50, null, null]);
    expect(ser[1].suppressed).toBe(true);
    expect(ser[0].participants).toBe(10);
    expect(ser[0].startedAt).toBe(5);
  });
});

describe('chart geometry', () => {
  it('rounds axis maxima (boundary)', () => {
    expect(niceMax(0)).toBe(1);
    expect(niceMax(-3)).toBe(1);
    expect(niceMax(Number.NaN)).toBe(1);
    expect(niceMax(1)).toBe(1);
    expect(niceMax(1.01)).toBe(2);
    expect(niceMax(4.2)).toBe(5);
    expect(niceMax(7)).toBe(10);
    expect(niceMax(130)).toBe(200);
    expect(niceMax(0.03)).toBe(0.05);
  });
  it('uses 0–100 for percentages', () => {
    expect(axisMax([3, 7], 'share')).toBe(100);
    expect(axisMax([3, null, 7], 'mean')).toBe(10);
    expect(axisMax([], 'mean')).toBe(1);
  });
  it('lays out columns inside the box', () => {
    const { bars: bs, max } = bars(
      [
        { label: 'a', value: 50, participants: 1, suppressed: false },
        { label: 'b', value: null, participants: 1, suppressed: true },
        { label: 'c', value: 150, participants: 1, suppressed: false },
        { label: 'd', value: -5, participants: 1, suppressed: false },
      ],
      'share',
      400,
      200,
    );
    expect(max).toBe(100);
    expect(bs[0].height).toBe(100);
    expect(bs[0].y).toBe(100);
    expect(bs[1].height).toBe(0);
    expect(bs[2].height).toBe(200); // clamped
    expect(bs[3].height).toBe(0);
    for (const b of bs) {
      expect(b.x).toBeGreaterThanOrEqual(0);
      expect(b.x + b.width).toBeLessThanOrEqual(400);
    }
    expect(bars([], 'mean', 100, 100).bars).toEqual([]);
  });
});

describe('formatting', () => {
  it('formats values by metric and language', () => {
    expect(formatValue(null, 'share')).toBe('–');
    expect(formatValue(Number.NaN, 'mean')).toBe('–');
    expect(formatValue(33.33, 'share')).toBe('33.3%');
    expect(formatValue(33.33, 'share', 'sv')).toBe('33,3 %');
    expect(formatValue(4.25, 'mean', 'fi')).toBe('4,3');
    expect(formatValue(12, 'respondents')).toBe('12');
  });
  it('formats signed deltas with percentage points', () => {
    expect(formatDelta(null, 'share')).toBe('–');
    expect(formatDelta(12.5, 'share')).toBe('+12.5 pp');
    expect(formatDelta(-3, 'mean')).toBe('−3');
    expect(formatDelta(0, 'respondents')).toBe('±0');
    expect(formatDelta(2, 'count', 'da')).toBe('+2');
  });
  it('gives the direction as text, not only colour', () => {
    expect(direction(1)).toBe('up');
    expect(direction(-1)).toBe('down');
    expect(direction(0)).toBe('same');
    expect(direction(null)).toBe('none');
    expect(direction(Number.POSITIVE_INFINITY)).toBe('none');
    expect(arrows.up).toBe('▲');
    expect(arrows.none).toBe('');
  });
  it('describes distributions', () => {
    expect(distributionText(undefined)).toBe('–');
    expect(distributionText({ id: 'x', label: 'x', count: 3, mean: 2, min: 1, distribution: [1, 0, 2] })).toBe('1: 1 · 2: 0 · 3: 2');
    expect(distributionText({ id: 'x', label: 'x', count: 0, mean: 0, min: 1, distribution: [] })).toBe('–');
  });
});

describe('route', () => {
  it('routes /analytics/:id behind a login', () => {
    expect(match('/analytics/abc123')).toEqual({ name: 'analytics', params: { id: 'abc123' } });
    expect(needsAuth('analytics')).toBe(true);
  });
});
