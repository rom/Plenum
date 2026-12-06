import { describe, expect, it } from 'vitest';
import {
  axisTicks,
  binHeights,
  boxMarks,
  consoleSpread,
  exportQuery,
  fig,
  hasFigures,
  intervalText,
  itemLabel,
  numericCells,
  pos,
  setConsoleSpread,
  type Spread,
} from '../src/lib/spread';

const stats = { n: 5, min: 1, q1: 2, median: 3, q3: 4, max: 5, mean: 3.2, sd: 1.58 };

describe('spread helpers', () => {
  it('knows when there are figures', () => {
    const base: Spread = { kind: 'numeric', n: 5, min_group: 3, lo: 1, hi: 5, items: [{ id: 'a', label: 'A', stats }] };
    expect(hasFigures(base)).toBe(true);
    expect(hasFigures(undefined)).toBe(false);
    expect(hasFigures({ ...base, suppressed: true })).toBe(false);
    expect(hasFigures({ ...base, n: 0 })).toBe(false);
    expect(hasFigures({ ...base, items: [{ id: 'a', label: 'A', suppressed: true }] })).toBe(false);
    expect(hasFigures({ ...base, kind: 'choice', items: [{ id: 'a', label: 'A', share: 0 }] })).toBe(true);
  });

  it('positions values and box marks', () => {
    expect(pos(3, 1, 5)).toBe(0.5);
    expect(pos(-9, 1, 5)).toBe(0);
    expect(pos(99, 1, 5)).toBe(1);
    expect(pos(2, 3, 3)).toBe(0.5); // empty range
    expect(pos(NaN, 0, 1)).toBe(0);
    expect(boxMarks(stats, 1, 5, 300)).toEqual({ min: 0, q1: 75, median: 150, q3: 225, max: 300, mean: 165 });
  });

  it('scales bins and labels them', () => {
    expect(binHeights(undefined)).toEqual([]);
    expect(binHeights([{ from: 1, to: 1, count: 0 }])).toEqual([0]);
    expect(binHeights([{ from: 1, to: 1, count: 2 }, { from: 2, to: 2, count: 4 }])).toEqual([0.5, 1]);
  });

  it('labels items and axes', () => {
    const axes = { x: 'Effort', y: 'Impact' };
    expect(itemLabel({ id: 'i', label: 'Idea', axis: 'x' }, axes)).toBe('Idea (Effort)');
    expect(itemLabel({ id: 'i', label: 'Idea', axis: 'y' }, axes)).toBe('Idea (Impact)');
    expect(itemLabel({ id: 'n', label: '' }, axes, 'Guess')).toBe('Guess');
    expect(axisTicks(0, 10)).toEqual([0, 5, 10]);
    expect(axisTicks(3, 3)).toEqual([3]);
  });

  it('formats figures and table cells', () => {
    expect(fig(undefined)).toBe('–');
    expect(fig(null)).toBe('–');
    expect(fig(Infinity)).toBe('–');
    expect(fig(1.234, 'fi')).toBe('1,23');
    expect(numericCells({ id: 'a', label: 'A', stats }, 'en')).toEqual(['5', '1', '2', '3', '4', '5', '3.2', '1.58']);
    expect(numericCells({ id: 'a', label: 'A', stats: { ...stats, n: 1, sd: undefined } })[7]).toBe('–');
    expect(numericCells({ id: 'a', label: 'A' })).toHaveLength(8);
    expect(intervalText({ id: 'a', label: 'A', share: 75, low: 30.06, high: 95.44 }, 'en')).toBe('75% (30.1–95.4%)');
    expect(intervalText({ id: 'a', label: 'A', share: 50, low: 20, high: 80 }, 'sv')).toBe('50 % (20–80 %)');
    expect(intervalText({ id: 'a', label: 'A' })).toBe('–');
  });

  it('remembers the console choice and builds export queries', () => {
    setConsoleSpread(true);
    expect(consoleSpread()).toBe(true);
    setConsoleSpread(false);
    expect(consoleSpread()).toBe(false);
    expect(exportQuery(true)).toBe('?spread=1');
    expect(exportQuery(false)).toBe('');
  });
});
