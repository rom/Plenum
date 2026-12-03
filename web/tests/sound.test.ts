import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  BUILTIN_SOUNDS,
  builtinName,
  countdownDeadline,
  cuesFor,
  defaultPrefs,
  embedSound,
  eventOn,
  hasSound,
  loadPrefs,
  playsOn,
  secondsLeft,
  SoundEngine,
  soundProblems,
  synth,
  trackFor,
  validSoundSrc,
  type AudioLike,
  type CueState,
  type SoundSettings,
} from '../src/lib/sound';

// ---------- fakes ----------

class FakeParam {
  value = 0;
  setValueAtTime() {}
  exponentialRampToValueAtTime() {}
}
class FakeNode {
  gain = new FakeParam();
  frequency = new FakeParam();
  type = '';
  buffer: unknown = null;
  connect(n: FakeNode) {
    return n;
  }
  start() {}
  stop() {}
}
class FakeContext {
  state: 'running' | 'suspended' | 'closed' = 'running';
  currentTime = 0;
  sampleRate = 8000;
  destination = new FakeNode();
  oscillators = 0;
  buffers = 0;
  resumeWorks = true;
  resumeHangs = false;
  closed = false;
  createGain() {
    return new FakeNode();
  }
  createOscillator() {
    this.oscillators++;
    return new FakeNode();
  }
  createBiquadFilter() {
    return new FakeNode();
  }
  createBufferSource() {
    return new FakeNode();
  }
  createBuffer(_c: number, n: number) {
    this.buffers++;
    const d = new Float32Array(n);
    return { getChannelData: () => d };
  }
  resume() {
    if (this.resumeHangs) return new Promise<void>(() => {});
    if (this.resumeWorks) this.state = 'running';
    return this.resumeWorks ? Promise.resolve() : Promise.reject(new Error('no gesture'));
  }
  close() {
    this.closed = true;
    return Promise.resolve();
  }
}
class FakeAudio implements AudioLike {
  volume = 1;
  loop = false;
  paused = true;
  plays = 0;
  constructor(
    public src: string,
    private allow: () => boolean,
  ) {}
  play() {
    if (!this.allow()) return Promise.reject(Object.assign(new Error('blocked'), { name: 'NotAllowedError' }));
    this.plays++;
    this.paused = false;
    return Promise.resolve();
  }
  pause() {
    this.paused = true;
  }
}

function setup(opts: { running?: boolean; allowAudio?: boolean; enabled?: boolean } = {}) {
  const ctx = new FakeContext();
  if (opts.running === false) ctx.state = 'suspended';
  let allow = opts.allowAudio ?? true;
  const audios: FakeAudio[] = [];
  const engine = new SoundEngine(
    { enabled: opts.enabled ?? true },
    {
      createContext: () => ctx as unknown as AudioContext,
      createAudio: (src) => {
        const a = new FakeAudio(src, () => allow);
        audios.push(a);
        return a;
      },
    },
  );
  return { ctx, engine, audios, setAllow: (v: boolean) => (allow = v) };
}

const flush = () => new Promise((r) => setTimeout(r, 0));

// ---------- pure helpers ----------

describe('sound sources and targets', () => {
  it('accepts only uploads and built-in effects (security)', () => {
    expect(validSoundSrc('/media/abc_DEF-1')).toBe(true);
    for (const b of BUILTIN_SOUNDS) expect(validSoundSrc('builtin:' + b)).toBe(true);
    for (const bad of ['', 'https://cdn.example/a.mp3', '//evil/a.mp3', 'javascript:alert(1)', 'data:audio/wav;base64,AA', '/media/../x', 'builtin:siren', 'builtin:']) {
      expect(validSoundSrc(bad), bad).toBe(false);
    }
    expect(builtinName('builtin:gong')).toBe('gong');
    expect(builtinName('/media/x')).toBeNull();
  });
  it('reports editor problems', () => {
    expect(soundProblems(undefined)).toEqual([]);
    expect(soundProblems({ src: 'builtin:gong', volume: 50, fade_in: 1000 })).toEqual([]);
    expect(soundProblems({ src: 'http://x/a.mp3', volume: 0, fade_in: -1, fade_out: 20000 })).toEqual(['sound.problem.src', 'sound.problem.volume', 'sound.problem.fade']);
  });
  it('maps targets to devices', () => {
    expect(playsOn(undefined, 'screen')).toBe(true);
    expect(playsOn('both', 'phone')).toBe(true);
    expect(playsOn('screen', 'phone')).toBe(false);
    expect(playsOn('phones', 'screen')).toBe(false);
    expect(playsOn('console', 'console')).toBe(true);
    expect(playsOn('screen', 'console')).toBe(false);
    const set: SoundSettings = { events: { reveal: 'both', qa_question: 'console' } };
    expect(eventOn(set, 'reveal', 'phone')).toBe(true);
    expect(eventOn(set, 'countdown', 'screen')).toBe(false);
    expect(eventOn(set, 'qa_question', 'console')).toBe(true);
    expect(eventOn(undefined, 'reveal', 'screen')).toBe(false);
  });
  it('knows whether a device has anything to play', () => {
    expect(hasSound(undefined, [undefined], 'screen')).toBe(false);
    expect(hasSound({ background: { src: '/media/bg', target: 'phones' } }, [], 'phone')).toBe(true);
    expect(hasSound({ events: { answer: 'phones' } }, [], 'phone')).toBe(true);
    expect(hasSound({ events: { answer: 'phones' } }, [], 'screen')).toBe(false);
    expect(hasSound(undefined, [{ sound: { open: { src: 'builtin:pop', target: 'both' } } }], 'phone')).toBe(true);
    expect(hasSound(undefined, [{ sound: { track: { src: '/media/x' } } }], 'phone')).toBe(false);
  });
  it('picks the track: slide track, silence or background', () => {
    const set: SoundSettings = { background: { src: '/media/bg', target: 'both' } };
    expect(trackFor(undefined, set, 'screen')?.src).toBe('/media/bg');
    expect(trackFor({ sound: { track: { src: '/media/own', target: 'screen' } } }, set, 'screen')?.src).toBe('/media/own');
    // A screen-only slide track does not silence phones.
    expect(trackFor({ sound: { track: { src: '/media/own', target: 'screen' } } }, set, 'phone')?.src).toBe('/media/bg');
    expect(trackFor({ sound: { silence: true } }, set, 'screen')).toBeNull();
    expect(trackFor(undefined, { background: { src: '/media/bg', target: 'phones' } }, 'screen')).toBeNull();
  });
  it('reads countdowns', () => {
    expect(countdownDeadline({ started_at: 1, deadline: 21, revealed: false }, undefined)).toBe(21);
    expect(countdownDeadline({ started_at: 1, deadline: 21, revealed: true }, { running: true, deadline: 50 })).toBe(50);
    expect(countdownDeadline({ started_at: 1, deadline: 1, revealed: false }, undefined)).toBeNull();
    expect(countdownDeadline(undefined, { running: false, deadline: 9 })).toBeNull();
    expect(secondsLeft(null, 0)).toBeNull();
    expect(secondsLeft(10_000, 5_500)).toBe(5);
    expect(secondsLeft(10_000, 12_000)).toBe(0);
  });
  it('keeps device preferences: screens on, phones opt in', () => {
    expect(defaultPrefs('screen')).toEqual({ on: true, volume: 100 });
    expect(defaultPrefs('phone').on).toBe(false);
    expect(loadPrefs(null, 'phone')).toEqual({ on: false, volume: 100 });
    expect(loadPrefs('{"on":true,"volume":42.4}', 'phone')).toEqual({ on: true, volume: 42 });
    expect(loadPrefs('{"volume":900}', 'screen')).toEqual({ on: true, volume: 100 });
    expect(loadPrefs('{"on":"yes","volume":"x"}', 'screen')).toEqual({ on: true, volume: 100 });
    expect(loadPrefs('not json', 'phone')).toEqual({ on: false, volume: 100 });
  });
  it('reads the embed sound option', () => {
    expect(embedSound('')).toBe(false);
    expect(embedSound('?sound=1')).toBe(true);
    expect(embedSound('?x=2&sound=on')).toBe(true);
    expect(embedSound('?sound=0')).toBe(false);
  });
});

// ---------- cue mapping ----------

describe('cuesFor', () => {
  const all: SoundSettings = {
    events: { countdown: 'both', time_up: 'both', reveal: 'both', leaderboard: 'both', qa_question: 'console', answer: 'phones', reaction: 'screen' },
  };
  const base: CueState = { active: true, slideId: 'a', slideType: 'quiz', left: null, questions: 0, reactions: 0, answered: 0 };

  it('plays nothing on the first frame or when stopped', () => {
    expect(cuesFor(null, base, all, 'screen')).toEqual([]);
    expect(cuesFor(base, { ...base, active: false, reactions: 5 }, all, 'screen')).toEqual([]);
  });
  it('ticks in the last seconds and sounds time up', () => {
    expect(cuesFor({ ...base, left: 7 }, { ...base, left: 6 }, all, 'screen')).toEqual([]);
    expect(cuesFor({ ...base, left: 6 }, { ...base, left: 5 }, all, 'screen')).toEqual(['tick']);
    expect(cuesFor({ ...base, left: 1 }, { ...base, left: 0 }, all, 'phone')).toEqual(['gong']);
    expect(cuesFor({ ...base, left: 3 }, { ...base, left: 3 }, all, 'screen')).toEqual([]);
    // A new slide never ticks for the old one.
    expect(cuesFor({ ...base, left: 4 }, { ...base, slideId: 'b', left: 3 }, all, 'screen')).toEqual([]);
    // The server stopped a voting timer before the clock saw zero.
    expect(cuesFor({ ...base, left: 1 }, { ...base, left: null, expired: true }, all, 'screen')).toEqual(['gong']);
    expect(cuesFor({ ...base, left: 0 }, { ...base, left: null, expired: true }, all, 'screen')).toEqual([]);
    expect(cuesFor({ ...base, left: 6 }, { ...base, left: 5 }, { events: {} }, 'screen')).toEqual([]);
  });
  it('reveals: success on the screen, the own verdict on phones', () => {
    expect(cuesFor(base, { ...base, revealed: true }, all, 'screen')).toEqual(['success']);
    expect(cuesFor({ ...base, revealed: true }, { ...base, revealed: true }, all, 'screen')).toEqual([]);
    expect(cuesFor(base, { ...base, revealed: true }, all, 'phone')).toEqual([]);
    expect(cuesFor({ ...base, revealed: true }, { ...base, revealed: true, verdict: 'right' }, all, 'phone')).toEqual(['success']);
    expect(cuesFor({ ...base, revealed: true }, { ...base, revealed: true, verdict: 'wrong' }, all, 'phone')).toEqual(['fail']);
    expect(cuesFor({ ...base, revealed: true }, { ...base, revealed: true, verdict: 'partial' }, all, 'phone')).toEqual(['chime']);
    expect(cuesFor({ ...base, revealed: true }, { ...base, revealed: true, verdict: 'none' }, all, 'phone')).toEqual([]);
    expect(cuesFor({ ...base, revealed: true, verdict: 'right' }, { ...base, revealed: true, verdict: 'right' }, all, 'phone')).toEqual([]);
  });
  it('maps leaderboard, Q&A, answers and reactions to their devices', () => {
    expect(cuesFor(base, { ...base, slideId: 'lb', slideType: 'leaderboard' }, all, 'screen')).toEqual(['drumroll']);
    expect(cuesFor(base, { ...base, questions: 1 }, all, 'console')).toEqual(['chime']);
    expect(cuesFor(base, { ...base, questions: 1 }, all, 'screen')).toEqual([]);
    expect(cuesFor(base, { ...base, answered: 1 }, all, 'phone')).toEqual(['pop']);
    expect(cuesFor(base, { ...base, answered: 1 }, all, 'screen')).toEqual([]);
    expect(cuesFor(base, { ...base, reactions: 3 }, all, 'screen')).toEqual(['pop']);
    expect(cuesFor(base, { ...base, reactions: 3 }, all, 'phone')).toEqual([]);
  });
});

// ---------- engine ----------

describe('SoundEngine', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('synthesises every built-in effect', () => {
    const ctx = new FakeContext();
    for (const b of BUILTIN_SOUNDS) synth(ctx as unknown as AudioContext, b, 2);
    expect(ctx.oscillators).toBeGreaterThan(10);
    expect(ctx.buffers).toBeGreaterThan(20);
  });

  it('plays effects only when audible', () => {
    const { ctx, engine } = setup();
    engine.effect('tick');
    expect(ctx.oscillators).toBe(1);
    engine.setMuted(true);
    engine.effect('tick');
    engine.setMuted(false);
    engine.setRemoteMuted(true);
    engine.effect('tick');
    engine.setRemoteMuted(false);
    engine.setEnabled(false);
    engine.effect('tick');
    engine.setEnabled(true);
    engine.setVolume(0);
    engine.effect('tick');
    expect(ctx.oscillators).toBe(1);
    expect(engine.audible).toBe(false);
  });

  it('reports blocked autoplay and recovers after a gesture', async () => {
    vi.useRealTimers();
    const { ctx, engine } = setup({ running: false });
    ctx.resumeWorks = false;
    const changes = vi.fn();
    engine.onchange = changes;
    engine.effect('chime');
    await flush();
    expect(engine.blocked).toBe(true);
    expect(changes).toHaveBeenCalled();
    expect(ctx.oscillators).toBe(0);
    ctx.resumeWorks = true;
    expect(await engine.unlock()).toBe(true);
    expect(engine.blocked).toBe(false);
    engine.effect('chime');
    expect(ctx.oscillators).toBe(2);
  });

  it('marks blocked when resuming never finishes, and probes', async () => {
    const { ctx, engine } = setup({ running: false });
    ctx.resumeHangs = true;
    engine.effect('pop');
    vi.advanceTimersByTime(400);
    expect(engine.blocked).toBe(true);
    const p = engine.probe(100);
    vi.advanceTimersByTime(150);
    expect(await p).toBe(false);
    ctx.resumeHangs = false;
    expect(await engine.probe()).toBe(true);
    expect(engine.blocked).toBe(false);
    // resume after an earlier gesture plays the effect.
    ctx.state = 'suspended';
    engine.effect('pop');
    await Promise.resolve();
    await Promise.resolve();
    expect(ctx.oscillators).toBe(1);
  });

  it('stays silent without Web Audio', async () => {
    const engine = new SoundEngine({}, { createContext: () => null, createAudio: (s) => new FakeAudio(s, () => true) });
    engine.effect('gong');
    expect(await engine.probe()).toBe(true);
    expect(await engine.unlock()).toBe(true);
    const throwing = new SoundEngine({}, { createContext: () => { throw new Error('no audio'); } });
    throwing.effect('gong');
    expect(throwing.blocked).toBe(false);
  });

  it('continues the same track across slides and switches others', () => {
    const { engine, audios } = setup();
    engine.setTrack({ src: '/media/bg', loop: true, volume: 50 });
    expect(audios).toHaveLength(1);
    expect(audios[0].paused).toBe(false);
    expect(audios[0].loop).toBe(true);
    expect(audios[0].volume).toBeCloseTo(0.5);
    engine.setTrack({ src: '/media/bg', loop: true, volume: 100 });
    expect(audios).toHaveLength(1);
    expect(audios[0].volume).toBeCloseTo(1);
    expect(engine.current?.src).toBe('/media/bg');
    engine.setTrack({ src: '/media/other' });
    expect(audios[0].paused).toBe(true);
    expect(audios[1].paused).toBe(false);
    engine.setTrack(null);
    expect(audios[1].paused).toBe(true);
    expect(engine.current).toBeNull();
    // Invalid sources are ignored; built-ins play once.
    engine.setTrack({ src: 'https://evil.example/a.mp3' });
    expect(audios).toHaveLength(2);
  });

  it('fades tracks in and out', () => {
    const { engine, audios } = setup();
    engine.setTrack({ src: '/media/a', fade_in: 500, fade_out: 500, volume: 100 });
    expect(audios[0].volume).toBe(0);
    vi.advanceTimersByTime(250);
    expect(audios[0].volume).toBeCloseTo(0.5);
    vi.advanceTimersByTime(300);
    expect(audios[0].volume).toBeCloseTo(1);
    engine.setTrack({ src: '/media/b' });
    expect(audios[0].paused).toBe(false);
    vi.advanceTimersByTime(250);
    expect(audios[0].volume).toBeCloseTo(0.5);
    vi.advanceTimersByTime(300);
    expect(audios[0].paused).toBe(true);
    // A second fade replaces a running one.
    engine.setTrack({ src: '/media/c', fade_in: 1000 });
    vi.advanceTimersByTime(100);
    engine.setTrack({ src: '/media/c', fade_in: 1000 });
    engine.stop();
    expect(audios.every((a) => a.paused)).toBe(true);
  });

  it('mute stops tracks, unmute resumes, volume scales (WCAG 1.4.2)', async () => {
    vi.useRealTimers();
    const { engine, audios } = setup();
    engine.setTrack({ src: '/media/a', volume: 80 });
    engine.setVolume(50);
    expect(audios[0].volume).toBeCloseTo(0.4);
    engine.setMuted(true);
    expect(audios[0].paused).toBe(true);
    engine.setMuted(false);
    await flush();
    expect(audios[0].paused).toBe(false);
    engine.setRemoteMuted(true);
    expect(audios[0].paused).toBe(true);
    engine.setRemoteMuted(true);
    engine.setRemoteMuted(false);
    await flush();
    expect(audios[0].paused).toBe(false);
  });

  it('handles a track the browser refuses to autoplay', async () => {
    vi.useRealTimers();
    const { engine, audios, setAllow } = setup({ allowAudio: false });
    engine.setTrack({ src: '/media/a' });
    await flush();
    expect(engine.blocked).toBe(true);
    expect(audios[0].paused).toBe(true);
    setAllow(true);
    await engine.unlock();
    expect(audios[0].paused).toBe(false);
    expect(engine.blocked).toBe(false);
  });

  it('does not start a track while disabled (phones before opting in)', async () => {
    vi.useRealTimers();
    const { engine, audios } = setup({ enabled: false });
    engine.setTrack({ src: '/media/a', fade_in: 300 });
    expect(audios[0].paused).toBe(true);
    engine.setEnabled(true);
    await flush();
    expect(audios[0].paused).toBe(false);
  });

  it('plays one-off files and built-ins, never foreign sources', async () => {
    vi.useRealTimers();
    const { ctx, engine, audios, setAllow } = setup();
    engine.play({ src: 'builtin:whoosh' });
    expect(ctx.buffers).toBe(1);
    engine.play({ src: '/media/once', volume: 50 });
    expect(audios[0].plays).toBe(1);
    expect(audios[0].volume).toBeCloseTo(0.5);
    engine.play({ src: 'https://evil.example/a.mp3' });
    expect(audios).toHaveLength(1);
    for (let i = 0; i < 5; i++) engine.play({ src: '/media/x' + i });
    expect(audios[0].paused).toBe(true); // at most four at once
    setAllow(false);
    engine.play({ src: '/media/blocked' });
    await flush();
    expect(engine.blocked).toBe(true);
    engine.setMuted(true);
    expect(audios.every((a) => a.paused)).toBe(true);
    engine.setTrack({ src: 'builtin:gong' });
    engine.stop();
    expect(ctx.closed).toBe(true);
  });

  it('fades out immediately when muted or not playing', () => {
    const { engine, audios } = setup();
    engine.setTrack({ src: '/media/a', fade_out: 2000 });
    engine.setMuted(true);
    engine.setTrack({ src: '/media/b' });
    expect(audios[0].paused).toBe(true);
  });
});
