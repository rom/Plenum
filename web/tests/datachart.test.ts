import { describe, expect, it } from 'vitest';
import {
  addRow,
  addSeries,
  areaPath,
  changeChartType,
  chartLimits,
  chartProblems,
  clampValue,
  columnPath,
  labelEvery,
  rowPath,
  truncate,
  dataChartTypes,
  detectDelimiter,
  drawnSeries,
  formatValue,
  funnel,
  gaugeFraction,
  linePath,
  markerPath,
  niceStep,
  niceTicks,
  parseDelimited,
  parseNumber,
  radarPoint,
  removeRow,
  removeSeries,
  sampleChart,
  scaleLinear,
  scatterXAxis,
  stack,
  tableFromPaste,
  toTSV,
  usesAllSeries,
  valueAxis,
  valueExtent,
  waterfall,
} from '../src/lib/datachart';
import type { DataChart } from '../src/lib/types';

const t = (k: string) => k;
const chart = (type: string, values: number[][], labels?: string[]): DataChart => ({
  type,
  labels: labels ?? values[0].map((_, i) => `L${i}`),
  series: values.map((v, i) => ({ name: `S${i}`, values: v })),
});

describe('nice numbers', () => {
  it('picks 1, 2, 2.5, 5 × 10^k steps', () => {
    expect(niceStep(0.9)).toBe(1);
    expect(niceStep(1.7)).toBe(2);
    expect(niceStep(2.2)).toBe(2);
    expect(niceStep(3)).toBe(2.5);
    expect(niceStep(4)).toBe(5);
    expect(niceStep(8)).toBe(10);
    expect(niceStep(130)).toBe(100);
    expect(niceStep(0.04)).toBeCloseTo(0.05);
    expect(niceStep(0)).toBe(1);
    expect(niceStep(-4)).toBe(1);
    expect(niceStep(Infinity)).toBe(1);
  });
  it('builds ticks that cover the data', () => {
    expect(niceTicks(0, 24)).toEqual({ min: 0, max: 25, step: 5, ticks: [0, 5, 10, 15, 20, 25] });
    expect(niceTicks(-13, 42).ticks).toEqual([-20, -10, 0, 10, 20, 30, 40, 50]);
    expect(niceTicks(42, -13).min).toBe(-20); // swapped bounds
    const small = niceTicks(0.1, 0.33);
    expect(small.ticks).toEqual([0.1, 0.15, 0.2, 0.25, 0.3, 0.35]); // no 0.30000000000000004
    const big = niceTicks(0, 1e15);
    expect(big.max).toBe(1e15);
    expect(niceTicks(0, 7.5, 3).ticks).toEqual([0, 2.5, 5, 7.5]);
  });
  it('widens zero-width and non-finite ranges', () => {
    expect(niceTicks(0, 0)).toMatchObject({ min: 0, max: 1 });
    expect(niceTicks(5, 5)).toMatchObject({ min: 0, max: 5 });
    expect(niceTicks(-5, -5)).toMatchObject({ min: -5, max: 0 });
    expect(niceTicks(NaN, Infinity)).toMatchObject({ min: 0, max: 1 });
    expect(niceTicks(0, 10, 0).ticks.length).toBeGreaterThan(1);
  });
  it('scales linearly and never returns NaN', () => {
    const s = scaleLinear(0, 100, 400, 0);
    expect(s(0)).toBe(400);
    expect(s(25)).toBe(300);
    expect(s(NaN)).toBe(400);
    expect(scaleLinear(3, 3, 10, 20)(99)).toBe(10);
  });
});

describe('stacking and extents', () => {
  it('stacks positives up and negatives down independently', () => {
    const s = stack([
      [1, -2, 3],
      [4, 5, -1],
      [2, -1],
    ]);
    expect(s[0][0]).toEqual({ y0: 0, y1: 1 });
    expect(s[1][0]).toEqual({ y0: 1, y1: 5 });
    expect(s[2][0]).toEqual({ y0: 5, y1: 7 });
    expect(s[0][1]).toEqual({ y0: 0, y1: -2 });
    expect(s[1][1]).toEqual({ y0: 0, y1: 5 });
    expect(s[2][1]).toEqual({ y0: -2, y1: -3 });
    expect(s[2][2]).toEqual({ y0: 3, y1: 3 }); // missing value counts as 0
    expect(stack([])).toEqual([]);
  });
  it('computes the value extent per chart type', () => {
    expect(valueExtent(chart('column', [[3, 9], [100, 200]]))).toEqual([0, 9]); // first series only
    expect(valueExtent(chart('grouped_column', [[3, 9], [-4, 20]]))).toEqual([-4, 20]);
    expect(valueExtent(chart('stacked_column', [[3, 9], [4, 20]]))).toEqual([0, 29]);
    expect(valueExtent(chart('line', [[30, 40]]))).toEqual([29.5, 40.5]); // lines do not force zero, 5% headroom
    expect(valueExtent(chart('waterfall', [[10, 5, -20]]))).toEqual([-5, 15]);
    expect(valueExtent(chart('scatter', [[100, 200], [3, 5]]))).toEqual([2.9, 5.1]); // y only
    expect(valueExtent(chart('scatter', [[1]]))).toEqual([0, 0]);
    expect(valueExtent(chart('line', [[1, 41]]))).toEqual([0, 43]); // headroom stops at zero
    expect(valueExtent(chart('line', [[-41, -1]]))).toEqual([-43, 0]);
  });
  it('honours y_min and y_max', () => {
    const c = chart('line', [[12, 18, 31]]);
    expect(valueAxis(c)).toMatchObject({ min: 10, max: 35 });
    c.y_min = 0;
    c.y_max = 32;
    const a = valueAxis(c);
    expect(a.min).toBe(0);
    expect(a.max).toBe(32);
    expect(a.ticks.every((v) => v >= 0 && v <= 32)).toBe(true);
    c.y_min = 50; // above the data and above y_max: fall back to the nice max
    c.y_max = 40;
    expect(valueAxis(c).max).toBeGreaterThan(50);
  });
  it('builds the scatter x axis from the first series', () => {
    expect(scatterXAxis(chart('scatter', [[2, 9], [1, 1]]))).toMatchObject({ min: 2, max: 9 });
    expect(scatterXAxis({ type: 'scatter', labels: [], series: [] })).toMatchObject({ min: 0, max: 1 });
  });
  it('knows which types draw every series', () => {
    expect(usesAllSeries('pie')).toBe(false);
    expect(usesAllSeries('stacked_area')).toBe(true);
    expect(drawnSeries(chart('donut', [[1], [2]]))).toHaveLength(1);
    expect(drawnSeries(chart('radar', [[1], [2]]))).toHaveLength(2);
  });
});

describe('waterfall, funnel, radar, gauge', () => {
  it('accumulates waterfall steps and appends a total', () => {
    const w = waterfall([100, 30, -20, NaN]);
    expect(w.map((s) => s.kind)).toEqual(['start', 'up', 'down', 'up', 'total']);
    expect(w[1]).toEqual({ start: 100, end: 130, value: 30, kind: 'up' });
    expect(w[2]).toEqual({ start: 130, end: 110, value: -20, kind: 'down' });
    expect(w[4]).toEqual({ start: 0, end: 110, value: 110, kind: 'total' });
    expect(waterfall([])).toEqual([]);
  });
  it('sizes funnel stages against the largest and the first', () => {
    const f = funnel([200, 100, 400, -3]);
    expect(f.map((s) => s.width)).toEqual([0.5, 0.25, 1, 0]);
    expect(f.map((s) => s.ofFirst)).toEqual([1, 0.5, 2, 0]);
    expect(funnel([0, 0])).toEqual([
      { value: 0, width: 0, ofFirst: 0 },
      { value: 0, width: 0, ofFirst: 0 },
    ]);
  });
  it('places radar points clockwise from 12 o’clock', () => {
    const [x0, y0] = radarPoint(100, 100, 50, 0, 4, 1);
    expect([x0, y0]).toEqual([100, 50]);
    const [x1, y1] = radarPoint(100, 100, 50, 1, 4, 0.5);
    expect(x1).toBeCloseTo(125);
    expect(y1).toBeCloseTo(100);
    expect(radarPoint(0, 0, 10, 0, 0, -1)).toEqual([0, 0]);
  });
  it('clamps gauge fractions', () => {
    expect(gaugeFraction(72, 0, 100)).toBe(0.72);
    expect(gaugeFraction(150, 0, 100)).toBe(1);
    expect(gaugeFraction(-5, 0, 100)).toBe(0);
    expect(gaugeFraction(5, 10, 10)).toBe(0);
  });
});

describe('geometry', () => {
  it('draws lines, areas and markers', () => {
    expect(linePath([[0, 0], [10.123, 5]])).toBe('M0 0L10.12 5');
    expect(areaPath([[0, 0], [10, 0]], [[0, 5], [10, 5]])).toBe('M0 0L10 0L10 5L0 5Z');
    expect(areaPath([], [])).toBe('');
    const shapes = new Set(Array.from({ length: 8 }, (_, i) => markerPath(i, 10, 10, 4)));
    expect(shapes.size).toBe(8);
    expect(markerPath(8, 10, 10, 4)).toBe(markerPath(0, 10, 10, 4));
    expect(markerPath(-1, 10, 10, 4)).toBe(markerPath(7, 10, 10, 4));
    for (const p of shapes) expect(p).not.toMatch(/NaN/);
  });
});

describe('formatting', () => {
  it('formats values with locale, unit and compact notation', () => {
    expect(formatValue(1234.5, 'en')).toBe('1,235');
    expect(formatValue(3.14159, 'en')).toBe('3.14');
    expect(formatValue(12.345, 'en')).toBe('12.3');
    expect(formatValue(2_500_000, 'en')).toMatch(/^2\.5M$/i);
    expect(formatValue(2_500_000, 'en', '', false)).toBe('2,500,000');
    expect(formatValue(42, 'en', '%')).toBe('42%');
    expect(formatValue(42, 'sv', '%')).toBe('42\u00a0%');
    expect(formatValue(1.5, 'sv', 'kr')).toBe('1,5\u00a0kr');
    expect(formatValue(5, 'en', '$')).toBe('$5');
    expect(formatValue(-5, 'en', '€')).toBe('-€5');
    expect(formatValue(NaN)).toBe('–');
  });
});

describe('paste parsing', () => {
  it('parses numbers using the documented decimal rule', () => {
    const cases: [string, number | null][] = [
      ['12', 12],
      ['1.5', 1.5],
      ['1,5', 1.5],
      ['0,125', 0.125],
      ['12,50', 12.5],
      ['1,500', 1500], // single comma + 3 digits = thousands
      ['1.500', 1.5], // a single dot is always decimal
      ['1,234,567', 1234567],
      ['1.234.567', 1234567],
      ['1,234.56', 1234.56],
      ['1.234,56', 1234.56],
      ['1 234,5', 1234.5],
      ['1\u00a0234', 1234],
      ['1\u202f234,5', 1234.5],
      ["1'000", 1000],
      ['-3', -3],
      ['\u22123,5', -3.5],
      ['+7', 7],
      ['(120)', -120],
      ['42%', 42],
      ['$1,200', 1200],
      ['-$5', -5],
      ['15 kr', 15],
      ['€3,5', 3.5],
      ['1e3', 1000],
      ['1,5e2', 150],
      ['', null],
      ['   ', null],
      ['abc', null],
      ['1.2.3,4.5', null],
      ['1,2,3.4.5', null],
      ['.', null],
      ['--5', null],
      ['1e999', null],
    ];
    for (const [s, want] of cases) expect([s, parseNumber(s)]).toEqual([s, want]);
    expect(parseNumber(undefined as unknown as string)).toBeNull();
  });
  it('detects delimiters', () => {
    expect(detectDelimiter('a\tb,c')).toBe('\t');
    expect(detectDelimiter('a;b;c,d')).toBe(';');
    expect(detectDelimiter('a,b')).toBe(',');
    expect(detectDelimiter('abc')).toBe(',');
  });
  it('splits CSV with quoted fields, escaped quotes and line breaks', () => {
    expect(parseDelimited('a,"b, c","say ""hi"""\r\n1,"2\n3",4\n\n')).toEqual([
      ['a', 'b, c', 'say "hi"'],
      ['1', '2\n3', '4'],
    ]);
    expect(parseDelimited('\ufeffx;"1,5"\ny;2', ';')).toEqual([
      ['x', '1,5'],
      ['y', '2'],
    ]);
    expect(parseDelimited('a\tb\rc\td')).toEqual([
      ['a', 'b'],
      ['c', 'd'],
    ]);
    expect(parseDelimited('ab"c",d')).toEqual([['ab"c"', 'd']]); // quotes mid-cell are literal
    expect(parseDelimited('a,')).toEqual([['a', '']]);
    expect(parseDelimited('')).toEqual([]);
  });
  it('turns a spreadsheet paste into labels and series', () => {
    const tsv = 'Quarter\tSales\tCosts\nQ1\t1 200,5\t800\nQ2\t1 500\t\nQ3\tn/a\t900\n';
    const p = tableFromPaste(tsv, (i) => `S${i}`, (i) => `R${i}`)!;
    expect(p.labels).toEqual(['Q1', 'Q2', 'Q3']);
    expect(p.series).toEqual([
      { name: 'Sales', values: [1200.5, 1500, 0] },
      { name: 'Costs', values: [800, 0, 900] },
    ]);
    expect(p.truncated).toBe(false);
  });
  it('handles headerless, single-column and Nordic CSV pastes', () => {
    const p = tableFromPaste('3\n4,5\n6', (i) => `S${i}`, (i) => `R${i}`)!;
    // "4,5" in a comma separated paste is two cells: label column "3"/"4"/"6".
    expect(p.labels).toEqual(['3', '4', '6']);
    const single = tableFromPaste('3\n4\n6', (i) => `S${i}`, (i) => `R${i + 1}`)!;
    expect(single.labels).toEqual(['R1', 'R2', 'R3']);
    expect(single.series).toEqual([{ name: 'S0', values: [3, 4, 6] }]);
    const nordic = tableFromPaste('Månad;Försäljning\nJan;"1,5"\nFeb;2,25', (i) => `S${i}`, (i) => `R${i}`)!;
    expect(nordic.labels).toEqual(['Jan', 'Feb']);
    expect(nordic.series).toEqual([{ name: 'Försäljning', values: [1.5, 2.25] }]);
    const words = tableFromPaste('apples\npears', (i) => `S${i}`, (i) => `R${i}`)!;
    expect(words.labels).toEqual(['apples', 'pears']);
    expect(words.series[0].values).toEqual([0, 0]);
    expect(tableFromPaste('\n\n', (i) => `S${i}`, (i) => `R${i}`)).toBeNull();
    const blank = tableFromPaste('\tA\n\t1', (i) => `S${i}`, (i) => `R${i}`)!;
    expect(blank.labels).toEqual(['R0']);
  });
  it('truncates pastes beyond the limits and clamps values', () => {
    const rows = Array.from({ length: 60 }, (_, i) => [`r${i}`, ...Array.from({ length: 10 }, () => '1e20')].join('\t')).join('\n');
    const p = tableFromPaste(rows, (i) => `S${i}`, (i) => `R${i}`)!;
    expect(p.truncated).toBe(true);
    expect(p.labels).toHaveLength(chartLimits.labels);
    expect(p.series).toHaveLength(chartLimits.series);
    expect(p.series[0].values[0]).toBe(chartLimits.value);
    const long = tableFromPaste('x'.repeat(200) + '\t1', (i) => `S${i}`, (i) => `R${i}`)!;
    expect(long.labels[0]).toHaveLength(chartLimits.labelRunes);
    expect(clampValue(-Infinity)).toBe(0);
    expect(clampValue(-1e20)).toBe(-chartLimits.value);
    expect(Object.is(clampValue(-0), 0)).toBe(true);
  });
  it('round-trips the grid through TSV', () => {
    const c: DataChart = { type: 'line', labels: ['a\tb', 'Q"2'], series: [{ name: 'Sales', values: [1.5, 2] }] };
    const back = tableFromPaste(toTSV(c), (i) => `S${i}`, (i) => `R${i}`)!;
    expect(back.labels).toEqual(c.labels);
    expect(back.series).toEqual(c.series);
    expect(toTSV({ type: 'bar', labels: ['x'], series: [{ name: 'n', values: [] }] })).toBe('\tn\nx\t0');
  });
});

describe('editing helpers', () => {
  it('provides valid sample data for every type', () => {
    expect(dataChartTypes.length).toBeGreaterThanOrEqual(12);
    for (const ty of dataChartTypes) {
      const c = sampleChart(ty, t);
      expect(c.type).toBe(ty);
      expect(chartProblems(c)).toEqual([]);
      for (const s of c.series) expect(s.values).toHaveLength(c.labels.length);
    }
  });
  it('adds and removes rows and series within limits', () => {
    const c = sampleChart('line', t);
    expect(addRow(c, 'New', 1)).toBe(true);
    expect(c.labels[1]).toBe('New');
    expect(c.series.every((s) => s.values[1] === 0 && s.values.length === 5)).toBe(true);
    expect(removeRow(c, 1)).toBe(true);
    expect(removeRow(c, 99)).toBe(false);
    expect(addSeries(c, 'Third')).toBe(true);
    expect(c.series[2].values).toEqual([0, 0, 0, 0]);
    expect(removeSeries(c, 2)).toBe(true);
    expect(removeSeries(c, -1)).toBe(false);
    while (c.labels.length < chartLimits.labels) addRow(c, 'x');
    expect(addRow(c, 'x')).toBe(false);
    while (c.series.length < chartLimits.series) addSeries(c, 's');
    expect(addSeries(c, 's')).toBe(false);
    const one: DataChart = { type: 'bar', labels: ['a'], series: [{ name: 's', values: [1] }] };
    expect(removeRow(one, 0)).toBe(false);
    expect(removeSeries(one, 0)).toBe(false);
  });
  it('pads data when switching to radar or scatter', () => {
    const one: DataChart = { type: 'bar', labels: ['a'], series: [{ name: 's', values: [1] }] };
    const radar = changeChartType(one, 'radar', t);
    expect(radar.labels).toHaveLength(3);
    expect(chartProblems(radar)).toEqual([]);
    const scatter = changeChartType(one, 'scatter', t);
    expect(scatter.series).toHaveLength(2);
    expect(one.type).toBe('bar'); // original untouched
    expect(changeChartType(one, 'pie', t).labels).toEqual(['a']);
  });
  it('reports the same problems the server rejects', () => {
    const p = (c: DataChart) => chartProblems(c);
    expect(p({ type: 'pyramid', labels: ['a'], series: [{ name: 's', values: [1] }] })).toContain('chart.problem.type');
    expect(p({ type: 'bar', labels: [], series: [] })).toContain('chart.problem.empty');
    expect(p({ type: 'bar', labels: [' '], series: [{ name: 's', values: [1] }] })).toContain('chart.problem.label');
    expect(p({ type: 'bar', labels: ['a'], series: [{ name: '', values: [1] }] })).toContain('chart.problem.label');
    expect(p({ type: 'bar', labels: ['a'], series: [{ name: 's', values: [] }] })).toContain('chart.problem.values');
    expect(p({ type: 'bar', labels: ['a'], series: [{ name: 's', values: [NaN] }] })).toContain('chart.problem.values');
    expect(p({ type: 'bar', labels: ['a'], series: [{ name: 's', values: [2e15] }] })).toContain('chart.problem.values');
    expect(p({ type: 'bar', labels: ['a'], series: [{ name: 's', values: [1] }], y_min: 5, y_max: 5 })).toContain('chart.problem.range');
    expect(p({ type: 'pie', labels: ['a', 'b'], series: [{ name: 's', values: [1, -1] }] })).toContain('chart.problem.positive');
    expect(p({ type: 'donut', labels: ['a'], series: [{ name: 's', values: [0] }] })).toContain('chart.problem.positive');
    expect(p({ type: 'funnel', labels: [], series: [] })).toContain('chart.problem.positive');
    expect(p({ type: 'radar', labels: ['a', 'b'], series: [{ name: 's', values: [1, 2] }] })).toContain('chart.problem.radar');
    expect(p({ type: 'scatter', labels: ['a'], series: [{ name: 's', values: [1] }] })).toContain('chart.problem.scatter');
    expect(p({ type: 'gauge', labels: ['a'], series: [{ name: 's', values: [1] }], y_min: 0, y_max: 10 })).toEqual([]);
  });
});

describe('bar shapes and labels', () => {
  it('rounds only the data end of bars', () => {
    expect(columnPath(0, 10, 100, 40)).toBe('M0 100L0 44Q0 40 4 40L6 40Q10 40 10 44L10 100Z');
    expect(columnPath(0, 10, 100, 160)).toBe('M0 100L0 156Q0 160 4 160L6 160Q10 160 10 156L10 100Z');
    expect(columnPath(0, 4, 100, 99)).toBe('M0 100L0 100Q0 99 1 99L3 99Q4 99 4 100L4 100Z');
    expect(columnPath(0, 10, 50, 50)).toBe('');
    expect(columnPath(0, 0, 50, 10)).toBe('');
    expect(rowPath(0, 10, 0, 50)).toBe('M0 0L46 0Q50 0 50 4L50 6Q50 10 46 10L0 10Z');
    expect(rowPath(0, 10, 50, 20)).toBe('M50 0L24 0Q20 0 20 4L20 6Q20 10 24 10L50 10Z');
    expect(rowPath(0, 10, 5, 5)).toBe('');
    expect(rowPath(0, -1, 5, 9)).toBe('');
  });
  it('truncates labels and thins crowded axes', () => {
    expect(truncate('Quarter', 4)).toBe('Qua…');
    expect(truncate('Q1', 4)).toBe('Q1');
    expect(truncate('åäö😀x', 4)).toBe('åäö…');
    expect(truncate('abc', 0)).toBe('a…');
    expect(labelEvery(50, 10, 35)).toBe(4);
    expect(labelEvery(5, 100, 35)).toBe(1);
    expect(labelEvery(5, 0, 35)).toBe(1);
    expect(labelEvery(1, 1, 35)).toBe(1);
    expect(labelEvery(3, 1, 3500)).toBe(3);
  });
});
