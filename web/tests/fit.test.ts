// Fit-to-space on the slide stage (lib/fit.ts): content never draws over
// the title, the join bar or the footer. Lists drop their last items first,
// then the rest is zoomed out; the DOM side is checked in a real browser by
// a11y/run.mjs (overlap check).
import { describe, expect, it } from 'vitest';
import { fitBox, fitZoom, largestFitting, MIN_FIT_ZOOM, overflows, type FitTarget } from '../src/lib/fit';

/**
 * A fake box: items of the given heights stacked with a footer line of
 * `extra` px, at zoom z the box offers avail / z own pixels. With `reflow`
 * the content shrinks as the zoom goes down (wider lines, fewer of them).
 */
function fake(heights: number[], avail: number, opts: { extra?: number; fixed?: number; reflow?: number } = {}) {
  let shown = heights.length;
  let z = 1;
  const t: FitTarget & { zoom: () => number; shownNow: () => number } = {
    items: () => heights.length,
    showItems: (n) => (shown = n),
    setZoom: (v) => (z = v),
    measure: () => {
      const list = heights.slice(0, shown).reduce((a, b) => a + b, 0);
      const content = (opts.fixed ?? 0) + list + (shown < heights.length ? (opts.extra ?? 0) : 0);
      return { content: content * (1 - (opts.reflow ?? 0) * (1 - z)), avail: avail / z };
    },
    zoom: () => z,
    shownNow: () => shown,
  };
  return t;
}

describe('fitZoom', () => {
  it('scales to the available height, within [min, 1]', () => {
    expect(fitZoom(1, { content: 200, avail: 100 })).toBe(0.5);
    expect(fitZoom(1, { content: 100, avail: 200 })).toBe(1);
    expect(fitZoom(1, { content: 1000, avail: 100 })).toBe(MIN_FIT_ZOOM);
    expect(fitZoom(1, { content: 1000, avail: 100 }, 0.05)).toBe(0.1);
    // Measured at zoom 0.5 (avail in own pixels is doubled).
    expect(fitZoom(0.5, { content: 300, avail: 400 })).toBe(0.66);
  });
  it('is safe with empty or broken measurements', () => {
    expect(fitZoom(1, { content: 0, avail: 100 })).toBe(1);
    expect(fitZoom(1, { content: 100, avail: 0 })).toBe(1);
    expect(fitZoom(0, { content: 100, avail: 50 })).toBe(1);
    expect(fitZoom(1, { content: NaN, avail: 50 })).toBe(1);
  });
  it('ignores sub-pixel overflow', () => {
    expect(overflows({ content: 100.6, avail: 100 })).toBe(false);
    expect(overflows({ content: 102, avail: 100 })).toBe(true);
  });
});

describe('largestFitting', () => {
  it('finds the largest count that fits', () => {
    for (let limit = 0; limit <= 20; limit++) {
      let calls = 0;
      const n = largestFitting(20, (k) => (calls++, k <= limit), 0);
      expect(n).toBe(limit);
      expect(calls).toBeLessThanOrEqual(6);
    }
  });
  it('keeps the minimum when nothing fits, and everything when all fit', () => {
    expect(largestFitting(10, () => false, 1)).toBe(1);
    expect(largestFitting(10, () => true, 1)).toBe(10);
    expect(largestFitting(0, () => false, 1)).toBe(0);
  });
});

describe('fitBox', () => {
  it('leaves content that fits alone', () => {
    const t = fake([50, 50], 200);
    expect(fitBox(t)).toEqual({ shown: 2, hidden: 0, zoom: 1 });
  });
  it('drops the last items of a wall and counts them, the "+N more" line included', () => {
    // Nine answers of 100 px in 430 px, with a 30 px "+N more" line: 4 fit.
    const t = fake(Array(9).fill(100), 430, { extra: 30 });
    const r = fitBox(t);
    expect(r).toEqual({ shown: 4, hidden: 5, zoom: 1 });
    expect(t.shownNow()).toBe(4);
  });
  it('zooms out what is not a list (e.g. three scale statements)', () => {
    const t = fake([], 400, { fixed: 900 });
    const r = fitBox(t);
    expect(r.hidden).toBe(0);
    expect(r.zoom).toBeLessThanOrEqual(400 / 900);
    expect(r.zoom).toBeGreaterThan(400 / 900 - 0.02);
    expect(overflows(t.measure())).toBe(false);
  });
  it('zooms out a single item that is taller than the box', () => {
    const t = fake([600, 100], 300, { extra: 30 });
    const r = fitBox(t);
    expect(r.shown).toBe(1);
    expect(overflows(t.measure())).toBe(false);
    expect(r.zoom).toBeLessThan(1);
  });
  it('follows content that reflows while zooming', () => {
    const t = fake([], 500, { fixed: 1000, reflow: 0.5 });
    const r = fitBox(t);
    expect(overflows(t.measure())).toBe(false);
    // Never smaller than the plain ratio (avail / content at zoom 1).
    expect(r.zoom).toBeGreaterThanOrEqual(0.5);
  });
  it('stops at the smallest zoom (the rest is clipped, never drawn over the title)', () => {
    const t = fake([], 100, { fixed: 5000 });
    expect(fitBox(t).zoom).toBe(MIN_FIT_ZOOM);
  });
  it('starts over from all items and zoom 1 each time', () => {
    const heights = Array(6).fill(100);
    const t = fake(heights, 250);
    expect(fitBox(t).shown).toBe(2);
    heights.splice(0, 5);
    expect(fitBox(t)).toEqual({ shown: 1, hidden: 0, zoom: 1 });
  });
});
