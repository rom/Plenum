import { describe, expect, it, vi } from 'vitest';
import {
  countdownEnd,
  LATE_MS,
  MAX_OFFSET,
  nextRun,
  offsetProblem,
  planStart,
  roundOffset,
  slideAnchors,
  startProblems,
  StartScheduler,
  startTime,
  type Anchors,
  type Timed,
  type TimerRun,
} from '../src/lib/soundstart';
import { LibraryAudio, seekAudio, verdictEffect, cueSrc, type AudioLike } from '../src/lib/sound';
import type { TimerView } from '../src/lib/types';

describe('offsets and anchors (model validation mirror)', () => {
  it('rounds to 0.1 s without negative zero', () => {
    expect(roundOffset(-3.04)).toBe(-3);
    expect(roundOffset(2.25)).toBe(2.3);
    expect(Object.is(roundOffset(-0.01), 0)).toBe(true);
  });
  it('bounds offsets and allows negative only before a known time', () => {
    expect(offsetProblem(undefined, false)).toBeNull();
    expect(offsetProblem(-3, true)).toBeNull();
    expect(offsetProblem(MAX_OFFSET, false)).toBeNull();
    expect(offsetProblem(-MAX_OFFSET, true)).toBeNull();
    expect(offsetProblem(MAX_OFFSET + 0.1, false)).toBe('sound.problem.offset');
    expect(offsetProblem(-601, true)).toBe('sound.problem.offset');
    expect(offsetProblem(NaN, true)).toBe('sound.problem.offset');
    expect(offsetProblem(-1, false)).toBe('sound.problem.negative');
  });
  it('offers the countdown and the reveal only where they exist', () => {
    expect(slideAnchors(undefined)).toEqual(['slide']);
    expect(slideAnchors({ type: 'content' })).toEqual(['slide']);
    expect(slideAnchors({ type: 'content', timer: 60 })).toEqual(['slide', 'countdown_end']);
    expect(slideAnchors({ type: 'quiz', time_limit: 20 })).toEqual(['slide', 'countdown_end', 'reveal']);
    expect(slideAnchors({ type: 'number', correct_value: 4, timer: 30 })).toEqual(['slide', 'countdown_end', 'reveal']);
    expect(slideAnchors({ type: 'slider' })).toEqual(['slide']);
  });
  it('lists the problems the server would report', () => {
    expect(startProblems(undefined, { type: 'content' })).toEqual([]);
    expect(startProblems({ at: 'countdown_end', offset: -3 }, { type: 'multiple_choice', timer: 30 })).toEqual([]);
    expect(startProblems({ at: 'countdown_end', offset: -3 }, { type: 'content' })).toEqual(['sound.problem.anchor']);
    expect(startProblems({ at: 'reveal', offset: -2 }, { type: 'quiz', time_limit: 20 })).toEqual(['sound.problem.negative']);
    expect(startProblems({ at: 'slide', offset: 900 }, { type: 'content' })).toEqual(['sound.problem.offset']);
  });
});

describe('startTime and planStart', () => {
  const anchors: Anchors = { slide: 10_000, countdown_end: 40_000, reveal: null };
  it('adds the offset to the anchor, or waits for an unknown anchor', () => {
    expect(startTime({ at: 'slide', offset: 12 }, anchors)).toBe(22_000);
    expect(startTime({ at: 'countdown_end', offset: -3 }, anchors)).toBe(37_000);
    expect(startTime({ at: 'countdown_end' }, anchors)).toBe(40_000);
    expect(startTime({ at: 'reveal', offset: 2 }, anchors)).toBeNull();
  });
  it('waits, plays on time, skips short sounds that are late and seeks soundtracks', () => {
    expect(planStart(null, 0, true)).toEqual({ kind: 'pending' });
    expect(planStart(NaN, 0, true)).toEqual({ kind: 'pending' });
    expect(planStart(37_000, 30_000, false)).toEqual({ kind: 'wait', at: 37_000, delay: 7_000 });
    expect(planStart(37_000, 37_000 + LATE_MS, false)).toEqual({ kind: 'play', seek: 0 });
    // A phone joins 20 s after the start.
    expect(planStart(37_000, 57_000, false)).toEqual({ kind: 'skip' });
    expect(planStart(37_000, 57_000, true)).toEqual({ kind: 'play', seek: 20 });
  });
});

describe('countdownEnd', () => {
  const quiz = { started_at: 1_000, deadline: 21_000, revealed: false };
  it('uses the quiz time limit unless revealed early', () => {
    expect(countdownEnd(quiz, null, undefined, null)).toBe(21_000);
    expect(countdownEnd({ ...quiz, revealed: true }, 21_000, undefined, null)).toBe(21_000);
    expect(countdownEnd({ ...quiz, revealed: true }, 15_000, undefined, null)).toBeNull();
    expect(countdownEnd({ ...quiz, revealed: true }, null, undefined, null)).toBeNull();
  });
  it('follows a running timer, forgets a paused one and remembers the end of an expired one', () => {
    expect(countdownEnd(undefined, null, { running: true, deadline: 50_000 }, null)).toBe(50_000);
    expect(countdownEnd(undefined, null, { running: false }, 50_000)).toBeNull();
    expect(countdownEnd(undefined, null, { running: false, expired: true }, 50_000)).toBe(50_000);
    expect(countdownEnd(undefined, null, undefined, 50_000)).toBeNull();
    // A quiz without a time limit has no countdown of its own.
    expect(countdownEnd({ started_at: 1, deadline: 1, revealed: false }, null, undefined, null)).toBeNull();
  });
});

describe('nextRun', () => {
  const tv = (p: Partial<TimerView>): TimerView => ({ duration: 30, running: false, remaining: 30_000, ...p });
  it('starts a new run on reset and on extra time after the end, not on pause', () => {
    let r: TimerRun = nextRun(null, tv({}));
    expect(r).toEqual({ run: 0, reset: true, expired: false, deadline: null });
    r = nextRun(r, tv({ running: true, deadline: 60_000, remaining: 30_000 }));
    expect(r).toMatchObject({ run: 0, deadline: 60_000 });
    r = nextRun(r, tv({ running: false, remaining: 10_000 })); // paused
    expect(r).toMatchObject({ run: 0, deadline: 60_000 });
    r = nextRun(r, tv({ running: true, deadline: 75_000, remaining: 10_000 })); // resumed: later end
    expect(r).toMatchObject({ run: 0, deadline: 75_000 });
    r = nextRun(r, tv({ running: false, remaining: 0, expired: true }));
    expect(r).toMatchObject({ run: 0, expired: true, deadline: 75_000 });
    r = nextRun(r, tv({ running: true, deadline: 120_000, remaining: 30_000 })); // extra time after the end
    expect(r).toMatchObject({ run: 1, expired: false, deadline: 120_000 });
    r = nextRun(r, tv({ running: false, remaining: 30_000 })); // reset
    expect(r).toMatchObject({ run: 2, reset: true, deadline: null });
    r = nextRun(r, undefined);
    expect(r).toEqual({ run: 2, reset: false, expired: false, deadline: null });
  });
});

describe('StartScheduler', () => {
  function fakeTimers() {
    const pending = new Map<number, { f: () => void; ms: number }>();
    let id = 0;
    return {
      pending,
      deps: {
        setTimeout: (f: () => void, ms: number) => {
          pending.set(++id, { f, ms });
          return id;
        },
        clearTimeout: (h: unknown) => pending.delete(h as number),
      },
      runAll() {
        for (const [k, t] of [...pending]) {
          pending.delete(k);
          t.f();
        }
      },
    };
  }
  const item = (key: string, at: number | null, fire: Timed['fire'], seekable = false): Timed => ({ key, at, seekable, fire });

  it('starts 3 s before the countdown ends, once', () => {
    const t = fakeTimers();
    const s = new StartScheduler(t.deps);
    const fire = vi.fn();
    s.sync([item('a', 37_000, fire)], 30_000);
    expect([...t.pending.values()][0].ms).toBe(7_000);
    expect(s.waiting).toEqual(['a']);
    s.sync([item('a', 37_000, fire)], 31_000); // same time: not rescheduled
    expect(t.pending.size).toBe(1);
    t.runAll();
    expect(fire).toHaveBeenCalledExactlyOnceWith(0);
    expect(s.started('a')).toBe(true);
    s.sync([item('a', 37_000, fire)], 38_000);
    expect(fire).toHaveBeenCalledOnce();
  });

  it('cancels on pause, reschedules on resume or extra time', () => {
    const t = fakeTimers();
    const s = new StartScheduler(t.deps);
    const fire = vi.fn();
    s.sync([item('a', 37_000, fire)], 30_000);
    s.sync([item('a', null, fire)], 32_000); // paused
    expect(t.pending.size).toBe(0);
    s.sync([item('a', 45_000, fire)], 40_000); // resumed with 5 s more
    expect([...t.pending.values()][0].ms).toBe(5_000);
    s.sync([item('a', 75_000, fire)], 41_000); // +30 s
    expect(t.pending.size).toBe(1);
    expect([...t.pending.values()][0].ms).toBe(34_000);
    t.runAll();
    expect(fire).toHaveBeenCalledOnce();
  });

  it('forgets a key that is gone (slide change, reset): a new key plays again', () => {
    const t = fakeTimers();
    const s = new StartScheduler(t.deps);
    const fire = vi.fn();
    s.sync([item('slide1:t0', 1_000, fire)], 1_000);
    expect(fire).toHaveBeenCalledTimes(1);
    s.sync([item('slide1:t1', 9_000, fire)], 5_000);
    expect(s.started('slide1:t0')).toBe(false);
    s.sync([], 6_000); // slide changed before the start
    expect(t.pending.size).toBe(0);
    expect(fire).toHaveBeenCalledTimes(1);
  });

  it('late join: skips a short sound, starts a soundtrack part way through', () => {
    const t = fakeTimers();
    const s = new StartScheduler(t.deps);
    const effect = vi.fn();
    const track = vi.fn();
    s.sync([item('fx', 10_000, effect), item('tr', 10_000, track, true)], 25_000);
    expect(effect).not.toHaveBeenCalled();
    expect(s.started('fx')).toBe(true);
    expect(track).toHaveBeenCalledExactlyOnceWith(15);
    s.sync([item('fx', 10_000, effect)], 26_000);
    expect(effect).not.toHaveBeenCalled();
  });

  it('clear() cancels everything', () => {
    const t = fakeTimers();
    const s = new StartScheduler(t.deps);
    s.sync([item('a', 5_000, vi.fn()), item('b', 1_000, vi.fn())], 0);
    s.clear();
    expect(t.pending.size).toBe(0);
    expect(s.started('a')).toBe(false);
  });

  it('uses the real timers by default', () => {
    vi.useFakeTimers();
    try {
      const s = new StartScheduler();
      const fire = vi.fn();
      s.sync([item('a', 2_000, fire)], 0);
      vi.advanceTimersByTime(1_999);
      expect(fire).not.toHaveBeenCalled();
      vi.advanceTimersByTime(1);
      expect(fire).toHaveBeenCalledOnce();
      s.sync([item('b', 2_000, fire)], 0);
      s.clear();
      vi.advanceTimersByTime(5_000);
      expect(fire).toHaveBeenCalledOnce();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('event sound helpers', () => {
  it('maps verdicts to effects and resolves sources', () => {
    expect(verdictEffect('right')).toBe('success');
    expect(verdictEffect('wrong')).toBe('fail');
    expect(verdictEffect('partial')).toBe('chime');
    expect(verdictEffect('none')).toBeNull();
    expect(verdictEffect(null)).toBeNull();
    expect(cueSrc({ effects: { time_up: 'library:alarm' } }, 'time_up', 'gong', 'screen')).toBe('library:alarm');
    expect(cueSrc({ effects: { reveal: 'library:tada' } }, 'reveal', 'fail', 'phone')).toBe('builtin:fail');
    expect(cueSrc(undefined, 'time_up', 'gong', 'phone')).toBe('builtin:gong');
  });
});

describe('seekAudio', () => {
  class El implements AudioLike {
    src = '';
    volume = 1;
    loop = false;
    paused = false;
    currentTime = 0;
    duration = NaN;
    readyState = 0;
    listeners: (() => void)[] = [];
    play() {
      return Promise.resolve();
    }
    pause() {
      this.paused = true;
    }
    addEventListener(_t: string, f: () => void) {
      this.listeners.push(f);
    }
  }
  it('seeks once the length is known, adding the loading time, wrapped for a loop', () => {
    let now = 1_000;
    const el = new El();
    el.loop = true;
    seekAudio(el, 25, () => now);
    expect(el.listeners).toHaveLength(1);
    now = 2_000;
    el.duration = 20;
    el.readyState = 1;
    el.listeners[0]();
    expect(el.currentTime).toBe(6);
  });
  it('leaves a finished one-shot silent and seeks without a known length', () => {
    const el = new El();
    el.readyState = 4;
    el.duration = 10;
    seekAudio(el, 12, () => 0);
    expect(el.paused).toBe(true);
    const open = new El();
    open.readyState = 1;
    seekAudio(open, 3, () => 0);
    expect(open.currentTime).toBe(3);
    const none = new El();
    seekAudio(none, 0);
    expect(none.listeners).toHaveLength(0);
  });
  it('library sounds start at the offset, wrapped for a loop', async () => {
    const started: number[] = [];
    const ctx = {
      state: 'running',
      currentTime: 0,
      destination: {},
      createBuffer: (_c: number, n: number, rate: number) => ({ duration: n / rate, getChannelData: () => new Float32Array(n) }),
      createBufferSource: () => ({ connect: (n: unknown) => n, start: (_w: number, at: number) => started.push(at), stop() {}, buffer: null, loop: false, onended: null }),
      createGain: () => ({ gain: { value: 1, setTargetAtTime() {} }, connect: (n: unknown) => n }),
    } as unknown as AudioContext;
    const loop = new LibraryAudio('library:calm', ctx, async () => ({ data: new Float32Array(2000), rate: 100, loop: true }));
    loop.loop = true;
    seekAudio(loop, 25);
    await loop.play();
    expect(started[0]).toBeCloseTo(5);
    const once = new LibraryAudio('library:pop', ctx, async () => ({ data: new Float32Array(100), rate: 100, loop: false }));
    once.seek(3);
    await once.play();
    expect(started).toHaveLength(1);
    expect(once.paused).toBe(true);
  });
});
