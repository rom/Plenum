import { describe, expect, it } from 'vitest';
import {
  binLabel,
  boxGroups,
  bubbleRadii,
  changeChartType,
  chartBins,
  chartProblems,
  drawnSeries,
  heatLevel,
  heatRange,
  histogramBins,
  percentStack,
  treemap,
  usesAllSeries,
  valueAxis,
  valueExtent,
} from '../src/lib/datachart';
import { distribution, quantile, range, summarize } from '../src/lib/spread';
import type { DataChart } from '../src/lib/types';

const t = (k: string) => k;
const chart = (type: string, values: number[][], labels?: string[]): DataChart => ({
  type,
  labels: labels ?? values[0].map((_, i) => `L${i}`),
  series: values.map((v, i) => ({ name: `S${i}`, values: v })),
});

describe('raw observation statistics (mirror of internal/spread)', () => {
  it('interpolates quantiles and summarizes', () => {
    expect(quantile([], 0.5)).toBe(0);
    expect(quantile([1, 2, 3, 4], 0.25)).toBeCloseTo(1.75);
    expect(quantile([5], 0.9)).toBe(5);
    expect(summarize([])).toBeNull();
    expect(summarize([NaN])).toBeNull();
    const one = summarize([7])!;
    expect(one).toEqual({ n: 1, min: 7, q1: 7, median: 7, q3: 7, max: 7, mean: 7 });
    const s = summarize([4, 1, 3, 2])!;
    expect(s).toMatchObject({ n: 4, min: 1, q1: 1.75, median: 2.5, q3: 3.25, max: 4, mean: 2.5 });
    expect(s.sd).toBeCloseTo(1.29, 2);
    // ties
    expect(summarize([2, 2, 2])).toMatchObject({ min: 2, median: 2, max: 2, sd: 0 });
  });
  it('bins whole numbers one per value and fractions in ten equal bins', () => {
    expect(range([])).toEqual([0, 0]);
    expect(range([3, -1, NaN, 2])).toEqual([-1, 3]);
    const whole = distribution([1, 2, 2, 5], 1, 5);
    expect(whole.map((b) => b.count)).toEqual([1, 2, 0, 0, 1]);
    expect(whole[0]).toMatchObject({ from: 1, to: 1 });
    const frac = distribution([0, 0.5, 1], 0, 1);
    expect(frac).toHaveLength(10);
    expect(frac[0].count).toBe(1);
    expect(frac[5].count).toBe(1);
    expect(frac[9]).toMatchObject({ to: 1, count: 1 });
    expect(distribution([2.5, 2.5], 2.5, 2.5)).toEqual([{ from: 2.5, to: 2.5, count: 2 }]);
    expect(distribution([0, 30], 30, 0)).toHaveLength(10); // swapped ends, too many whole numbers
  });
});

describe('new chart types', () => {
  it('draws the right series', () => {
    const c = chart('dumbbell', [[1], [2], [3]]);
    expect(drawnSeries(c)).toHaveLength(2);
    expect(drawnSeries({ ...c, type: 'bubble' })).toHaveLength(3);
    expect(drawnSeries({ ...c, type: 'treemap' })).toHaveLength(1);
    expect(drawnSeries({ ...c, type: 'heatmap' })).toHaveLength(3);
    expect(usesAllSeries('box_plot')).toBe(true);
    expect(usesAllSeries('dumbbell')).toBe(false);
    expect(usesAllSeries('lollipop')).toBe(false);
  });
  it('stacks to 100 % per label', () => {
    const b = percentStack([
      [1, 0, 3],
      [3, 0, -1],
    ]);
    expect(b[0][0]).toEqual({ y0: 0, y1: 25 });
    expect(b[1][0]).toEqual({ y0: 25, y1: 100 });
    expect(b[0][1]).toEqual({ y0: 0, y1: 0 }); // empty row
    expect(b[1][2]).toEqual({ y0: 100, y1: 100 }); // negative counts as 0
    expect(valueExtent(chart('percent_bar', [[1, 2]]))).toEqual([0, 100]);
  });
  it('bins histogram observations and labels the bins', () => {
    const c = chart('histogram', [[1, 2, 2, 3, 9]], ['a', 'b', 'c', 'd']); // the 5th value has no label
    const bins = chartBins(c);
    expect(bins.map((b) => b.count)).toEqual([1, 2, 1]);
    expect(histogramBins([])).toEqual([]);
    expect(valueExtent(c)).toEqual([0, 2]);
    expect(binLabel({ from: 3, to: 3, count: 0 })).toBe('3');
    expect(binLabel({ from: 1.5, to: 3, count: 0 })).toBe('1.5–3');
  });
  it('summarizes each box plot series', () => {
    const c = chart('box_plot', [
      [1, 2, 3, 4, 5],
      [10, 10, 10, 10, 10],
    ]);
    const g = boxGroups(c);
    expect(g[0].stats).toMatchObject({ min: 1, q1: 2, median: 3, q3: 4, max: 5 });
    expect(g[1].stats?.sd).toBe(0);
    expect(boxGroups(chart('box_plot', [[NaN]]))[0].stats).toBeNull();
    const [lo, hi] = valueExtent(c);
    expect(lo).toBeGreaterThan(0); // the axis follows the data
    expect(hi).toBeGreaterThan(10);
  });
  it('tiles a treemap with areas proportional to the values', () => {
    const tiles = treemap([6, 3, 0, -1, 1], 100, 50);
    expect(tiles.map((x) => x.i)).toEqual([0, 1, 4]);
    const area = (i: number) => tiles.filter((x) => x.i === i).reduce((a, x) => a + x.w * x.h, 0);
    expect(area(0)).toBeCloseTo(3000, -1);
    expect(area(1)).toBeCloseTo(1500, -1);
    expect(area(4)).toBeCloseTo(500, -1);
    for (const x of tiles) {
      expect(x.x).toBeGreaterThanOrEqual(0);
      expect(x.y).toBeGreaterThanOrEqual(0);
      expect(x.x + x.w).toBeLessThanOrEqual(100.01);
      expect(x.y + x.h).toBeLessThanOrEqual(50.01);
    }
    expect(treemap([0, 0], 100, 50)).toEqual([]);
    expect(treemap([1], 0, 50)).toEqual([]);
    expect(treemap([5], 40, 80)).toEqual([{ i: 0, x: 0, y: 0, w: 40, h: 80 }]);
    // many equal values in a tall box still fill it
    const tall = treemap([1, 1, 1, 1, 1, 1, 1], 30, 200);
    expect(tall.reduce((a, x) => a + x.w * x.h, 0)).toBeCloseTo(6000, -1);
  });
  it('sizes bubbles by area and shades heatmap cells', () => {
    expect(bubbleRadii([4, 1, 0, -2], 20)).toEqual([20, 10, 0, 0]);
    expect(bubbleRadii([0], 20)).toEqual([0]);
    expect(heatLevel(5, 0, 10)).toBe(0.5);
    expect(heatLevel(20, 0, 10)).toBe(1);
    expect(heatLevel(3, 3, 3)).toBe(0.5);
    expect(heatRange(chart('heatmap', [[1, 9], [-2, 4]]))).toEqual([-2, 9]);
    expect(heatRange({ type: 'heatmap', labels: [], series: [] })).toEqual([0, 0]);
  });
  it('lets bubble and dumbbell axes float with the data', () => {
    const b = chart('bubble', [[1, 2], [50, 60], [1, 2]]);
    expect(valueAxis(b).min).toBeGreaterThan(0);
    const d = chart('dumbbell', [[40, 50], [60, 70]]);
    expect(valueExtent(d)[0]).toBeGreaterThan(0);
  });
  it('pads and cleans data when switching type', () => {
    const one: DataChart = { type: 'bar', labels: ['a', 'b'], series: [{ name: 's', values: [1, -2] }] };
    const bubble = changeChartType(one, 'bubble', t);
    expect(bubble.series).toHaveLength(3);
    expect(bubble.series[2].values).toEqual([1, 1]);
    expect(chartProblems(bubble)).toEqual([]);
    const dumbbell = changeChartType(one, 'dumbbell', t);
    expect(dumbbell.series).toHaveLength(2);
    expect(dumbbell.series[1].name).toBe('chart.sample.after');
    expect(changeChartType(one, 'percent_bar', t).series[0].values).toEqual([1, 0]);
    expect(changeChartType(one, 'treemap', t).series[0].values).toEqual([1, 0]);
  });
  it('reports the same problems the server rejects', () => {
    expect(chartProblems(chart('dumbbell', [[1]]))).toContain('chart.problem.dumbbell');
    expect(chartProblems(chart('bubble', [[1], [2]]))).toContain('chart.problem.bubble');
    expect(chartProblems(chart('bubble', [[1], [2], [-1]]))).toContain('chart.problem.bubble');
    expect(chartProblems(chart('percent_bar', [[1, -1]]))).toContain('chart.problem.percent');
    expect(chartProblems(chart('treemap', [[0, 0]]))).toContain('chart.problem.positive');
    expect(chartProblems(chart('heatmap', [[-1, 2], [3, 4]]))).toEqual([]);
    expect(chartProblems(chart('histogram', [[1.5, -2, 3]]))).toEqual([]);
  });
});
