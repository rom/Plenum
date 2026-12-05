// Recipes of the library's music loops: short original pieces written as
// step patterns (see steps() in dsp.ts) and played by small synthesised
// instruments. Every loop is a whole number of bars rendered on a
// circular buffer, so it repeats without a gap or a click.

import {
  chord,
  clap,
  echo,
  filter,
  fm,
  hat,
  hz,
  kick,
  midi,
  modal,
  noise,
  perc,
  applyEnv,
  pink,
  pluck,
  reverb,
  seamless,
  shaker,
  osc,
  snare,
  stepTime,
  steps,
  tom,
  tone,
  Track,
} from './dsp';
import { GLOCK, MARIMBA, type Recipe } from './effects';

/** Tempo of a loop: beats per minute and beats per bar. */
export interface Tempo {
  bpm: number;
  bars: number;
  beats: number;
}

/** Plays a pattern: every note or hit calls play(value, time, length in seconds). */
function seq(pattern: string, stepDur: number, play: (value: string, at: number, len: number) => void, offset = 0, swing = 0) {
  for (const s of steps(pattern)) play(s.value, offset + stepTime(s.step, stepDur, swing), s.len * stepDur);
}

/** Repeats a one-bar (or longer) pattern to fill the loop. */
function loopPattern(t: Track, pattern: string, stepDur: number, patternSteps: number, play: (value: string, at: number, len: number) => void, swing = 0) {
  const span = patternSteps * stepDur;
  const times = t.seconds / span;
  // A pattern must fill the loop a whole number of times, or it would overlap itself.
  if (Math.abs(times - Math.round(times)) > 1e-6 || times < 1 - 1e-6) throw new Error(`pattern of ${patternSteps} steps does not fit the loop`);
  for (let at = 0; at < t.seconds - 1e-6; at += span) seq(pattern, stepDur, play, at, swing);
}

/** Drum hits: "X" accent, "x" normal, "o" soft. */
const vel = (v: string) => (v === 'X' ? 1 : v === 'x' ? 0.75 : 0.45);

function drums(t: Track, kit: Record<string, Float32Array>, parts: Record<string, string>, stepDur: number, gains: Record<string, number>, swing = 0) {
  for (const [name, pattern] of Object.entries(parts)) {
    const count = pattern.replace(/\s|\|/g, '').length;
    loopPattern(t, pattern.replace(/\s|\|/g, '').split('').join(' '), stepDur, count, (v, at) => t.mix(kit[name], at, vel(v) * (gains[name] ?? 1)), swing);
  }
}

// ---------- instruments ----------

const pad = (rate: number, f: number, dur: number, bright = 1200) =>
  tone(rate, { f, dur, wave: 'saw', voices: 3, detune: 11, a: 0.9, d: 1, s: 0.85, r: 1.4, cutoff: bright, q: 0.6 });
const strings = (rate: number, f: number, dur: number) =>
  tone(rate, { f, dur, wave: 'saw', voices: 3, detune: 9, a: 0.18, d: 0.5, s: 0.9, r: 0.35, cutoff: 2200, vib: 12, vibDelay: 0.25 });
const epiano = (rate: number, f: number, dur: number) => {
  const a = fm(rate, f, dur, 1, 1.4, 0.35, 0.003, 1.2, 0.3, 0.35);
  const b = fm(rate, f * 2, dur, 7, 0.6, 0.05, 0.002, 0.3, 0, 0.2);
  for (let i = 0; i < b.length; i++) a[i] += b[i] * 0.12;
  return a;
};
const synthBass = (rate: number, f: number, dur: number) => {
  const s = tone(rate, { f, dur, wave: 'saw', a: 0.004, d: 0.2, s: 0.55, r: 0.05, cutoff: 320, env: 3, envDecay: 0.09, q: 1.3 });
  const sub = tone(rate, { f, dur, wave: 'sine', a: 0.004, s: 1, r: 0.05 });
  for (let i = 0; i < s.length; i++) s[i] = s[i] * 0.9 + sub[i] * 0.3;
  return s;
};
const lead = (rate: number, f: number, dur: number) => tone(rate, { f, dur, wave: 'pulse', a: 0.006, d: 0.25, s: 0.5, r: 0.12, cutoff: 2600, env: 1.2, envDecay: 0.15, vib: 10, vibDelay: 0.2 });
const chip = (rate: number, f: number, dur: number, wave: 'square' | 'pulse' | 'triangle' = 'square') => tone(rate, { f, dur: dur * 0.9, wave, a: 0.002, d: 0.08, s: 0.75, r: 0.015 });
const brassPad = (rate: number, f: number, dur: number) =>
  tone(rate, { f, dur, wave: 'saw', voices: 3, detune: 7, a: 0.25, d: 0.4, s: 0.85, r: 0.5, cutoff: 900, env: 0.8, envDecay: 0.6, vib: 8, vibDelay: 0.4 });
const fiddle = (rate: number, f: number, dur: number) => {
  const s = tone(rate, { f, dur, wave: 'saw', voices: 2, detune: 4, a: 0.05, d: 0.2, s: 0.85, r: 0.1, cutoff: 3400, vib: 18, vibRate: 5.6, vibDelay: 0.12 });
  const body = filter(s.slice(), rate, 'band', 1400, 2.5);
  for (let i = 0; i < s.length; i++) s[i] = s[i] * 0.6 + body[i] * 0.8;
  return s;
};
const sleigh = (rate: number, rand: () => number) => {
  const len = 0.18;
  const parts: [number, number, number][] = [];
  for (let i = 0; i < 10; i++) parts.push([1 + rand() * 1.5, 0.5 + rand() * 0.5, 0.03 + rand() * 0.04]);
  const m = modal(rate, 4200, parts, len, 0.001, rand);
  const nz = applyEnv(filter(noise(m.length, rand), rate, 'high', 7000), perc(rate, len, 0.002, 0.03));
  for (let i = 0; i < m.length; i++) m[i] = m[i] * 0.4 + nz[i] * 0.6;
  return m;
};

/** Plays chords from a pattern of chord names (one token per step). */
function chords(t: Track, pattern: string, stepDur: number, octave: number, voice: (f: number, dur: number) => Float32Array, gain: number, swing = 0) {
  loopPattern(
    t,
    pattern,
    stepDur,
    pattern.split(/\s+/).filter((x) => x && x !== '|').length,
    (name, at, len) => {
      for (const m of chord(name, octave)) t.mix(voice(hz(m), len), at, gain);
    },
    swing,
  );
}

/** Plays notes from a pattern of note names. */
function melody(t: Track, pattern: string, stepDur: number, voice: (f: number, dur: number) => Float32Array, gain: number, swing = 0, transpose = 0) {
  loopPattern(t, pattern, stepDur, pattern.split(/\s+/).filter((x) => x && x !== '|').length, (name, at, len) => t.mix(voice(hz(midi(name) + transpose), len), at, gain), swing);
}

/** The music recipes, keyed by library id; tempo comes from the index. */
export function musicRecipes(tempo: (id: string) => Tempo): Record<string, Recipe> {
  const beat = (id: string) => 60 / tempo(id).bpm;
  return {
    calm(t, r) {
      const b = beat('calm');
      chords(t, 'Cmaj7 _ _ _ _ _ _ _ Am7 _ _ _ _ _ _ _ Fmaj7 _ _ _ _ _ _ _ G6 _ _ _ _ _ _ _', b, 3, (f, d) => pad(t.rate, f, d, 1000), 0.18);
      chords(t, 'C _ _ _ _ _ _ _ A _ _ _ _ _ _ _ F _ _ _ _ _ _ _ G _ _ _ _ _ _ _', b, 2, (f, d) => tone(t.rate, { f, dur: d, wave: 'sine', a: 0.6, s: 1, r: 1 }), 0.15);
      melody(t, 'E5 . G5 . . . D5 . | C5 . . . E5 . . . | A5 . G5 . E5 . . . | D5 . . . . . B4 .', b, (f, d) => modal(t.rate, f, GLOCK, d + 1.2, 0.002, r), 0.16);
      echo(t.data, t.rate, b * 1.5, 0.4, 0.35, true);
      reverb(t.data, t.rate, 0.4, 0.85, 0.5, true);
    },
    sunny(t, r) {
      const s = beat('sunny') / 4;
      const kit = { k: kick(t.rate, r), s: clap(t.rate, r), h: hat(t.rate, r, 0.03), o: hat(t.rate, r, 0.15) };
      drums(t, kit, { k: 'X...x.....X.x...', s: '....X.......X...', h: 'x.o.x.o.x.o.x.o.', o: '..............x.' }, s, { k: 0.55, s: 0.6, h: 0.25, o: 0.2 });
      const roots = ['C2', 'G2', 'A2', 'F2'];
      roots.forEach((root, bar) => {
        for (const bb of [0, 1]) seq('x . x . x . x x . x . x x . x .', s, (_v, at, len) => t.mix(synthBass(t.rate, hz(midi(root)), len * 0.9), at, 0.25), (bar + bb * 4) * 16 * s);
      });
      chords(t, '. . C . . . C . . . G . . . G . | . . Am . . . Am . . . F . . . F .', s, 4, (f, d) => epiano(t.rate, f, d * 1.5), 0.14);
      melody(t, 'E5 . G5 . A5 . G5 . E5 . D5 . C5 . . . | D5 . . . B4 . D5 . G5 . . . . . . . | C5 . E5 . A5 . . . G5 . E5 . C5 . . . | A4 . C5 . D5 . . . C5 . . . . . . .', s, (f, d) => lead(t.rate, f, d), 0.2);
      reverb(t.data, t.rate, 0.18, 0.6, 0.5, true);
    },
    thinking(t, r) {
      const s = beat('thinking') / 2;
      const kit = { t: modal(t.rate, 2100, [[1, 1, 0.02], [2.7, 0.4, 0.01]], 0.1, 0.0008), tk: modal(t.rate, 1500, [[1, 1, 0.02], [2.7, 0.4, 0.01]], 0.1, 0.0008), k: tom(t.rate, r, 55, 0.25) };
      drums(t, kit, { t: 'x.x.x.x.', tk: '.o.o.o.o', k: 'x...x...' }, s, { t: 0.35, tk: 0.3, k: 0.25 });
      melody(t, 'A3 E4 C4 E4 A3 E4 C4 E4 | F3 C4 A3 C4 F3 C4 A3 C4 | D3 A3 F3 A3 D3 A3 F3 A3 | E3 B3 G#3 B3 E3 B3 G#3 E4', s, (f, d) => pluck(t.rate, f, d * 2.2, r, 0.55, 0.993), 0.3);
      melody(t, 'A2 _ _ _ _ _ _ _ F2 _ _ _ _ _ _ _ D2 _ _ _ _ _ _ _ E2 _ _ _ _ _ _ _', s, (f, d) => synthBass(t.rate, f, d * 0.95), 0.16);
      melody(t, '. . . . . . . . | . . . . C6 _ B5 _ | . . . . . . . . | . . . . E5 _ _ _', s, (f, d) => strings(t.rate, f, d), 0.08);
      reverb(t.data, t.rate, 0.25, 0.7, 0.4, true);
    },
    lounge(t, r) {
      const b = beat('lounge');
      const s = b / 2;
      const sw = 0.33;
      const kit = { ride: hat(t.rate, r, 0.22), brush: shaker(t.rate, r, 0.03, 0.08, 2500), k: kick(t.rate, r, 0.5, 0.2) };
      drums(t, kit, { ride: 'x.xox.xo', brush: '..x...x.', k: 'o.......' }, s, { ride: 0.18, brush: 0.4, k: 0.5 }, sw);
      melody(
        t,
        'D2 F2 A2 C3 | G2 B2 D3 F2 | C2 E2 G2 B2 | A2 C#3 E3 G2 | D2 A2 F2 D2 | G2 D2 B2 G2 | C2 G2 E2 C2 | A2 E2 C#3 A2',
        b,
        (f, d) => filter(pluck(t.rate, f, d * 1.1, r, 0.8, 0.996), t.rate, 'low', 900),
        0.55,
      );
      chords(t, 'Dm7 . . Dm7 _ . . . | G7 . . G7 _ . . . | Cmaj7 . . Cmaj7 _ . . . | A7 . . A7 _ . . .', s, 3, (f, d) => epiano(t.rate, f, d * 1.2), 0.13, sw);
      melody(t, '. . . . . . . . | . . . . . . . . | E5 _ D5 C5 B4 _ G4 _ | A4 _ . . . . . . | F5 _ E5 D5 C5 _ A4 _ | B4 _ . . G4 . . . | E5 _ _ _ D5 C5 . . | . . . . . . . .', s, (f, d) => fm(t.rate, f, d, 1, 0.9, 0.2, 0.01, 0.6, 0.5, 0.2), 0.12, sw);
      reverb(t.data, t.rate, 0.25, 0.6, 0.5, true);
    },
    energetic(t, r) {
      const s = beat('energetic') / 4;
      const kit = { k: kick(t.rate, r, 1.2, 0.15), c: clap(t.rate, r), o: hat(t.rate, r, 0.12), h: hat(t.rate, r, 0.025) };
      drums(t, kit, { k: 'X...X...X...X...', c: '....X.......X...', o: '..x...x...x...x.', h: 'x.x.x.x.x.x.x.x.' }, s, { k: 0.45, c: 0.55, o: 0.22, h: 0.12 });
      ['E2', 'C2', 'G2', 'D2'].forEach((root, bar) => {
        for (const bb of [0, 1]) seq('. . x . . . x . . . x . . . x .', s, (_v, at, len) => t.mix(synthBass(t.rate, hz(midi(root)), len * 1.8), at, 0.2), (bar + bb * 4) * 16 * s);
      });
      chords(t, '. . Em . . . Em . . . Em . . Em . . | . . C . . . C . . . C . . C . . | . . G . . . G . . . G . . G . . | . . D . . . D . . . D . . D . .', s, 4, (f, d) => tone(t.rate, { f, dur: d * 1.5, wave: 'saw', voices: 5, detune: 16, a: 0.005, d: 0.2, s: 0.4, r: 0.15, cutoff: 3200, env: 1, envDecay: 0.1 }), 0.12);
      melody(t, 'E5 G5 B5 E6 B5 G5 E5 G5 B5 E6 B5 G5 E5 G5 B5 G5 | C5 E5 G5 C6 G5 E5 C5 E5 G5 C6 G5 E5 C5 E5 G5 E5 | D5 G5 B5 D6 B5 G5 D5 G5 B5 D6 B5 G5 D5 G5 B5 G5 | D5 F#5 A5 D6 A5 F#5 D5 F#5 A5 D6 A5 F#5 D5 F#5 A5 F#5', s, (f, d) => tone(t.rate, { f, dur: d * 0.8, wave: 'square', a: 0.003, d: 0.08, s: 0.3, r: 0.05, cutoff: 3000 }), 0.09);
      echo(t.data, t.rate, s * 3, 0.3, 0.2, true);
      reverb(t.data, t.rate, 0.12, 0.5, 0.5, true);
    },
    cinematic(t, r) {
      const s = beat('cinematic') / 2;
      const kit = { lo: tom(t.rate, r, 62, 0.35), mid: tom(t.rate, r, 92, 0.25), hi: tom(t.rate, r, 123, 0.16) };
      drums(t, kit, { lo: 'X.....x.X.......', mid: '....x.......x.x.', hi: '..........o....o' }, s, { lo: 0.4, mid: 0.4, hi: 0.35 });
      chords(t, 'Dm _ _ _ _ _ _ _ Bb _ _ _ _ _ _ _ F _ _ _ _ _ _ _ C _ _ _ _ _ _ _', s, 3, (f, d) => brassPad(t.rate, f, d), 0.14);
      melody(
        t,
        'D3 D3 A3 D3 D3 A3 D3 F3 | D3 D3 A3 D3 D3 A3 D3 F3 | Bb2 Bb2 F3 Bb2 Bb2 F3 Bb2 D3 | Bb2 Bb2 F3 Bb2 Bb2 F3 Bb2 D3 | F2 F2 C3 F2 F2 C3 F2 A2 | F2 F2 C3 F2 F2 C3 F2 A2 | C3 C3 G3 C3 C3 G3 C3 E3 | C3 C3 G3 C3 C3 G3 C3 E3',
        s,
        (f, d) => tone(t.rate, { f, dur: d * 0.6, wave: 'saw', voices: 3, detune: 8, a: 0.008, d: 0.1, s: 0.6, r: 0.08, cutoff: 1800 }),
        0.13,
      );
      melody(t, 'A4 _ _ _ _ _ _ _ | D5 _ _ _ C5 _ _ _ | Bb4 _ _ _ _ _ _ _ | F4 _ _ _ G4 _ A4 _ | A4 _ _ _ _ _ _ _ | C5 _ _ _ A4 _ _ _ | G4 _ _ _ _ _ _ _ | E4 _ _ _ _ _ _ _', s, (f, d) => strings(t.rate, f, d), 0.14);
      reverb(t.data, t.rate, 0.4, 0.9, 0.5, true);
    },
    coffeebreak(t, r) {
      // A light bossa for a coffee break: electric piano on the off-beats,
      // a walking bass, a shaker and a rim click.
      const s = beat('coffeebreak') / 2;
      const kit = { k: filter(kick(t.rate, r, 0.5, 0.2), t.rate, 'low', 1200), c: filter(clap(t.rate, r), t.rate, 'band', 2500), h: shaker(t.rate, r) };
      drums(t, kit, { k: 'x..x x..x', c: '..x. .x..', h: 'xoxo xoxo' }, s, { k: 0.4, c: 0.15, h: 0.18 });
      const ep = (f: number, d: number) => filter(epiano(t.rate, f, d), t.rate, 'low', 2600);
      chords(t, '. Dm9 _ . Dm9 _ . . | . G7 _ . G7 _ . . | . Cmaj7 _ . Cmaj7 _ . . | . A7 _ . Am7 _ . .', s, 3, ep, 0.13);
      melody(t, 'D2 _ . A2 D2 _ . A2 | G2 _ . D3 G2 _ . D3 | C2 _ . G2 C2 _ . G2 | A2 _ . E2 A2 _ . E2', s, (f, d) => tone(t.rate, { f, dur: d, wave: 'triangle', a: 0.01, d: 0.25, s: 0.5, r: 0.06, cutoff: 700 }), 0.22);
      melody(t, 'A4 _ _ _ F4 _ E4 _ | D4 _ _ _ . . B3 _ | C4 _ E4 _ G4 _ B4 _ | A4 _ _ _ _ _ . .', s, (f, d) => fm(t.rate, f, d, 1, 0.9, 0.25, 0.01, 0.5, 0.45, 0.25), 0.07);
      reverb(t.data, t.rate, 0.2, 0.6, 0.5, true);
    },
    meditation(t, r) {
      // A slow drone and soft bowls for a quiet break or a breathing exercise.
      const b = beat('meditation');
      chords(t, 'D5 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ A5 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _', b, 2, (f, d) => pad(t.rate, f, d, 700), 0.16);
      chords(t, 'Dsus2 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ Asus4 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _', b, 3, (f, d) => pad(t.rate, f, d, 1100), 0.08);
      melody(t, 'D5 . . . . . . . . . . . . . . . A4 . . . . . . . E5 . . . . . . .', b, (f, d) => modal(t.rate, f, [[1, 1, 3], [2.71, 0.35, 1.8], [5.1, 0.1, 1]], d + 4, 0.004, r), 0.16);
      reverb(t.data, t.rate, 0.45, 0.9, 0.5, true);
    },
    lofi(t, r) {
      const s = beat('lofi') / 4;
      const sw = 0.2;
      const kit = { k: filter(kick(t.rate, r, 0.7, 0.18), t.rate, 'low', 1500), s: filter(snare(t.rate, r, 0.12, 0.6), t.rate, 'low', 3500), h: filter(hat(t.rate, r, 0.03), t.rate, 'low', 8000) };
      drums(t, kit, { k: 'X.......x.X.....', s: '....X.......X...', h: 'x.o.x.oox.o.x.o.' }, s, { k: 0.4, s: 0.5, h: 0.15 }, sw);
      const wob = (f: number, d: number) => {
        const e = epiano(t.rate, f * (1 + (r() - 0.5) * 0.004), d);
        return filter(e, t.rate, 'low', 2200);
      };
      chords(t, 'Fmaj7 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ | Em7 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ | Dm7 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ | Cmaj7 _ _ _ _ _ _ _ _ _ _ Cmaj7 _ _ _ _', s, 3, wob, 0.18, sw);
      melody(t, 'F2 _ _ _ _ _ . F2 _ _ . . C3 _ . . | E2 _ _ _ _ _ . E2 _ _ . . B2 _ . . | D2 _ _ _ _ _ . D2 _ _ . . A2 _ . . | C2 _ _ _ _ _ . C2 _ _ . . G2 _ E2 _', s, (f, d) => tone(t.rate, { f, dur: d, wave: 'triangle', a: 0.01, d: 0.3, s: 0.6, r: 0.08, cutoff: 600 }), 0.2, sw);
      melody(t, '. . . . A4 _ . G4 . . E4 _ _ _ . . | . . . . . . . . . . . . . . . . | . . . . F4 _ . E4 . . C4 _ D4 _ . . | . . . . . . . . . . . . . . . .', s, (f, d) => fm(t.rate, f, d, 2, 0.8, 0.3, 0.01, 0.5, 0.4, 0.3), 0.08, sw);
      // Vinyl: a quiet hiss and dust crackle.
      const N = t.length;
      t.mix(filter(seamless(pink(N + Math.round(t.rate * 0.5), r), N), t.rate, 'band', 3000, 0.4, 2), 0, 0.012);
      for (let i = 0; i < t.seconds * 7; i++) t.mix(applyEnv(noise(40, r), perc(t.rate, 40 / t.rate, 0.0002, 0.0004)), r() * t.seconds, 0.03 + r() * 0.06);
      filter(t.data, t.rate, 'low', 6000, 0.7, 2);
      reverb(t.data, t.rate, 0.2, 0.6, 0.6, true);
    },
    festive(t, r) {
      const s = beat('festive') / 2;
      const kit = { j: sleigh(t.rate, r), k: kick(t.rate, r, 0.6, 0.2), s: snare(t.rate, r, 0.1, 1.1) };
      drums(t, kit, { j: 'xoxoXoxo', k: 'x...x...', s: '..x...x.' }, s, { j: 0.3, k: 0.3, s: 0.25 });
      chords(t, 'G _ _ _ _ _ _ _ | C _ _ _ _ _ _ _ | D _ _ _ _ _ _ _ | G _ _ _ Em _ _ _ | C _ _ _ _ _ _ _ | G _ _ _ _ _ _ _ | Am _ _ _ D _ _ _ | G _ _ _ _ _ _ _', s, 3, (f, d) => strings(t.rate, f, d), 0.06);
      melody(t, 'G2 . D3 . G2 . D3 . | C3 . G2 . C3 . G2 . | D3 . A2 . D3 . A2 . | G2 . D3 . E2 . B2 . | C3 . G2 . C3 . G2 . | G2 . D3 . G2 . D3 . | A2 . E3 . D3 . A2 . | G2 . D3 . G2 . . .', s, (f, d) => pluck(t.rate, f, d * 1.6, r, 0.6, 0.995), 0.45);
      melody(t, 'B5 . D6 . B5 A5 G5 . | E5 . G5 . E5 . C5 . | A5 . F#5 . A5 B5 A5 . | G5 . . . E5 . . . | E5 . G5 . C6 . B5 A5 | B5 . G5 . D5 . . . | C5 . E5 . A5 . F#5 . | G5 _ _ _ . . . .', s, (f, d) => modal(t.rate, f, GLOCK, d + 0.8, 0.001, r), 0.2);
      reverb(t.data, t.rate, 0.3, 0.75, 0.3, true);
    },
    chiptune(t, r) {
      const s = beat('chiptune') / 4;
      const kit = { k: filter(kick(t.rate, r, 1, 0.12), t.rate, 'low', 3000), n: applyEnv(noise(Math.round(t.rate * 0.08), r), perc(t.rate, 0.08, 0.001, 0.025)), h: applyEnv(filter(noise(Math.round(t.rate * 0.03), r), t.rate, 'high', 8000), perc(t.rate, 0.03, 0.0005, 0.008)) };
      drums(t, kit, { k: 'x.....x.x.......', n: '....x.......x...', h: 'x.x.x.x.x.x.x.x.' }, s, { k: 0.45, n: 0.4, h: 0.15 });
      ['A', 'F', 'C', 'G'].forEach((root, bar) => {
        const notes = chord(root + (root === 'A' ? 'm' : ''), 4);
        for (const bb of [0, 1]) for (let i = 0; i < 16; i++) t.mix(chip(t.rate, hz(notes[i % 3]), s, 'pulse'), (bar + bb * 4) * 16 * s + i * s, 0.1);
      });
      melody(t, 'A2 . A3 . A2 . A3 . A2 . A3 . G2 . G3 . | F2 . F3 . F2 . F3 . F2 . F3 . E2 . E3 . | C3 . C4 . C3 . C4 . C3 . C4 . B2 . B3 . | G2 . G3 . G2 . G3 . G2 . G3 . G#2 . G#3 .', s, (f, d) => chip(t.rate, f, d, 'triangle'), 0.3);
      melody(t, 'A5 _ E5 _ A5 . C6 _ B5 _ A5 _ E5 _ . . | F5 _ . A5 . C6 A5 _ G5 _ F5 _ E5 _ . . | E5 _ G5 _ C6 _ E6 _ D6 _ C6 _ G5 _ . . | B5 _ . D6 . B5 G5 _ D5 _ _ _ . . . .', s, (f, d) => chip(t.rate, f, d, 'square'), 0.13);
    },
    folk(t, r) {
      const s = beat('folk') / 2;
      // A polska-like dance in 3/4 in D dorian over a drone.
      const kit = { d: tom(t.rate, r, 70, 0.3), f: shaker(t.rate, r, 0.004, 0.04, 3000) };
      drums(t, kit, { d: 'X...x.', f: '..o.o.' }, s, { d: 0.3, f: 0.25 });
      const N = t.length;
      const F = Math.round(t.rate * 0.5);
      for (const f of ['D3', 'A3']) {
        // A continuous drone: its end fades into its start.
        const dr = osc(t.rate, N + F, 'saw', hz(midi(f)));
        const dr2 = osc(t.rate, N + F, 'saw', hz(midi(f)) * 1.003, 0.3);
        for (let i = 0; i < dr.length; i++) dr[i] += dr2[i];
        t.mix(filter(seamless(dr, N), t.rate, 'low', 900, 0.707, 2), 0, 0.035);
      }
      melody(t, 'D3 A3 D4 A3 F4 A3 | C3 G3 C4 G3 E4 G3 | D3 A3 D4 A3 F4 A3 | A2 E3 A3 E3 C#4 E3', s, (f, d) => pluck(t.rate, f, d * 3, r, 0.35, 0.997), 0.22);
      melody(t, 'D5 _ E5 F5 E5 D5 | C5 _ D5 E5 _ G5 | F5 E5 D5 _ A4 _ | B4 C5 D5 _ C#5 _ | D5 _ A5 G5 F5 E5 | F5 G5 E5 _ C5 _ | D5 E5 F5 E5 D5 C5 | D5 _ _ _ A4 _', s, (f, d) => fiddle(t.rate, f, d), 0.17);
      reverb(t.data, t.rate, 0.28, 0.7, 0.4, true);
    },
    playful(t, r) {
      const s = beat('playful') / 2;
      const kit = { c: clap(t.rate, r), sh: shaker(t.rate, r), k: kick(t.rate, r, 0.7, 0.18) };
      drums(t, kit, { k: 'x...x...', c: '..x...x.', sh: 'oxoxoxox' }, s, { k: 0.35, c: 0.3, sh: 0.18 });
      melody(t, 'F2 . C3 . F2 . C3 . | Bb2 . F2 . Bb2 . F2 . | C3 . G2 . C3 . G2 . | F2 . C3 . F2 A2 C3 .', s, (f, d) => pluck(t.rate, f, d * 1.4, r, 0.55, 0.99), 0.5);
      melody(t, 'A4 C5 . A4 F4 . G4 A4 | Bb4 . D5 . C5 . A4 . | G4 . E4 . C5 . Bb4 A4 | G4 . . . . . . . | A4 C5 . A4 F4 . G4 A4 | Bb4 . D5 . F5 . D5 . | C5 . Bb4 . G4 . E4 . | F4 . . . . . . .', s, (f, d) => modal(t.rate, f, MARIMBA, d + 0.6, 0.001, r), 0.35);
      chords(t, '. F . F . F . F | . Bb . Bb . Bb . Bb | . C . C . C . C | . F . F . F . F', s, 4, (f, d) => pluck(t.rate, f, d * 1.3, r, 0.65, 0.985), 0.12);
      reverb(t.data, t.rate, 0.18, 0.5, 0.5, true);
    },
    focus(t, r) {
      const s = beat('focus') / 4;
      const kit = { h: hat(t.rate, r, 0.02), k: filter(kick(t.rate, r, 0.5, 0.22), t.rate, 'low', 900) };
      drums(t, kit, { h: '..o...o...o...o.', k: 'x.......x.......' }, s, { h: 0.1, k: 0.25 });
      chords(t, 'Em _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ | Em _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ | Cmaj7 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ | D _ _ _ _ _ _ _ _ _ _ _ _ _ _ _', s, 3, (f, d) => pad(t.rate, f, d, 800), 0.13);
      melody(
        t,
        'E4 B4 G4 B4 D5 B4 G4 B4 E4 B4 G4 B4 D5 B4 G4 B4 | E4 B4 G4 B4 F#5 B4 G4 B4 E4 B4 G4 B4 D5 B4 G4 B4 | C4 G4 E4 G4 B4 G4 E4 G4 C4 G4 E4 G4 B4 G4 E4 G4 | D4 A4 F#4 A4 C#5 A4 F#4 A4 D4 A4 F#4 A4 E5 A4 F#4 A4',
        s,
        (f, d) => tone(t.rate, { f, dur: d, wave: 'triangle', a: 0.004, d: 0.18, s: 0.2, r: 0.2, cutoff: 2200 }),
        0.14,
      );
      echo(t.data, t.rate, s * 3, 0.35, 0.25, true);
      reverb(t.data, t.rate, 0.3, 0.8, 0.5, true);
    },
    tension(t, r) {
      const s = beat('tension') / 4;
      const kit = { k: kick(t.rate, r, 0.9, 0.2), h: hat(t.rate, r, 0.025), tk: modal(t.rate, 1800, [[1, 1, 0.02], [2.7, 0.4, 0.01]], 0.08, 0.0008) };
      drums(t, kit, { k: 'X.......X.......', h: 'xoxoxoxoxoxoxoxo', tk: 'x...x...x...x...' }, s, { k: 0.45, h: 0.1, tk: 0.25 });
      melody(t, 'C2 C2 C3 C2 C2 C2 C3 C2 C2 C2 C3 C2 C2 C2 C3 C2 | Db2 Db2 Db3 Db2 Db2 Db2 Db3 Db2 Db2 Db2 Db3 Db2 Db2 Db2 Db3 Db2', s, (f, d) => synthBass(t.rate, f, d * 0.7), 0.15);
      melody(t, 'G4 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ | Ab4 _ _ _ _ _ _ _ _ _ _ _ G4 _ _ _', s, (f, d) => {
        const st = strings(t.rate, f, d);
        for (let i = 0; i < st.length; i++) st[i] *= 0.6 + 0.4 * Math.sin((2 * Math.PI * 8 * i) / t.rate);
        return st;
      }, 0.16);
      melody(t, 'C5 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ | Db5 _ _ _ _ _ _ _ B4 _ _ _ _ _ _ _', s, (f, d) => strings(t.rate, f, d), 0.06);
      reverb(t.data, t.rate, 0.22, 0.7, 0.5, true);
    },
  };
}
