import { describe, expect, it } from 'vitest';
import {
  MAX_MILESTONES,
  MAX_STEPS,
  PROGRESS_DESIGNS,
  SAMPLE,
  formatPercent,
  fraction,
  fromView,
  gauge,
  hiddenNow,
  isDesign,
  milestones,
  percent,
  progressSettings,
  progressText,
  ring,
  selfPaced,
  shortText,
  steps,
  withDefaults,
  type Progress,
} from '../src/lib/progress';
import { translate } from '../src/lib/i18n';
import en from '../src/i18n/en.json';
import sv from '../src/i18n/sv.json';
import nb from '../src/i18n/nb.json';
import da from '../src/i18n/da.json';
import fi from '../src/i18n/fi.json';

const dicts = { en, sv, nb, da, fi } as Record<string, Record<string, string>>;
const tr = (l: string) => (k: string, p?: Record<string, string | number>) => translate(dicts, l, k, p);
const t = tr('en');

const at = (current: number, total: number, counted = true): Progress => fromView({ current, total, counted }, 'interactive')!;

describe('progress settings', () => {
  it('matches the server enum and defaults', () => {
    expect(PROGRESS_DESIGNS).toEqual(['bar', 'steps', 'numbers', 'percent', 'dots', 'ring', 'road', 'gauge']);
    expect(isDesign('ring')).toBe(true);
    expect(isDesign('RING')).toBe(false);
    expect(progressSettings(undefined)).toBeNull();
    expect(progressSettings({ enabled: false, design: 'ring' })).toBeNull();
    expect(progressSettings({ enabled: true })).toEqual({ enabled: true, design: 'bar', count: 'interactive', position: 'top' });
    expect(progressSettings({ enabled: true, design: 'nope' as never, count: 'x' as never, position: 'y' as never, on_screen: true, hide_countdown: true })).toEqual({
      enabled: true, design: 'bar', count: 'interactive', position: 'top', on_screen: true, hide_countdown: true,
    });
    // Switched off, the choices are kept for when it is switched back on.
    expect(withDefaults({ enabled: false, design: 'gauge', count: 'all', position: 'bottom' })).toEqual({ enabled: false, design: 'gauge', count: 'all', position: 'bottom' });
  });
  it('hides during a running quiz countdown only when asked', () => {
    const s = withDefaults({ enabled: true, hide_countdown: true });
    expect(hiddenNow(s, 'quiz', { revealed: false })).toBe(true);
    expect(hiddenNow(s, 'quiz', { revealed: true })).toBe(false);
    expect(hiddenNow(s, 'quiz', undefined)).toBe(false);
    expect(hiddenNow(s, 'multiple_choice', { revealed: false })).toBe(false);
    expect(hiddenNow(withDefaults({ enabled: true }), 'quiz', { revealed: false })).toBe(false);
    // Slide countdowns: hidden while one runs, on any slide type.
    expect(hiddenNow(s, 'content', null, { running: true })).toBe(true);
    expect(hiddenNow(s, 'multiple_choice', undefined, { running: false })).toBe(false);
    expect(hiddenNow(s, 'multiple_choice', undefined, null)).toBe(false);
    expect(hiddenNow(withDefaults({ enabled: true }), 'content', null, { running: true })).toBe(false);
  });
});

describe('progress positions', () => {
  it('follows the presenter', () => {
    expect(fromView(undefined, 'interactive')).toBeNull();
    expect(fromView({ current: 0, total: 0, counted: false }, 'all')).toBeNull();
    const p = at(3, 8);
    expect(p).toMatchObject({ current: 3, total: 8, done: 3, unit: 'question', estimate: false, selfPaced: false });
    expect(fraction(p)).toBe(3 / 8);
    expect(percent(p)).toBe(38);
    expect(fromView({ current: 2, total: 5, counted: true }, 'all')!.unit).toBe('slide');
    // Out-of-range numbers from a stale frame are clamped.
    expect(fromView({ current: 12, total: 5, counted: true }, 'interactive')!.current).toBe(5);
    expect(fromView({ current: -1, total: 5, counted: true }, 'interactive')).toMatchObject({ current: 0, counted: false });
  });
  it('counts a self-paced participant’s own answers', () => {
    expect(selfPaced(0, 0, 0, false)).toBeNull();
    const p = selfPaced(2, 6, 1, false)!;
    expect(p).toMatchObject({ current: 3, total: 6, done: 1, selfPaced: true });
    expect(fraction(p)).toBeCloseTo(1 / 6);
    // Past the end ("Thank you") stays on the last question.
    expect(selfPaced(9, 6, 6, false)).toMatchObject({ current: 6, done: 6 });
    expect(fraction(selfPaced(9, 6, 6, false)!)).toBe(1);
  });
});

describe('progress text', () => {
  it('names the question, slide or answered count', () => {
    expect(progressText(at(3, 8), t)).toBe('Question 3 of 8');
    expect(progressText(at(2, 8, false), t)).toBe('2 of 8 questions done');
    expect(progressText(fromView({ current: 4, total: 9, counted: true }, 'all')!, t)).toBe('Slide 4 of 9');
    expect(progressText(fromView({ current: 4, total: 9, counted: false }, 'all')!, t)).toBe('4 of 9 slides done');
    expect(progressText(selfPaced(2, 6, 1, false)!, t)).toBe('Question 3 of 6, 1 answered');
    expect(progressText(selfPaced(2, 6, 1, true)!, t)).toBe('Question 3 of about 6, 1 answered');
    expect(shortText(at(3, 8))).toBe('3/8');
    expect(shortText(selfPaced(2, 6, 1, true)!)).toBe('1/~6');
  });
  it('is translated in every audience language', () => {
    for (const l of ['sv', 'nb', 'da', 'fi']) {
      for (const p of [at(3, 8), at(2, 8, false), selfPaced(2, 6, 1, true)!, fromView({ current: 1, total: 2, counted: true }, 'all')!]) {
        const s = progressText(p, tr(l));
        expect(s).not.toBe(progressText(p, t));
        expect(s).not.toMatch(/[{}]|progress\./);
      }
      expect(tr(l)('progress.label')).not.toBe('Progress');
    }
    expect(formatPercent(at(3, 8), 'en')).toBe('38%');
    expect(formatPercent(at(3, 8), 'sv').replace(/\s/g, ' ')).toBe('38 %');
  });
});

describe('progress designs', () => {
  it('bar, numbers and percent fill to the share done', () => {
    expect(fraction(at(0, 4))).toBe(0);
    expect(fraction(at(4, 4))).toBe(1);
    expect(percent(at(1, 3))).toBe(33);
  });
  it('steps and dots: one state per question, the current one marked', () => {
    expect(steps(at(3, 5))).toEqual(['done', 'done', 'current', 'todo', 'todo']);
    // Between questions the last one counted is done, nothing is current.
    expect(steps(at(2, 4, false))).toEqual(['done', 'done', 'todo', 'todo']);
    expect(steps(at(0, 3, false))).toEqual(['todo', 'todo', 'todo']);
    // Self-paced: answered ones are done wherever the participant is.
    expect(steps(selfPaced(1, 4, 3, false)!)).toEqual(['done', 'done', 'done', 'todo']);
    expect(steps(selfPaced(2, 4, 1, false)!)).toEqual(['done', 'todo', 'current', 'todo']);
    // Long decks fall back to a continuous bar.
    expect(steps(at(1, MAX_STEPS))).toHaveLength(MAX_STEPS);
    expect(steps(at(1, MAX_STEPS + 1))).toBeNull();
  });
  it('ring: dash offset shrinks as it fills', () => {
    const empty = ring(at(0, 4));
    expect(empty.offset).toBeCloseTo(empty.circumference);
    expect(ring(at(2, 4)).offset).toBeCloseTo(empty.circumference / 2);
    expect(ring(at(4, 4)).offset).toBeCloseTo(0);
  });
  it('road: milestones spread along the road', () => {
    expect(milestones(at(2, 3))).toEqual([{ at: 0, state: 'done' }, { at: 50, state: 'current' }, { at: 100, state: 'todo' }]);
    expect(milestones(at(1, 1))).toEqual([{ at: 100, state: 'current' }]);
    expect(milestones(at(1, MAX_MILESTONES + 1))).toBeNull();
  });
  it('gauge: the needle sweeps a half circle', () => {
    expect(gauge(at(0, 4))).toMatchObject({ angle: -90, x: 10, y: 50 });
    expect(gauge(at(2, 4))).toMatchObject({ angle: 0, x: 50, y: 10 });
    expect(gauge(at(4, 4))).toMatchObject({ angle: 90, x: 90, y: 50 });
  });
  it('the settings sample is question 3 of 8', () => {
    expect(progressText(SAMPLE, t)).toBe('Question 3 of 8');
  });
});
