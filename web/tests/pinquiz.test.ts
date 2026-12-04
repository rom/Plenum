import { describe, expect, it } from 'vitest';
import { MAX_AREAS, MIN_AREA, areaKey, clampArea, contains, maxCircleWidth, moveArea, newArea, pct, region, resizeArea, roundHeight, samplePins, setShape } from '../src/lib/pinquiz';
import { pinBoard, quizOfKind, slideProblems, newSlide } from '../src/lib/slides';
import { sampleResults } from '../src/lib/sample';
import type { Area } from '../src/lib/types';

const t = (k: string) => k;
const circle: Area = { shape: 'circle', x: 0.5, y: 0.5, w: 0.2, h: 0.2 };
const rect: Area = { shape: 'rect', x: 0.5, y: 0.5, w: 0.2, h: 0.1 };
const key = (k: string, mods: Partial<KeyboardEvent> = {}) => ({ key: k, ...mods });

describe('pin quiz areas', () => {
  it('keeps areas inside the image and rounds like the server', () => {
    expect(clampArea({ shape: 'rect', x: 0.98, y: -1, w: 0.2, h: 0.3 })).toEqual({ shape: 'rect', x: 0.9, y: 0.15, w: 0.2, h: 0.3 });
    expect(clampArea({ shape: 'circle', x: 0.5, y: 0.5, w: 5, h: 0 })).toEqual({ shape: 'circle', x: 0.5, y: 0.5, w: 1, h: MIN_AREA });
    expect(clampArea({ shape: 'circle', x: NaN, y: Infinity, w: NaN, h: 0.2 })).toMatchObject({ x: 0.5, y: 0.5, w: MIN_AREA });
    // An unknown shape becomes a circle.
    expect(clampArea({ ...rect, shape: 'star' as Area['shape'] }).shape).toBe('circle');
    const odd = clampArea({ shape: 'rect', x: 0.123456789, y: 0.5, w: 0.33333333, h: 0.2 });
    expect(odd.x - odd.w / 2).toBeGreaterThanOrEqual(0);
    expect(odd.w).toBe(0.3333);
  });

  it('keeps circles round on wide and tall images', () => {
    expect(roundHeight(0.2, 16 / 9)).toBeCloseTo(0.3556, 4);
    expect(roundHeight(0.2, 0)).toBe(0.2);
    expect(maxCircleWidth(2)).toBe(0.5);
    expect(maxCircleWidth(0.5)).toBe(1);
    expect(newArea('circle', 2)).toEqual({ shape: 'circle', x: 0.5, y: 0.5, w: 0.2, h: 0.4 });
    expect(newArea('rect', 2)).toEqual({ shape: 'rect', x: 0.5, y: 0.5, w: 0.2, h: 0.2 });
    const grown = resizeArea({ shape: 'circle', x: 0.5, y: 0.5, w: 0.2, h: 0.4 }, 0.1, 0, 2);
    expect(grown.w).toBeCloseTo(0.3, 6);
    expect(grown.h).toBeCloseTo(0.6, 6);
    // Growing a circle by its height keeps it round too.
    expect(resizeArea({ shape: 'circle', x: 0.5, y: 0.5, w: 0.2, h: 0.4 }, 0, 0.2, 2).w).toBeCloseTo(0.3, 6);
    // A circle never outgrows the image.
    expect(resizeArea(circle, 5, 0, 2).h).toBeLessThanOrEqual(1);
    expect(setShape(rect, 'circle', 1)).toEqual({ shape: 'circle', x: 0.5, y: 0.5, w: 0.2, h: 0.2 });
    expect(setShape(circle, 'rect')).toEqual({ ...circle, shape: 'rect' });
    expect(setShape(circle, 'circle')).toBe(circle);
  });

  it('moves and resizes with the keyboard', () => {
    expect(areaKey(rect, key('ArrowRight'))).toMatchObject({ x: 0.51, y: 0.5 });
    expect(areaKey(rect, key('ArrowUp', { shiftKey: true }))).toMatchObject({ x: 0.5, y: 0.45 });
    expect(areaKey(rect, key('ArrowRight', { ctrlKey: true }))).toMatchObject({ w: 0.21, h: 0.1 });
    expect(areaKey(rect, key('ArrowUp', { altKey: true }))).toMatchObject({ w: 0.2, h: 0.09 });
    expect(areaKey(rect, key('+'))).toMatchObject({ w: 0.21, h: 0.11 });
    expect(areaKey(circle, key('-'))).toMatchObject({ w: 0.19, h: 0.19 });
    expect(areaKey(circle, key('Delete'))).toBe('delete');
    expect(areaKey(circle, key('Backspace'))).toBe('delete');
    expect(areaKey(circle, key('a'))).toBeNull();
    // Moving stops at the edge.
    expect(moveArea(rect, 1, 1)).toMatchObject({ x: 0.9, y: 0.95 });
  });

  it('decides inside and outside like the server', () => {
    expect(contains(circle, { x: 0.6, y: 0.5 })).toBe(true);
    expect(contains(circle, { x: 0.58, y: 0.58 })).toBe(false);
    expect(contains(rect, { x: 0.6, y: 0.55 })).toBe(true);
    expect(contains(rect, { x: 0.6001, y: 0.5 })).toBe(false);
    expect(contains({ ...circle, w: 0 }, { x: 0.5, y: 0.5 })).toBe(false);
  });

  it('describes a position in words', () => {
    expect(region({ x: 0.1, y: 0.1 })).toBe('topLeft');
    expect(region({ x: 0.5, y: 0.1 })).toBe('topCentre');
    expect(region({ x: 0.9, y: 0.5 })).toBe('middleRight');
    expect(region({ x: 0.1, y: 0.5 })).toBe('middleLeft');
    expect(region({ x: 0.5, y: 0.5 })).toBe('centre');
    expect(region({ x: 0.5, y: 0.9 })).toBe('bottomCentre');
    expect(region({ x: 0.9, y: 0.9 })).toBe('bottomRight');
    expect(pct(0.12345)).toBe(12.3);
  });

  it('builds sample results for the editor preview', () => {
    const pins = samplePins([circle, rect]);
    expect(pins).toHaveLength(24);
    expect(pins.some((p) => p.hit === 'correct')).toBe(true);
    expect(pins.some((p) => p.hit === 'wrong')).toBe(true);
    for (const p of pins) expect(p.hit === 'correct').toBe(contains(circle, p) || contains(rect, p));
    expect(samplePins([]).every((p) => p.hit === 'wrong')).toBe(true);
    const s = { ...quizOfKind(newSlide('quiz', t), 'pin', t), image: '/media/x', image_alt: 'Map', areas: [circle] };
    const r = sampleResults(s);
    expect(r.quiz?.pins).toHaveLength(24);
    expect(r.quiz?.area_hits).toHaveLength(1);
    expect(r.quiz?.correct).toBe(r.quiz?.area_hits?.[0]);
    expect(MAX_AREAS).toBe(10);
  });
});

describe('pin quiz slides', () => {
  it('reports what the server would reject', () => {
    const q = quizOfKind(newSlide('quiz', t), 'pin', t);
    expect(q).toMatchObject({ quiz_kind: 'pin', image_alt: '', areas: [] });
    expect(slideProblems({ ...q, image: '/media/x' })).toEqual(['editor.problem.imageAlt', 'editor.problem.pinAreas']);
    expect(slideProblems({ ...q, image: '/media/x', image_alt: 'A map', areas: [circle] })).toEqual([]);
    // Switching away and back keeps nothing stale; staying keeps the areas.
    expect(quizOfKind({ ...q, areas: [circle] }, 'pin', t).areas).toEqual([circle]);
    expect(quizOfKind({ ...q, quiz_kind: 'order', areas: [circle] }, 'pin', t).areas).toEqual([]);
    expect(quizOfKind({ ...q, areas: [circle], image_alt: 'A map' }, 'order', t)).not.toHaveProperty('areas');
  });

  it('treats the image as the board, not decoration', () => {
    expect(pinBoard({ id: 'a', type: 'pin', title: '' })).toBe(true);
    expect(pinBoard({ id: 'a', type: 'quiz', quiz_kind: 'pin', title: '' })).toBe(true);
    expect(pinBoard({ id: 'a', type: 'quiz', title: '' })).toBe(false);
    expect(pinBoard(undefined)).toBe(false);
  });
});
