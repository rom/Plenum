import { describe, expect, it } from 'vitest';
import { arcPath, barFraction, dotUnit, histogramShares, niceMax, podiumOrder, roundPercents, scalePosition, sliceLabelPoint, slices } from '../src/lib/chart';

describe('chart math', () => {
  it('rounds percentages to exactly 100', () => {
    expect(roundPercents([1, 1, 1])).toEqual([34, 33, 33]);
    expect(roundPercents([2, 1, 1]).reduce((a, b) => a + b)).toBe(100);
    for (let i = 1; i < 30; i++) {
      const c = Array.from({ length: 7 }, (_, k) => ((k * 13 + i * 7) % 11) + 1);
      expect(roundPercents(c).reduce((a, b) => a + b)).toBe(100);
    }
    expect(roundPercents([0, 0])).toEqual([0, 0]);
    expect(roundPercents([])).toEqual([]);
    expect(roundPercents([NaN, -3, 4])).toEqual([0, 0, 100]);
  });
  it('builds slices', () => {
    const s = slices([1, 1, 2]);
    expect(s[0].start).toBe(0);
    expect(s[2].end).toBeCloseTo(Math.PI * 2);
    expect(slices([0, 0]).every((x) => x.end === x.start)).toBe(true);
    expect(slices([NaN, 5])[1].end).toBeCloseTo(Math.PI * 2);
  });
  it('renders arc paths for pie, ring, full and empty slices', () => {
    expect(arcPath(100, 100, 80, 0, 0, 0)).toBe('');
    expect(arcPath(100, 100, 80, 0, 1, 0.5)).toBe('');
    const pie = arcPath(100, 100, 80, 0, 0, Math.PI / 2);
    expect(pie.startsWith('M100 100L100 20A80 80 0 0 1 180 100Z')).toBe(true);
    const ring = arcPath(100, 100, 80, 50, 0, Math.PI * 1.5);
    expect(ring).toContain(' 0 1 1 ');
    expect(ring).toContain('A50 50 0 1 0');
    const full = arcPath(100, 100, 80, 0, 0, Math.PI * 2);
    expect(full.match(/A/g)).toHaveLength(2);
    const fullRing = arcPath(100, 100, 80, 40, 0, Math.PI * 2);
    expect(fullRing.match(/A/g)).toHaveLength(4);
    const [x, y] = sliceLabelPoint(0, 0, 10, { start: 0, end: Math.PI, value: 1, index: 0 });
    expect(x).toBeCloseTo(10);
    expect(y).toBeCloseTo(0);
  });
  it('nice maxima', () => {
    expect(niceMax(0)).toBe(1);
    expect(niceMax(-4)).toBe(1);
    expect(niceMax(7)).toBe(10);
    expect(niceMax(13)).toBe(20);
    expect(niceMax(41)).toBe(50);
    expect(niceMax(100)).toBe(100);
    expect(niceMax(0.3)).toBeCloseTo(0.5);
  });
  it('bar fractions never exceed 1 or go NaN', () => {
    expect(barFraction(5, 10)).toBe(0.5);
    expect(barFraction(15, 10)).toBe(1);
    expect(barFraction(5, 0)).toBe(0);
    expect(barFraction(NaN, 10)).toBe(0);
    expect(histogramShares([0, 2, 4])).toEqual([0, 0.5, 1]);
    expect(histogramShares([0, 0])).toEqual([0, 0]);
    expect(histogramShares([NaN, 3])).toEqual([0, 1]);
  });
  it('dot units and podium order', () => {
    expect(dotUnit(0)).toBe(1);
    expect(dotUnit(40)).toBe(1);
    expect(dotUnit(120, 50)).toBe(3);
    expect(podiumOrder([])).toEqual([]);
    expect(podiumOrder([1])).toEqual([1]);
    expect(podiumOrder([1, 2])).toEqual([2, 1]);
    expect(podiumOrder([1, 2, 3])).toEqual([2, 1, 3]);
  });
  it('scale positions', () => {
    expect(scalePosition(3, 1, 5)).toBe(0.5);
    expect(scalePosition(9, 1, 5)).toBe(1);
    expect(scalePosition(0, 1, 5)).toBe(0);
    expect(scalePosition(3, 5, 5)).toBe(0);
    expect(scalePosition(NaN, 1, 5)).toBe(0);
  });
});
