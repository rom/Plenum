import { describe, expect, it } from 'vitest';
import {
  MATRIX_MAX,
  binIndexOf,
  binLabel,
  fieldEmpty,
  formAnswer,
  formProblems,
  formatValue,
  fractionToMatrix,
  heatCells,
  matrixToPercent,
  nudge,
  pinFromClick,
  pointsTotal,
  quadrantOf,
  setPoints,
  sliderUsable,
  snapToStep,
  stepDecimals,
  validEmail,
} from '../src/lib/interactive';
import type { FormField } from '../src/lib/types';

describe('points', () => {
  it('sums only positive finite values', () => {
    expect(pointsTotal({ a: 10, b: 5, c: -3, d: NaN })).toBe(15);
    expect(pointsTotal({})).toBe(0);
  });
  it('clamps to the remaining budget and drops zeros', () => {
    let p = setPoints({}, 'a', 70, 100);
    expect(p).toEqual({ a: 70 });
    p = setPoints(p, 'b', 50, 100);
    expect(p).toEqual({ a: 70, b: 30 });
    expect(pointsTotal(p)).toBe(100);
    // Lowering one frees budget for another.
    p = setPoints(p, 'a', 40, 100);
    expect(setPoints(p, 'b', 60, 100)).toEqual({ a: 40, b: 60 });
    expect(setPoints(p, 'a', 0, 100)).toEqual({ b: 30 });
    expect(setPoints(p, 'a', -5, 100)).toEqual({ b: 30 });
    expect(setPoints(p, 'a', NaN, 100)).toEqual({ b: 30 });
    expect(setPoints({}, 'a', 2.6, 10)).toEqual({ a: 3 });
  });
  it('never exceeds the budget at the boundary', () => {
    const full = { a: 100 };
    expect(setPoints(full, 'b', 1, 100)).toEqual({ a: 100 });
    expect(setPoints(full, 'a', 101, 100)).toEqual({ a: 100 });
  });
});

describe('number', () => {
  it('counts step decimals', () => {
    expect(stepDecimals(1)).toBe(0);
    expect(stepDecimals(0.25)).toBe(2);
    expect(stepDecimals(1e-7)).toBe(6);
    expect(stepDecimals(undefined)).toBe(0);
    expect(stepDecimals(NaN)).toBe(0);
  });
  it('snaps and clamps to the grid that starts at min', () => {
    expect(snapToStep(437, 0, 5000, 10)).toBe(440);
    expect(snapToStep(0.30000000000000004, 0, 1, 0.1)).toBe(0.3);
    expect(snapToStep(7, 1, 10, 3)).toBe(7);
    expect(snapToStep(8.4, 1, 10, 3)).toBe(7);
    expect(snapToStep(-5, 0, 10, 1)).toBe(0);
    expect(snapToStep(50, 0, 10, 1)).toBe(10);
    expect(snapToStep(NaN, 2, 10, 1)).toBe(2);
    expect(snapToStep(4.4, 0, 10, 0)).toBe(4);
    // The top may be off the grid: never snap above max.
    expect(snapToStep(10, 0, 10, 3)).toBe(9);
  });
  it('offers a slider only for a manageable range', () => {
    expect(sliderUsable(0, 100, 1)).toBe(true);
    expect(sliderUsable(0, 1000, 1)).toBe(true);
    expect(sliderUsable(0, 1001, 1)).toBe(false);
    expect(sliderUsable(0, 10, 0)).toBe(false);
    expect(sliderUsable(5, 5, 1)).toBe(false);
  });
  it('formats values and bins for the locale', () => {
    expect(formatValue(1234.5, 'en')).toBe('1,234.5');
    expect(formatValue(1234.5, 'sv', 'kr')).toMatch(/^1\s234,5 kr$/);
    expect(formatValue(1 / 3, 'en', '', 2)).toBe('0.33');
    expect(binLabel({ from: 10, to: 10, count: 1 })).toBe('10');
    expect(binLabel({ from: 10, to: 20, count: 1 }, 'en')).toBe('10–20');
  });
  it('finds the bin of a value', () => {
    const ranges = [
      { from: 0, to: 10, count: 1 },
      { from: 10, to: 20, count: 2 },
    ];
    expect(binIndexOf(ranges, 0)).toBe(0);
    expect(binIndexOf(ranges, 10)).toBe(1);
    expect(binIndexOf(ranges, 20)).toBe(1); // last bin includes its top
    expect(binIndexOf(ranges, 25)).toBe(-1);
    expect(binIndexOf(ranges, undefined)).toBe(-1);
    expect(binIndexOf(ranges, NaN)).toBe(-1);
    const values = [
      { from: 1, to: 1, count: 1 },
      { from: 2, to: 2, count: 1 },
    ];
    expect(binIndexOf(values, 2)).toBe(1);
    expect(binIndexOf(values, 1.5)).toBe(-1);
  });
});

describe('matrix', () => {
  it('maps positions to CSS percentages with y pointing up', () => {
    expect(matrixToPercent({ x: 0, y: 0 })).toEqual({ left: 0, top: 100 });
    expect(matrixToPercent({ x: 10, y: 10 })).toEqual({ left: 100, top: 0 });
    expect(matrixToPercent({ x: 5, y: 2.5 })).toEqual({ left: 50, top: 75 });
    expect(matrixToPercent({ x: -3, y: 99 })).toEqual({ left: 0, top: 0 });
  });
  it('converts taps to half-step positions and back', () => {
    expect(fractionToMatrix(0, 0)).toEqual({ x: 0, y: MATRIX_MAX });
    expect(fractionToMatrix(1, 1)).toEqual({ x: MATRIX_MAX, y: 0 });
    expect(fractionToMatrix(0.33, 0.66)).toEqual({ x: 3.5, y: 3.5 });
    expect(fractionToMatrix(-1, 2)).toEqual({ x: 0, y: 0 });
    const p = fractionToMatrix(0.25, 0.75);
    const pc = matrixToPercent(p);
    expect(pc).toEqual({ left: 25, top: 75 });
  });
  it('names quadrants, centre counting as top right', () => {
    expect(quadrantOf({ x: 1, y: 9 })).toBe(0);
    expect(quadrantOf({ x: 9, y: 9 })).toBe(1);
    expect(quadrantOf({ x: 1, y: 1 })).toBe(2);
    expect(quadrantOf({ x: 9, y: 1 })).toBe(3);
    expect(quadrantOf({ x: 5, y: 5 })).toBe(1);
  });
  it('nudges within bounds', () => {
    expect(nudge({ x: 5, y: 5 }, 0.5, -0.5)).toEqual({ x: 5.5, y: 4.5 });
    expect(nudge({ x: 9.8, y: 0.1 }, 2, -2)).toEqual({ x: 10, y: 0 });
    expect(nudge({ x: 0.5, y: 0.5 }, 0.01, 0.07, 1)).toEqual({ x: 0.51, y: 0.57 });
  });
});

describe('pin', () => {
  const box = { left: 100, top: 50, width: 200, height: 100 };
  it('normalises clicks to 0..1 with four decimals', () => {
    expect(pinFromClick(100, 50, box)).toEqual({ x: 0, y: 0 });
    expect(pinFromClick(300, 150, box)).toEqual({ x: 1, y: 1 });
    expect(pinFromClick(150, 75, box)).toEqual({ x: 0.25, y: 0.25 });
    expect(pinFromClick(133.333333, 50, box)).toEqual({ x: 0.1667, y: 0 });
  });
  it('clamps outside clicks and rejects degenerate boxes', () => {
    expect(pinFromClick(0, 500, box)).toEqual({ x: 0, y: 1 });
    expect(pinFromClick(10, 10, { ...box, width: 0 })).toBeNull();
    expect(pinFromClick(NaN, 10, box)).toBeNull();
  });
  it('builds heat cells relative to the busiest cell', () => {
    const heat = Array.from({ length: 16 }, () => 0);
    heat[0] = 4;
    heat[5] = 2;
    const cells = heatCells(heat, 4);
    expect(cells).toHaveLength(2);
    expect(cells[0]).toEqual({ x: 0, y: 0, size: 0.25, intensity: 1 });
    expect(cells[1]).toEqual({ x: 0.25, y: 0.25, size: 0.25, intensity: 0.5 });
    expect(heatCells(undefined)).toEqual([]);
    expect(heatCells([1, 2], 4)).toEqual([]);
    expect(heatCells(Array.from({ length: 16 }, () => 0), 4)).toEqual([]);
  });
});

describe('form', () => {
  const fields: FormField[] = [
    { id: 'name', label: 'Name', kind: 'short_text', required: true },
    { id: 'mail', label: 'Mail', kind: 'email' },
    { id: 'age', label: 'Age', kind: 'number', min: 0, max: 120 },
    { id: 'ok', label: 'OK', kind: 'checkbox', required: true },
    { id: 'news', label: 'News', kind: 'checkbox' },
    { id: 'langs', label: 'Langs', kind: 'multi_choice', required: true, options: [{ id: 'a', label: 'A' }] },
  ];
  it('knows empty values', () => {
    expect(fieldEmpty(undefined)).toBe(true);
    expect(fieldEmpty('  ')).toBe(true);
    expect(fieldEmpty([])).toBe(true);
    expect(fieldEmpty(NaN)).toBe(true);
    expect(fieldEmpty(false)).toBe(false);
    expect(fieldEmpty(0)).toBe(false);
    expect(fieldEmpty(['a'])).toBe(false);
  });
  it('validates e-mail addresses', () => {
    expect(validEmail('a@b.se')).toBe(true);
    expect(validEmail(' åsa@exempel.se ')).toBe(true);
    expect(validEmail('a@b')).toBe(false);
    expect(validEmail('a b@c.se')).toBe(false);
    expect(validEmail('a@' + 'b'.repeat(260) + '.se')).toBe(false);
  });
  it('lists blocking problems', () => {
    expect(formProblems(fields, {})).toEqual(['name', 'ok', 'langs']);
    expect(formProblems(fields, { name: 'Bo', ok: false, langs: ['a'] })).toEqual(['ok']);
    expect(formProblems(fields, { name: 'Bo', ok: true, langs: ['a'], mail: 'nope', age: 121 })).toEqual(['mail', 'age']);
    expect(formProblems(fields, { name: 'Bo', ok: true, langs: ['a'], mail: ' ', age: 0, news: false })).toEqual([]);
    const lo: FormField[] = [{ id: 'n', label: 'N', kind: 'number', min: 5 }];
    expect(formProblems(lo, { n: 4 })).toEqual(['n']);
  });
  it('builds the payload without blanks', () => {
    expect(formAnswer(fields, { name: '  Bo  ', mail: '', age: 3, ok: true, news: false, langs: [], stray: 'x' })).toEqual({ name: 'Bo', age: 3, ok: true, news: false });
  });
});
