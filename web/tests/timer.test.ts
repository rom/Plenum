import { describe, expect, it } from 'vitest';
import { formatClock, parseTimer, timerLimits, timerMilestone, timerSecondsLeft, visibleStep } from '../src/lib/timer';

describe('timerSecondsLeft', () => {
  it('counts down to the deadline with clock skew correction', () => {
    const t = { duration: 30, running: true, deadline: 100_000, remaining: 30_000 };
    // Server time 70 000 arrived when the client clock read 10 000.
    expect(timerSecondsLeft(t, 70_000, 10_000, 10_000)).toBe(30);
    expect(timerSecondsLeft(t, 70_000, 10_000, 39_001)).toBe(1);
    expect(timerSecondsLeft(t, 70_000, 10_000, 40_000)).toBe(0);
    expect(timerSecondsLeft(t, 70_000, 10_000, 99_000)).toBe(0);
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
