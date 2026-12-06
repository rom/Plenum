import { describe, expect, it, vi } from 'vitest';
import { clampTop, keyTop, screenReplies, scrollsReplies, throttle, topIndex, wheelSteps, zoomsReplies } from '../src/lib/replynav';
import type { EntryView, QuestionView } from '../src/lib/types';

const entries: EntryView[] = [
  { id: 'a', body: 'Yes', created_at: 1, count: 3, status: 'visible' },
  { id: 'b', body: 'Pending', created_at: 2, status: 'pending' },
  { id: 'c', body: 'No', created_at: 3 },
  { id: 'd', body: 'Hidden', created_at: 4, status: 'hidden' },
];
const questions: QuestionView[] = [
  { id: 'q1', body: 'Open?', status: 'visible', votes: 4, created_at: 1 },
  { id: 'q2', body: 'Waiting?', status: 'pending', votes: 0, created_at: 2 },
  { id: 'q3', body: 'Done?', status: 'answered', votes: 1, created_at: 3 },
];

describe('reply lists on the big screen', () => {
  it('knows which slides scroll and zoom', () => {
    expect(scrollsReplies('open_text')).toBe(true);
    expect(scrollsReplies('qa')).toBe(true);
    expect(scrollsReplies('prediction')).toBe(true);
    expect(scrollsReplies('quadrant_notes')).toBe(false);
    expect(zoomsReplies('quadrant_notes')).toBe(true);
    expect(zoomsReplies('word_cloud')).toBe(false);
    expect(zoomsReplies(undefined)).toBe(false);
  });

  it('lists only what the audience sees, in the screen order', () => {
    expect(screenReplies({ type: 'open_text', entries, resultsVisible: true }).map((r) => [r.id, r.count])).toEqual([
      ['a', 3],
      ['c', 1],
    ]);
    expect(screenReplies({ type: 'open_text', entries, resultsVisible: false })).toEqual([]);
    expect(screenReplies({ type: 'prediction', entries, resultsVisible: true, revealed: false })).toEqual([]);
    expect(screenReplies({ type: 'prediction', entries, resultsVisible: true, revealed: true })).toHaveLength(2);
    const qs = screenReplies({ type: 'qa', questions, resultsVisible: false });
    expect(qs.map((q) => q.id)).toEqual(['q1', 'q3']);
    expect(qs[1]).toMatchObject({ kind: 'question', votes: 1, answered: true });
    expect(screenReplies({ type: 'word_cloud', entries, resultsVisible: true })).toEqual([]);
  });

  it('keeps the first reply within the list', () => {
    expect(clampTop(5, 3)).toBe(2);
    expect(clampTop(-2, 3)).toBe(0);
    expect(clampTop(1.6, 3)).toBe(2);
    expect(clampTop(NaN, 3)).toBe(0);
    expect(clampTop(4, 0)).toBe(0);
  });

  it('moves with the keys', () => {
    expect(keyTop('ArrowDown', 0, 10)).toBe(1);
    expect(keyTop('ArrowUp', 0, 10)).toBe(0);
    expect(keyTop('PageDown', 2, 10, 5)).toBe(7);
    expect(keyTop('PageDown', 8, 10, 5)).toBe(9);
    expect(keyTop('PageUp', 3, 10, 5)).toBe(0);
    expect(keyTop('Home', 6, 10)).toBe(0);
    expect(keyTop('End', 0, 10)).toBe(5);
    expect(keyTop('End', 0, 3)).toBe(0);
    expect(keyTop('a', 0, 10)).toBeNull();
    // On the big screen the page keys stay with the clicker.
    expect(keyTop('PageDown', 0, 10, 5, false)).toBeNull();
    expect(keyTop('PageUp', 3, 10, 5, false)).toBeNull();
    expect(keyTop('ArrowDown', 0, 10, 0)).toBe(1);
  });

  it('turns wheel movement into whole replies', () => {
    expect(wheelSteps(0, 100, 80)).toEqual({ steps: 1, carry: 20 });
    expect(wheelSteps(20, 60, 80)).toEqual({ steps: 1, carry: 0 });
    expect(wheelSteps(0, -170, 80)).toEqual({ steps: -2, carry: -10 });
    expect(wheelSteps(5, NaN, 80)).toEqual({ steps: 0, carry: 5 });
  });

  it('finds the first visible item', () => {
    const items = [
      { top: 0, height: 40 },
      { top: 46, height: 40 },
      { top: 92, height: 60 },
    ];
    expect(topIndex(items, 0)).toBe(0);
    expect(topIndex(items, 38)).toBe(0);
    expect(topIndex(items, 39)).toBe(1); // less than a pixel left
    expect(topIndex(items, 45)).toBe(1);
    expect(topIndex(items, 100)).toBe(2);
    expect(topIndex(items, 1000)).toBe(2);
    expect(topIndex([], 10)).toBe(0);
  });

  it('throttles, always ending with the last value', () => {
    const sent: number[] = [];
    const timers: (() => void)[] = [];
    const clock = {
      set: (fn: () => void) => timers.push(fn),
      clear: () => {},
    };
    const th = throttle((v: number) => sent.push(v), 250, clock);
    th.push(1);
    th.push(2);
    th.push(3);
    expect(sent).toEqual([1]);
    timers.shift()!();
    expect(sent).toEqual([1, 3]);
    timers.shift()!();
    expect(sent).toEqual([1, 3]);
    th.push(4);
    expect(sent).toEqual([1, 3, 4]);
    th.push(5);
    th.cancel();
    expect(timers.length).toBe(1);
    th.push(6);
    expect(sent).toEqual([1, 3, 4, 6]);
  });

  it('uses the real timers by default', () => {
    vi.useFakeTimers();
    try {
      const sent: number[] = [];
      const th = throttle((v: number) => sent.push(v), 250);
      th.push(1);
      th.push(2);
      expect(sent).toEqual([1]);
      vi.advanceTimersByTime(250);
      expect(sent).toEqual([1, 2]);
      th.push(3);
      th.cancel();
      vi.advanceTimersByTime(500);
      expect(sent).toEqual([1, 2]);
    } finally {
      vi.useRealTimers();
    }
  });
});
