import { describe, expect, it } from 'vitest';
import {
  cleanTimerOptions,
  countdownOver,
  countdownTimer,
  formatClock,
  hasTimer,
  localCountdown,
  parseTimer,
  received,
  selfTimed,
  setTimerOption,
  timerAllowed,
  timerAuto,
  timerLimits,
  timerLocks,
  timerMilestone,
  timerOnPhones,
  timerOnScreen,
  timerSecondsLeft,
  visibleStep,
} from '../src/lib/timer';
import type { Slide } from '../src/lib/types';

describe('timerSecondsLeft', () => {
  it('counts down to the deadline with clock skew correction', () => {
    const t = { duration: 30, running: true, deadline: 100_000, remaining: 30_000 };
    // Server time 70 000 arrived when the client clock read 10 000.
    expect(timerSecondsLeft(t, 70_000, 10_000, 10_000)).toBe(30);
    expect(timerSecondsLeft(t, 70_000, 10_000, 39_001)).toBe(1);
    expect(timerSecondsLeft(t, 70_000, 10_000, 40_000)).toBe(0);
    expect(timerSecondsLeft(t, 70_000, 10_000, 99_000)).toBe(0);
  });
  it('never shows more than the server sent when the clock was read just before the frame arrived', () => {
    const t = { duration: 300, running: true, deadline: 125_000, remaining: 125_000 };
    // The component's first clock reading (9 999) can come a millisecond
    // before the reading taken when the frame arrived (10 000).
    expect(timerSecondsLeft(t, 0, 10_000, 9_999)).toBe(125);
    expect(timerSecondsLeft(t, 0, 10_000, 9_000)).toBe(125);
    // A skew-only caller passes clientAt 0 and is unaffected.
    expect(timerSecondsLeft(t, 0, 0, 1)).toBe(125);
  });
  it('shows the frozen remainder while paused and zero when expired', () => {
    expect(timerSecondsLeft({ duration: 60, running: false, remaining: 12_345 }, 0, 0, 9e9)).toBe(13);
    expect(timerSecondsLeft({ duration: 60, running: false, remaining: -5 }, 0, 0, 0)).toBe(0);
    expect(timerSecondsLeft({ duration: 60, running: true, remaining: 4000 }, 0, 0, 0)).toBe(4);
    expect(timerSecondsLeft({ duration: 60, running: false, remaining: 0, expired: true }, 0, 0, 0)).toBe(0);
  });
});

describe('formatClock', () => {
  it('formats minutes and hours', () => {
    expect(formatClock(0)).toBe('0:00');
    expect(formatClock(9)).toBe('0:09');
    expect(formatClock(75)).toBe('1:15');
    expect(formatClock(1800)).toBe('30:00');
    expect(formatClock(3725)).toBe('1:02:05');
    expect(formatClock(-3)).toBe('0:00');
    expect(formatClock(5.9)).toBe('0:05');
  });
});

describe('parseTimer', () => {
  it('accepts the allowed range and empty for off', () => {
    expect(parseTimer('')).toBeUndefined();
    expect(parseTimer(' 0 ')).toBeUndefined();
    expect(parseTimer(0)).toBeUndefined();
    expect(parseTimer(String(timerLimits.min))).toBe(10);
    expect(parseTimer(timerLimits.max)).toBe(1800);
    expect(parseTimer(' 45 ')).toBe(45);
  });
  it('rejects out of range and malformed values', () => {
    for (const v of ['9', '1801', '-10', '1.5', '1e2', 'abc', '30s', '０３０']) expect(parseTimer(v)).toBeNull();
  });
});

describe('timerMilestone', () => {
  it('announces minutes and the final seconds', () => {
    expect([0, 5, 10, 30, 60, 120, 1800].every(timerMilestone)).toBe(true);
    expect([1, 4, 11, 29, 59, 61, 90].some(timerMilestone)).toBe(false);
  });
  it('announces long countdowns every five minutes only', () => {
    expect([300, 600, 900, 1500].every(timerMilestone)).toBe(true);
    expect([360, 420, 540, 1740].some(timerMilestone)).toBe(false);
    // Never every second: at most a handful of announcements in 30 minutes.
    const n = Array.from({ length: 1801 }, (_, i) => i).filter(timerMilestone).length;
    expect(n).toBeLessThanOrEqual(15);
  });
});

const sl = (o: Partial<Slide>): Slide => ({ id: 's', type: 'multiple_choice', title: 'Q', ...o }) as Slide;

describe('countdown options', () => {
  it('allows a countdown on every slide except quiz questions', () => {
    expect(timerAllowed('content')).toBe(true);
    expect(timerAllowed('leaderboard')).toBe(true);
    expect(timerAllowed('word_cloud')).toBe(true);
    expect(timerAllowed('quiz')).toBe(false);
    expect(timerAllowed(undefined)).toBe(false);
    expect(hasTimer(sl({ type: 'quiz', timer: 30 }))).toBe(false);
    expect(hasTimer(sl({ timer: 0 }))).toBe(false);
    expect(hasTimer(undefined)).toBe(false);
  });
  it('defaults: manual, lock on questions, both places', () => {
    const q = sl({ timer: 60 });
    expect([timerLocks(q), timerAuto(q), timerOnScreen(q), timerOnPhones(q)]).toEqual([true, false, true, true]);
    const c = sl({ type: 'content', timer: 300, timer_start: 'auto', timer_show: 'phones' });
    expect([timerLocks(c), timerAuto(c), timerOnScreen(c), timerOnPhones(c)]).toEqual([false, true, false, true]);
    expect(timerLocks(sl({ timer: 60, timer_end: 'show' }))).toBe(false);
    expect(timerOnPhones(sl({ timer: 60, timer_show: 'screen' }))).toBe(false);
  });
  it('runs a participant clock only on automatic countdowns of questions', () => {
    expect(selfTimed(sl({ timer: 60, timer_start: 'auto' }))).toBe(true);
    expect(selfTimed(sl({ timer: 60 }))).toBe(false);
    expect(selfTimed(sl({ type: 'content', timer: 60, timer_start: 'auto' }))).toBe(false);
    expect(selfTimed(sl({ type: 'quiz', timer: 60, timer_start: 'auto' }))).toBe(false);
  });
  it('stores defaults as absent and drops options without a countdown', () => {
    const s = sl({ timer: 60 });
    setTimerOption(s, 'timer_start', 'auto');
    setTimerOption(s, 'timer_end', 'show');
    setTimerOption(s, 'timer_show', 'phones');
    expect([s.timer_start, s.timer_end, s.timer_show]).toEqual(['auto', 'show', 'phones']);
    setTimerOption(s, 'timer_start', 'manual');
    setTimerOption(s, 'timer_end', 'lock');
    setTimerOption(s, 'timer_show', 'both');
    expect('timer_start' in s || 'timer_end' in s || 'timer_show' in s).toBe(false);
    setTimerOption(s, 'timer_show', 'screen');
    s.timer = undefined;
    cleanTimerOptions(s);
    expect('timer_show' in s).toBe(false);
    const c = sl({ type: 'content', timer: 60, timer_end: 'show' });
    cleanTimerOptions(c);
    expect('timer_end' in c).toBe(false);
  });
});

describe('participant countdowns', () => {
  it('counts down to the server deadline with the skew of its response', () => {
    // The server said 1 000 000 when the phone's clock read 400 000.
    const cd = received({ slide_id: 'q', duration: 60, started_at: 990_000, deadline: 1_050_000, server_time: 1_000_000, lock: true }, 400_000);
    const t = countdownTimer(cd, 400_000);
    expect(t).toMatchObject({ duration: 60, running: true, deadline: 1_050_000, remaining: 50_000, lock: true, auto: true });
    expect(timerSecondsLeft(t, cd.server_time - cd.client_at, 0, 400_000)).toBe(50);
    expect(countdownOver(cd, 449_999)).toBe(false);
    expect(countdownOver(cd, 450_000)).toBe(true);
    const up = countdownTimer(cd, 451_000);
    expect(up).toMatchObject({ running: false, expired: true, remaining: 0 });
    expect(up.deadline).toBeUndefined();
    expect(countdownOver(undefined, 0)).toBe(false);
  });
  it('starts a local estimate while offline', () => {
    const cd = localCountdown('q', 30, false, 5000);
    expect(cd).toMatchObject({ local: true, started_at: 5000, deadline: 35_000, lock: false });
    expect(countdownOver(cd, 34_999)).toBe(false);
    expect(countdownOver(cd, 35_000)).toBe(true);
  });
});

describe('visibleStep', () => {
  it('skips hidden slides in both directions', () => {
    expect(visibleStep(0, 1, 5, [1, 2])).toBe(3);
    expect(visibleStep(3, -1, 5, [1, 2])).toBe(0);
    expect(visibleStep(3, 1, 5, [4])).toBe(-1);
    expect(visibleStep(0, -1, 5)).toBe(-1);
    expect(visibleStep(2, 1, 5)).toBe(3);
    expect(visibleStep(1, 1, 3, [0, 2])).toBe(-1);
  });
});
