import { afterEach, describe, expect, it, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import en from '../src/i18n/en.json';
import sv from '../src/i18n/sv.json';
import nb from '../src/i18n/nb.json';
import da from '../src/i18n/da.json';
import fi from '../src/i18n/fi.json';
import {
  descKey,
  EFFECT_CATEGORIES,
  fold,
  formatSeconds,
  LIBRARY,
  libraryId,
  libraryItem,
  librarySrc,
  MUSIC_CATEGORIES,
  nameKey,
  searchLibrary,
} from '../src/lib/soundlib/index';
import {
  adsr,
  applyEnv,
  CEILING,
  chord,
  echo,
  fadeEdges,
  filter,
  freq,
  hz,
  loudness,
  master,
  midi,
  modal,
  noise,
  osc,
  peak,
  perc,
  pink,
  pluck,
  RATE,
  reverb,
  rng,
  seamless,
  stepCount,
  steps,
  stepTime,
  TARGET_DB,
  tone,
  Track,
} from '../src/lib/soundlib/dsp';
import { handleRender, missingRecipes, renderLibrary } from '../src/lib/soundlib/render';
import { CACHE_SIZE, loadLibrary, resetLoader } from '../src/lib/soundlib/load';

const dicts: Record<string, Record<string, string>> = { en, sv, nb, da, fi };

// ---------- index ----------

describe('library index', () => {
  it('has enough original effects and music, with unique ids and known categories', () => {
    const ids = LIBRARY.map((x) => x.id);
    expect(new Set(ids).size).toBe(ids.length);
    for (const id of ids) expect(id).toMatch(/^[a-z0-9]+$/);
    const effects = LIBRARY.filter((x) => x.kind === 'effect');
    const music = LIBRARY.filter((x) => x.kind === 'music');
    expect(effects.length).toBeGreaterThanOrEqual(30);
    expect(music.length).toBeGreaterThanOrEqual(12);
    for (const x of effects) expect(EFFECT_CATEGORIES as readonly string[]).toContain(x.category);
    for (const x of music) {
      expect(MUSIC_CATEGORIES as readonly string[]).toContain(x.category);
      expect(x.loop).toBe(true);
      expect(x.seconds).toBeCloseTo((x.bars! * x.beats! * 60) / x.bpm!, 5);
    }
    // Every category offers something.
    for (const c of EFFECT_CATEGORIES) expect(effects.some((x) => x.category === c), c).toBe(true);
    for (const c of MUSIC_CATEGORIES) expect(music.some((x) => x.category === c), c).toBe(true);
  });

  it('matches the server list (model.LibrarySounds)', () => {
    const go = readFileSync(join(__dirname, '../../internal/model/sound.go'), 'utf8');
    const block = /var LibrarySounds = \[\]string\{([\s\S]*?)\n\}/.exec(go)![1];
    const goIds = [...block.matchAll(/"([a-z0-9]+)"/g)].map((m) => m[1]);
    expect([...goIds].sort()).toEqual(LIBRARY.map((x) => x.id).sort());
  });

  it('names and describes every sound and category in all five languages', () => {
    for (const [l, d] of Object.entries(dicts)) {
      for (const x of LIBRARY) {
        expect(d[nameKey(x.id)]?.trim(), `${l} ${x.id}`).toBeTruthy();
        expect(d[descKey(x.id)]?.trim(), `${l} ${x.id}`).toBeTruthy();
      }
      for (const c of [...EFFECT_CATEGORIES, ...MUSIC_CATEGORIES]) expect(d['soundlib.cat.' + c], `${l} ${c}`).toBeTruthy();
      // Descriptions are translated, not English copies.
      if (l !== 'en') expect(LIBRARY.filter((x) => d[descKey(x.id)] === (en as Record<string, string>)[descKey(x.id)])).toEqual([]);
    }
  });

  it('maps sources to ids and back (only known ids)', () => {
    expect(libraryId('library:applause')).toBe('applause');
    expect(librarySrc('lofi')).toBe('library:lofi');
    for (const bad of ['library:', 'library:siren', 'builtin:gong', '/media/abc', 'library:../x', 'LIBRARY:applause']) expect(libraryId(bad)).toBeNull();
    expect(libraryItem('calm')?.kind).toBe('music');
    expect(libraryItem('nope')).toBeUndefined();
  });

  it('formats lengths', () => {
    expect(formatSeconds(0.12)).toBe('0.1 s');
    expect(formatSeconds(3.6)).toBe('3.6 s');
    expect(formatSeconds(26.67)).toBe('27 s');
    expect(formatSeconds(65)).toBe('1:05');
  });

  it('searches by kind, category and translated words, ignoring case and accents', () => {
    const tr = (l: string) => (k: string) => dicts[l][k] ?? k;
    expect(searchLibrary({ kind: 'effect' }, tr('en')).length).toBe(LIBRARY.filter((x) => x.kind === 'effect').length);
    expect(searchLibrary({ kind: 'music', category: 'quiz' }, tr('en')).map((x) => x.id)).toEqual(['thinking', 'tension']);
    expect(searchLibrary({ kind: 'effect', text: 'DRUM roll' }, tr('en')).map((x) => x.id)).toContain('drumroll');
    // Translated names (Swedish "Åska" is thunder) and English search words both match.
    expect(searchLibrary({ kind: 'effect', text: 'åska' }, tr('sv')).map((x) => x.id)).toEqual(['thunder']);
    expect(searchLibrary({ kind: 'effect', text: 'aska' }, tr('sv')).map((x) => x.id)).toEqual(['thunder']);
    expect(searchLibrary({ kind: 'effect', text: 'thunder' }, tr('fi')).map((x) => x.id)).toEqual(['thunder']);
    expect(searchLibrary({ kind: 'music', text: 'pikseli' }, tr('fi')).map((x) => x.id)).toEqual(['chiptune']);
    expect(searchLibrary({ kind: 'music', text: 'thunder' }, tr('en'))).toEqual([]);
    expect(fold('Bækken Ø Ä')).toBe('baekken o a');
  });
});

// ---------- synthesis building blocks ----------

describe('dsp', () => {
  it('names notes, chords and step patterns', () => {
    expect(midi('A4')).toBe(69);
    expect(midi('C4')).toBe(60);
    expect(midi('F#3')).toBe(54);
    expect(midi('Bb2')).toBe(46);
    expect(midi('H2')).toBeNaN();
    expect(hz(69)).toBe(440);
    expect(freq('A5')).toBeCloseTo(880);
    expect(chord('Am7', 3)).toEqual([57, 60, 64, 67]);
    expect(chord('C')).toEqual([48, 52, 55]);
    expect(chord('F#m', 4)).toEqual([66, 69, 73]);
    expect(chord('Cxyz')).toEqual([]);
    expect(steps('C4 _ E4 . | G4')).toEqual([
      { step: 0, len: 2, value: 'C4' },
      { step: 2, len: 1, value: 'E4' },
      { step: 4, len: 1, value: 'G4' },
    ]);
    // A hold after a rest does not extend the earlier note.
    expect(steps('C4 . _ D4')).toEqual([
      { step: 0, len: 1, value: 'C4' },
      { step: 3, len: 1, value: 'D4' },
    ]);
    expect(stepCount('a . _ | b')).toBe(4);
    expect(stepTime(1, 0.5, 0.2)).toBeCloseTo(0.6);
    expect(stepTime(2, 0.5, 0.2)).toBe(1);
  });

  it('seeds noise so every device renders the same sound', () => {
    const a = noise(100, rng(7));
    const b = noise(100, rng(7));
    expect([...a]).toEqual([...b]);
    expect([...noise(100, rng(8))]).not.toEqual([...a]);
    for (const v of pink(1000, rng(1))) expect(Math.abs(v)).toBeLessThan(2);
  });

  it('builds envelopes that start and end at zero (no clicks)', () => {
    const e = adsr(8000, 0.2, 0, 0.1, 0.5, 0);
    expect(e[0]).toBe(0);
    expect(e[e.length - 1]).toBe(0);
    expect(Math.max(...e)).toBeCloseTo(1, 1);
    const p = perc(8000, 0.1, 0.001, 0.02);
    expect(p[0]).toBe(0);
    expect(p[p.length - 1]).toBe(0);
    const a = applyEnv(new Float32Array([1, 1, 1]), new Float32Array([0.5]));
    expect([...a]).toEqual([0.5, 0, 0]);
    const f = new Float32Array(100).fill(1);
    fadeEdges(f, 1000, 0.01, 0.01);
    expect(f[0]).toBe(0);
    expect(f[99]).toBe(0);
    expect(f[50]).toBe(1);
  });

  it('makes band-limited oscillators in range', () => {
    for (const w of ['sine', 'triangle', 'saw', 'square', 'pulse'] as const) {
      const o = osc(32000, 3200, w, (i) => 200 + i);
      expect(peak(o)).toBeLessThan(1.6);
      expect(peak(o)).toBeGreaterThan(0.5);
    }
  });

  it('filters: a low-pass removes highs, a high-pass removes lows', () => {
    const rate = 16000;
    const hi = osc(rate, rate, 'sine', 5000);
    const lo = osc(rate, rate, 'sine', 100);
    expect(peak(filter(hi.slice(), rate, 'low', 300).subarray(2000))).toBeLessThan(0.05);
    expect(peak(filter(lo.slice(), rate, 'high', 3000).subarray(2000))).toBeLessThan(0.05);
    expect(peak(filter(lo.slice(), rate, 'notch', 100, 0.7).subarray(4000))).toBeLessThan(0.2);
    expect(peak(filter(hi.slice(), rate, 'band', (i) => 5000 + (i % 2), 2).subarray(2000))).toBeGreaterThan(0.5);
  });

  it('measures loudness like a meter: 10 dB more is 10 dB louder; silence is very quiet', () => {
    const s = osc(RATE, RATE, 'sine', 1000);
    const l1 = loudness(s, RATE);
    const l2 = loudness(s.map((x) => x * 10 ** (10 / 20)), RATE);
    expect(l2 - l1).toBeCloseTo(10, 1);
    expect(loudness(new Float32Array(1000), RATE)).toBe(-120);
  });

  it('masters to the loudness target under the ceiling', () => {
    const t = new Track(1, RATE, false);
    t.mix(osc(RATE, RATE, 'saw', 220), 0, 0.01);
    master(t);
    expect(loudness(t.data, RATE)).toBeCloseTo(TARGET_DB, 0);
    const loud = new Track(0.5, RATE, false);
    loud.mix(noise(RATE / 2, rng(3)), 0, 40);
    master(loud, 6);
    expect(peak(loud.data)).toBeLessThanOrEqual(CEILING);
  });

  it('wraps notes around the end of a loop, and drops them past the end of a one-shot', () => {
    const loop = new Track(1, 10, true);
    loop.mix(new Float32Array([1, 2, 3]), 0.9);
    expect([...loop.data]).toEqual([2, 3, 0, 0, 0, 0, 0, 0, 0, 1]);
    loop.mix(new Float32Array([1]), -0.1);
    expect(loop.data[9]).toBe(2);
    const shot = new Track(1, 10, false);
    shot.mix(new Float32Array([1, 2, 3]), 0.9);
    shot.mix(new Float32Array([5, 6]), -0.1);
    expect([...shot.data]).toEqual([6, 0, 0, 0, 0, 0, 0, 0, 0, 1]);
    expect(shot.length).toBe(10);
  });

  it('crossfades the tail of continuous sound into the start of a loop', () => {
    const a = osc(1000, 1300, 'sine', 3.3);
    const out = seamless(a, 1000);
    expect(out.length).toBe(1000);
    expect(Math.abs(out[999] - out[0])).toBeLessThan(0.1);
  });

  it('voices ring and fade to silence', () => {
    const r = rng(1);
    const parts = [
      tone(RATE, { f: 220, dur: 0.2, wave: 'saw', voices: 3, cutoff: 800, env: 2, glide: 330, vib: 20, vibDelay: 0.05 }),
      modal(RATE, 440, [[1, 1, 0.3], [2.7, 0.3, 0.1], [40, 1, 0.1]], 0.5),
      pluck(RATE, 196, 0.5, r),
    ];
    for (const p of parts) {
      expect(peak(p)).toBeGreaterThan(0.05);
      expect(Math.abs(p[p.length - 1])).toBeLessThan(1e-3);
    }
  });

  it('reverb and echo add a tail; in loops it wraps to the start', () => {
    const shot = new Float32Array(RATE);
    shot[0] = 1;
    reverb(shot, RATE, 0.5);
    expect(peak(shot.subarray(RATE / 2))).toBeGreaterThan(0);
    const loop = new Float32Array(RATE);
    loop[RATE - 10] = 1;
    reverb(loop, RATE, 0.5, 0.7, 0.4, true);
    expect(peak(loop.subarray(0, RATE / 4))).toBeGreaterThan(0);
    const e = new Float32Array(1000);
    e[990] = 1;
    echo(e, 1000, 0.05, 0.5, 0.5, true);
    expect(e[40]).toBeCloseTo(0.5);
    const e2 = new Float32Array(100);
    e2[0] = 1;
    echo(e2, 1000, 0.01, 0.5, 0.5);
    expect(e2[10]).toBeCloseTo(0.5);
  });
});

// ---------- recipes ----------

describe('library recipes', () => {
  it('have a recipe for every item', () => {
    expect(missingRecipes()).toEqual([]);
    expect(renderLibrary('nope')).toBeNull();
  });

  // Rendered at a lower rate to keep the suite quick; the sound is the same
  // apart from the highest partials.
  const rate = 16000;
  for (const x of LIBRARY) {
    it(`renders ${x.id}: clean, at the target loudness${x.loop ? ', seamless' : ', no clicks'}`, () => {
      const t = renderLibrary(x.id, rate)!;
      const d = t.data;
      expect(t.loop).toBe(x.loop);
      expect(d.length).toBe(Math.round(x.seconds * rate));
      let finite = true;
      let steps = 0;
      for (let i = 0; i < d.length; i++) {
        if (!Number.isFinite(d[i])) finite = false;
        if (i) steps += Math.abs(d[i] - d[i - 1]);
      }
      expect(finite).toBe(true);
      expect(peak(d)).toBeLessThanOrEqual(CEILING + 1e-6);
      expect(peak(d)).toBeGreaterThan(0.1);
      // Short clicks and dense sounds lose a little to the peak limit.
      expect(Math.abs(loudness(d, rate) - (TARGET_DB + (x.trim ?? 0)))).toBeLessThan(2.5);
      if (x.loop) {
        // The end flows into the start like any two neighbouring samples.
        expect(Math.abs(d[d.length - 1] - d[0])).toBeLessThan(Math.max(0.05, (4 * steps) / d.length));
      } else {
        expect(Math.abs(d[0])).toBe(0);
        expect(Math.abs(d[d.length - 1])).toBe(0);
      }
    });
  }

  it('renders the same samples every time', () => {
    const a = renderLibrary('coin', rate)!.data;
    const b = renderLibrary('coin', rate)!.data;
    expect(a).toEqual(b);
  });

  it('answers render requests (the worker protocol)', () => {
    const r = handleRender({ n: 3, id: 'click' });
    expect(r.n).toBe(3);
    expect(r.rate).toBe(RATE);
    expect(r.loop).toBe(false);
    expect(r.data?.length).toBe(Math.round(0.12 * RATE));
    expect(handleRender({ n: 4, id: 'nope' })).toMatchObject({ n: 4, data: null, loop: false });
  });
});

// ---------- loading ----------

describe('loadLibrary', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    resetLoader();
  });

  it('renders in the page without workers, caches recent sounds and forgets old ones', async () => {
    const a = await loadLibrary('pop');
    expect(a?.data.length).toBe(Math.round(0.2 * RATE));
    expect(await loadLibrary('pop')).toBe(a);
    expect(await loadLibrary('nope')).toBeNull();
    const ids = LIBRARY.filter((x) => x.kind === 'effect' && x.seconds < 1).map((x) => x.id);
    expect(ids.length).toBeGreaterThan(CACHE_SIZE / 2);
    for (const id of [...ids, ...ids]) await loadLibrary(id);
    // Still answers (re-rendered when it fell out of the cache).
    expect((await loadLibrary('pop'))?.data.length).toBe(a?.data.length);
  });

  it('renders in a worker where there is one, and falls back when it fails', async () => {
    const posted: unknown[] = [];
    class FakeWorker {
      static fail = false;
      private ls: Record<string, ((e: unknown) => void)[]> = {};
      addEventListener(type: string, fn: (e: unknown) => void) {
        (this.ls[type] ??= []).push(fn);
      }
      postMessage(m: { n: number; id: string }) {
        posted.push(m);
        setTimeout(() => {
          if (FakeWorker.fail) for (const fn of this.ls.error ?? []) fn(new Event('error'));
          else for (const fn of this.ls.message ?? []) fn({ data: handleRender(m) });
        }, 0);
      }
      terminate() {}
    }
    vi.stubGlobal('Worker', FakeWorker);
    const r = await loadLibrary('ding');
    expect(posted).toHaveLength(1);
    expect(r?.data.length).toBe(Math.round(1.6 * RATE));
    expect(await loadLibrary('nope')).toBeNull();
    resetLoader();
    FakeWorker.fail = true;
    const f = await loadLibrary('click');
    expect(f?.data.length).toBe(Math.round(0.12 * RATE));
    // A worker that cannot even be created.
    resetLoader();
    vi.stubGlobal(
      'Worker',
      class {
        constructor() {
          throw new Error('blocked');
        }
      },
    );
    expect((await loadLibrary('pop'))?.loop).toBe(false);
  });
});
