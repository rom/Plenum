import { afterEach, describe, expect, it, vi } from 'vitest';
import { eventCues, LibraryAudio, SoundEngine, soundProblems, validSoundSrc, type AudioLike, type CueState, type SoundSettings } from '../src/lib/sound';
import { Previewer } from '../src/lib/soundpreview';
import type { Rendered } from '../src/lib/soundlib/load';

// ---------- fakes: a Web Audio context that records what plays ----------

class Param {
  value = 1;
  targets: number[] = [];
  setValueAtTime() {}
  exponentialRampToValueAtTime() {}
  setTargetAtTime(v: number) {
    this.targets.push(v);
  }
}
class Node {
  gain = new Param();
  frequency = new Param();
  type = '';
  buffer: { duration: number } | null = null;
  loop = false;
  onended: (() => void) | null = null;
  started: [number, number] | null = null;
  stopped = false;
  connect<T>(n: T) {
    return n;
  }
  start(when = 0, offset = 0) {
    this.started = [when, offset];
  }
  stop() {
    this.stopped = true;
  }
}
class Ctx {
  state: 'running' | 'suspended' = 'running';
  currentTime = 0;
  sampleRate = 8000;
  destination = new Node();
  sources: Node[] = [];
  resumeWorks = true;
  createGain() {
    return new Node();
  }
  createOscillator() {
    return new Node();
  }
  createBiquadFilter() {
    return new Node();
  }
  createBufferSource() {
    const n = new Node();
    this.sources.push(n);
    return n;
  }
  createBuffer(_c: number, n: number, rate: number) {
    const d = new Float32Array(n);
    return { duration: n / rate, getChannelData: () => d };
  }
  resume() {
    if (this.resumeWorks) this.state = 'running';
    return Promise.resolve();
  }
  close() {
    return Promise.resolve();
  }
}

const rendered = (seconds: number, loop: boolean): Rendered => ({ data: new Float32Array(Math.round(seconds * 100)), rate: 100, loop });
const flush = async () => {
  for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0));
};

function setup(opts: { enabled?: boolean } = {}) {
  const ctx = new Ctx();
  const loads: string[] = [];
  const engine = new SoundEngine(
    { enabled: opts.enabled ?? true },
    {
      createContext: () => ctx as unknown as AudioContext,
      createAudio: () => {
        throw new Error('library sounds must not use <audio>');
      },
      loadLibrary: async (id) => {
        loads.push(id);
        return id === 'missing' ? null : rendered(id === 'calm' ? 20 : 1, id === 'calm');
      },
    },
  );
  return { ctx, engine, loads };
}

describe('library sources', () => {
  it('are valid sounds; unknown ids are problems', () => {
    expect(validSoundSrc('library:applause')).toBe(true);
    expect(validSoundSrc('library:siren')).toBe(false);
    expect(soundProblems({ src: 'library:lofi', volume: 50 })).toEqual([]);
    expect(soundProblems({ src: 'library:nope' })).toEqual(['sound.problem.src']);
  });
});

describe('eventCues', () => {
  const base: CueState = { active: true, slideId: 'a', slideType: 'quiz', left: null, questions: 0, reactions: 0, answered: 0 };
  const all: SoundSettings = { events: { countdown: 'both', reveal: 'both', qa_question: 'console', reaction: 'screen' } };
  it('plays the default effect unless the author chose another', () => {
    expect(eventCues(base, { ...base, revealed: true }, all, 'screen')).toEqual([{ event: 'reveal', effect: 'success', src: 'builtin:success' }]);
    const custom: SoundSettings = { ...all, effects: { reveal: 'library:fanfare', countdown: 'library:nope', reaction: '/media/abcdefgh' } };
    expect(eventCues(base, { ...base, revealed: true }, custom, 'screen')[0].src).toBe('library:fanfare');
    // An unknown library id falls back to the default.
    expect(eventCues({ ...base, left: 6 }, { ...base, left: 5 }, custom, 'phone')[0].src).toBe('builtin:tick');
    expect(eventCues(base, { ...base, reactions: 2 }, custom, 'screen')[0]).toEqual({ event: 'reaction', effect: 'pop', src: '/media/abcdefgh' });
  });
  it('on phones: the chosen sound for a right answer, the usual ones for wrong or partly right', () => {
    const custom: SoundSettings = { ...all, effects: { reveal: 'library:tada' } };
    const prev = { ...base, revealed: true };
    expect(eventCues(prev, { ...prev, verdict: 'right' }, custom, 'phone')[0].src).toBe('library:tada');
    expect(eventCues(prev, { ...prev, verdict: 'wrong' }, custom, 'phone')[0].src).toBe('builtin:fail');
    expect(eventCues(prev, { ...prev, verdict: 'partial' }, custom, 'phone')[0].src).toBe('builtin:chime');
  });
});

describe('LibraryAudio', () => {
  it('plays a rendered buffer, glides the volume, pauses without a click and resumes where it was', async () => {
    const ctx = new Ctx();
    const a = new LibraryAudio('library:calm', ctx as unknown as AudioContext, async () => rendered(20, true));
    a.loop = true;
    a.volume = 0.5;
    await a.play();
    expect(a.paused).toBe(false);
    const src = ctx.sources[0];
    expect(src.loop).toBe(true);
    expect(src.started).toEqual([0, 0]);
    a.volume = 0.25;
    expect(a.volume).toBe(0.25);
    await a.play(); // already playing: nothing new
    expect(ctx.sources).toHaveLength(1);
    ctx.currentTime = 25;
    a.pause();
    expect(src.stopped).toBe(true);
    expect(a.paused).toBe(true);
    a.pause();
    await a.play();
    // 25 s into a 20 s loop: 5 s in.
    expect(ctx.sources[1].started![1]).toBeCloseTo(5);
  });

  it('ends a one-shot and reports it', async () => {
    const ctx = new Ctx();
    const a = new LibraryAudio('library:pop', ctx as unknown as AudioContext, async () => rendered(1, false));
    const ended = vi.fn();
    a.onended = ended;
    await a.play();
    ctx.sources[0].onended!();
    expect(a.paused).toBe(true);
    expect(ended).toHaveBeenCalledOnce();
    // A stale end event (an earlier node) is ignored.
    await a.play();
    ctx.sources[0].onended!();
    expect(a.paused).toBe(false);
  });

  it('pausing while the sound still loads keeps it silent', async () => {
    const ctx = new Ctx();
    let release!: (r: Rendered) => void;
    const a = new LibraryAudio('library:calm', ctx as unknown as AudioContext, () => new Promise((r) => (release = r)));
    const p = a.play();
    a.pause();
    release(rendered(2, true));
    await p;
    expect(ctx.sources).toHaveLength(0);
    expect(a.paused).toBe(true);
  });

  it('reports blocked autoplay, unknown sounds and a missing context', async () => {
    vi.useFakeTimers();
    const ctx = new Ctx();
    ctx.state = 'suspended';
    ctx.resumeWorks = false;
    const a = new LibraryAudio('library:pop', ctx as unknown as AudioContext, async () => rendered(1, false));
    const p = a.play().catch((e) => e);
    await vi.advanceTimersByTimeAsync(400);
    expect((await p).name).toBe('NotAllowedError');
    expect(a.paused).toBe(true);
    vi.useRealTimers();
    const b = new LibraryAudio('library:x', new Ctx() as unknown as AudioContext, async () => null);
    await expect(b.play()).rejects.toThrow();
    expect(b.paused).toBe(true);
    const c = new LibraryAudio('library:pop', null, async () => rendered(1, false));
    await c.play();
    expect(c.paused).toBe(true);
    c.pause();
  });
});

describe('SoundEngine with library sounds', () => {
  afterEach(() => vi.useRealTimers());

  it('plays library effects through Web Audio and returns the element', async () => {
    const { ctx, engine, loads } = setup();
    const el = engine.play({ src: 'library:applause', volume: 50 }) as AudioLike;
    expect(el).toBeInstanceOf(LibraryAudio);
    await flush();
    expect(loads).toEqual(['applause']);
    expect(ctx.sources).toHaveLength(1);
    expect(el.volume).toBeCloseTo(0.5);
    expect(engine.play({ src: 'builtin:pop' })).toBeNull();
    expect(engine.play({ src: 'library:siren' })).toBeNull();
    engine.setMuted(true);
    expect(engine.play({ src: 'library:pop' })).toBeNull();
  });

  it('loops library music as a track, continues it across slides, mutes and resumes it', async () => {
    const { ctx, engine } = setup();
    engine.setTrack({ src: 'library:calm' });
    await flush();
    expect(engine.current?.src).toBe('library:calm');
    expect(ctx.sources[0].loop).toBe(true);
    engine.setTrack({ src: 'library:calm', volume: 40 });
    await flush();
    expect(ctx.sources).toHaveLength(1);
    engine.setMuted(true);
    expect(ctx.sources[0].stopped).toBe(true);
    engine.setMuted(false);
    await flush();
    expect(ctx.sources).toHaveLength(2);
    // A track the author set not to repeat.
    engine.setTrack({ src: 'library:pop', loop: false });
    await flush();
    expect(ctx.sources[2].loop).toBe(false);
    engine.setTrack(null);
    engine.stop();
  });

  it('prepares library sounds ahead of time, once, and only when sound is on', async () => {
    const off = setup({ enabled: false });
    off.engine.prepare(['library:calm']);
    expect(off.loads).toEqual([]);
    const { engine, loads } = setup();
    engine.prepare(['library:calm', undefined, '/media/abcdefgh', 'builtin:gong', 'library:calm', 'library:tada']);
    expect(loads).toEqual(['calm', 'tada']);
  });
});

describe('Previewer', () => {
  it('plays one preview at a time and tells listeners', async () => {
    const { ctx, engine } = setup();
    const p = new Previewer(() => engine);
    const seen: (string | null)[] = [];
    const off = p.subscribe((s) => seen.push(s));
    p.play('library:applause');
    await flush();
    p.toggle('library:cheer');
    await flush();
    expect(ctx.sources[0].stopped).toBe(true);
    expect(p.current).toBe('library:cheer');
    // The sound ends by itself.
    ctx.sources[1].onended!();
    expect(p.current).toBeNull();
    p.toggle('library:pop');
    p.toggle('library:pop');
    expect(seen).toEqual([null, 'library:applause', 'library:cheer', null, 'library:pop', null]);
    off();
    p.dispose();
  });

  it('times built-in effects and ignores sources that cannot play', () => {
    vi.useFakeTimers();
    const { engine } = setup();
    const p = new Previewer(() => engine);
    p.play('builtin:gong');
    expect(p.current).toBe('builtin:gong');
    vi.advanceTimersByTime(2000);
    expect(p.current).toBeNull();
    p.play('https://example.org/x.mp3');
    expect(p.current).toBeNull();
    p.stop();
    vi.useRealTimers();
  });
});
