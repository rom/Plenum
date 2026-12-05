// Recipes of the library's sound effects. Each recipe writes into a Track
// of the length given in the index (index.ts); mastering (loudness and
// peaks) happens afterwards in render.ts. Every sound here is original:
// synthesised from oscillators and seeded noise, nothing is sampled.

import {
  adsr,
  applyEnv,
  clap,
  echo,
  filter,
  fm,
  freq,
  hz,
  kick,
  modal,
  noise,
  osc,
  perc,
  pink,
  pluck,
  reverb,
  seamless,
  snare,
  tom,
  tone,
  Track,
  type Partial,
} from './dsp';

export type Recipe = (t: Track, rand: () => number) => void;

const n = (t: Track, s: number) => Math.max(1, Math.round(s * t.rate));

/** A smooth bell-shaped swell (0–1–0) over a buffer: attack share, then fall. */
function swell(len: number, rise: number): Float32Array {
  const e = new Float32Array(len);
  const r = Math.max(1, Math.round(len * rise));
  for (let i = 0; i < len; i++) e[i] = i < r ? Math.sin(((i / r) * Math.PI) / 2) ** 2 : Math.cos((((i - r) / Math.max(1, len - r)) * Math.PI) / 2) ** 2;
  return e;
}

/** Tubular chime partials (free-free bar modes). */
const TUBE: Partial[] = [
  [1, 1, 1.6],
  [2.76, 0.45, 0.7],
  [5.4, 0.2, 0.35],
  [8.93, 0.08, 0.18],
];
/** Glockenspiel-like partials. */
export const GLOCK: Partial[] = [
  [1, 1, 0.8],
  [2.76, 0.3, 0.25],
  [5.4, 0.12, 0.1],
];
/** Marimba-like partials (tuned bars). */
export const MARIMBA: Partial[] = [
  [1, 1, 0.3],
  [3.93, 0.28, 0.07],
  [9.2, 0.06, 0.025],
];

/** A hand clap with a random colour (applause). */
function crowdClap(t: Track, rand: () => number, at: number, amp: number) {
  const len = n(t, 0.07);
  const c = filter(noise(len, rand), t.rate, 'band', 900 + rand() * 1800, 0.9 + rand() * 0.8);
  t.mix(applyEnv(c, perc(t.rate, 0.07, 0.0008, 0.008 + rand() * 0.012)), at, amp);
}

/** Many people clapping: density and level follow env(time 0–1). */
function applause(t: Track, rand: () => number, people: number, env: (x: number) => number) {
  const dur = t.seconds;
  for (let p = 0; p < people; p++) {
    const rateHz = 3.2 + rand() * 2.6;
    const loud = 0.4 + rand() * 0.6;
    for (let at = rand() * 0.3; at < dur - 0.08; at += (1 / rateHz) * (0.85 + rand() * 0.3)) {
      const e = env(at / dur);
      if (e > 0.02 && rand() < 0.97) crowdClap(t, rand, at, e * loud);
    }
  }
  // The room: a wash of the same clapping.
  const bed = filter(pink(t.length, rand), t.rate, 'band', 1800, 0.5);
  for (let i = 0; i < bed.length; i++) bed[i] *= env(i / bed.length) * 0.6;
  t.mix(bed, 0);
}

/** A crowd voice shouting "yeah": a gliding buzz through vowel formants. */
function voice(t: Track, rand: () => number, at: number, len: number, f0: number, amp: number) {
  const v = tone(t.rate, { f: f0, dur: len, wave: 'saw', a: 0.12, d: 0.4, s: 0.8, r: 0.35, glide: f0 * (1.25 + rand() * 0.3), glideTime: len * 0.4, vib: 30 + rand() * 30, vibRate: 5 + rand() * 2 });
  const a1 = filter(v.slice(), t.rate, 'band', 750 + rand() * 120, 4);
  const a2 = filter(v.slice(), t.rate, 'band', 1150 + rand() * 200, 5);
  const a3 = filter(v, t.rate, 'band', 2600, 6);
  for (let i = 0; i < a1.length; i++) a1[i] += a2[i] * 0.7 + a3[i] * 0.25;
  t.mix(a1, at, amp);
}

/** A woodblock-like knock (ticks and tocks). */
function knock(t: Track, rand: () => number, f: number, at: number, amp: number) {
  t.mix(modal(t.rate, f, [[1, 1, 0.025], [2.7, 0.45, 0.012], [4.9, 0.2, 0.006]], 0.12, 0.0008), at, amp);
  t.mix(applyEnv(filter(noise(n(t, 0.01), rand), t.rate, 'high', 3000), perc(t.rate, 0.01, 0.0004, 0.002)), at, amp * 0.3);
}

/** A short beep with soft edges. */
function beep(t: Track, f: number, at: number, len: number, amp: number, wave: 'sine' | 'square' | 'triangle' = 'sine') {
  t.mix(tone(t.rate, { f, dur: len, wave, a: 0.004, d: 0.1, s: 0.9, r: 0.02, cutoff: wave === 'square' ? 4000 : undefined }), at, amp);
}

/** A brass voice. */
function brass(rate: number, f: number, dur: number): Float32Array {
  return tone(rate, { f, dur, wave: 'saw', voices: 3, detune: 6, a: 0.035, d: 0.3, s: 0.75, r: 0.18, cutoff: 650, env: 2.6, envDecay: 0.35, q: 1.1, vib: 12, vibDelay: 0.3 });
}

/** A metallic crash: dense inharmonic partials and bright noise. */
function crash(t: Track, rand: () => number, at: number, len: number, amp: number) {
  const parts: Partial[] = [];
  for (let i = 0; i < 40; i++) parts.push([1 + rand() * 30, 0.15 + rand() * 0.2, 0.2 + rand() * len * 0.3]);
  const m = modal(t.rate, 320, parts, len, 0.001, rand);
  const nz = filter(noise(n(t, len), rand), t.rate, 'high', 4500, 0.6);
  applyEnv(nz, perc(t.rate, len, 0.001, len * 0.28));
  for (let i = 0; i < m.length; i++) m[i] = m[i] * 0.15 + nz[i];
  filter(m, t.rate, 'low', 12000);
  t.mix(m, at, amp);
}

/** One "tweet" of a bird: a fast frequency gesture. */
function chirp(t: Track, rand: () => number, at: number, base: number, amp: number) {
  const len = 0.06 + rand() * 0.1;
  const up = rand() < 0.5;
  const N = n(t, len);
  const w = osc(t.rate, N, 'sine', (i) => {
    const x = i / N;
    return base * (up ? 1 + 0.6 * x : 1.5 - 0.6 * x) * (1 + 0.08 * Math.sin(2 * Math.PI * 35 * (i / t.rate)));
  });
  t.mix(applyEnv(w, adsr(t.rate, len * 0.7, 0.01, 0.05, 0.8, len * 0.3)), at, amp);
}

const effects: Record<string, Recipe> = {
  applause(t, r) {
    applause(t, r, 30, (x) => Math.min(1, x / 0.08) * (x > 0.55 ? Math.max(0, 1 - (x - 0.55) / 0.45) ** 1.5 : 1));
    reverb(t.data, t.rate, 0.18, 0.5, 0.5);
  },
  cheer(t, r) {
    applause(t, r, 18, (x) => 0.45 * Math.min(1, x / 0.1) * (x > 0.6 ? Math.max(0, 1 - (x - 0.6) / 0.4) : 1));
    for (let v = 0; v < 14; v++) {
      const at = r() * 0.5;
      voice(t, r, at, 1.2 + r() * 1.4, 160 + r() * 200, 0.12 + r() * 0.08);
    }
    // Whoops: a few high gliding whistles.
    for (let v = 0; v < 3; v++) {
      const at = 0.3 + r() * 1.5;
      t.mix(tone(t.rate, { f: 1300 + r() * 500, dur: 0.35, wave: 'sine', a: 0.03, r: 0.12, glide: 2200 + r() * 600, glideTime: 0.3 }), at, 0.05);
    }
    reverb(t.data, t.rate, 0.22, 0.6, 0.5);
  },
  drumroll(t, r) {
    const hit = snare(t.rate, r, 0.07, 0.8);
    const end = 2.2;
    let at = 0;
    let i = 0;
    while (at < end) {
      const x = at / end;
      t.mix(hit, at, (0.25 + 0.6 * x * x) * (i % 2 ? 0.85 : 1) * (0.92 + r() * 0.16));
      at += 1 / (17 + 5 * x);
      i++;
    }
    t.mix(kick(t.rate, r, 1, 0.3), end + 0.05, 0.45);
    t.mix(hit, end + 0.05, 0.9);
    crash(t, r, end + 0.05, t.seconds - end - 0.1, 0.55);
    reverb(t.data, t.rate, 0.15, 0.5);
  },
  cymbal(t, r) {
    crash(t, r, 0, t.seconds, 1);
    reverb(t.data, t.rate, 0.12, 0.6);
  },
  ding(t) {
    t.mix(modal(t.rate, freq('A6'), [[1, 1, 0.9], [2.32, 0.35, 0.45], [4.25, 0.15, 0.2], [6.1, 0.06, 0.1]], t.seconds, 0.0008), 0);
  },
  chime(t, r) {
    ['C6', 'E6', 'G6', 'C7'].forEach((note, i) => t.mix(modal(t.rate, freq(note), TUBE, t.seconds - i * 0.13, 0.002, r), i * 0.13, 0.7 - i * 0.08));
    reverb(t.data, t.rate, 0.25, 0.7, 0.3);
  },
  gong(t, r) {
    const ratios = [1, 1.47, 1.98, 2.53, 3.11, 3.72, 4.42, 5.17, 6.04, 7.1];
    const parts: Partial[] = ratios.map((x, i) => [x * (1 + (r() - 0.5) * 0.01), 1 / (1 + i * 0.6), 3.2 / (1 + i * 0.35)]);
    t.mix(modal(t.rate, 98, parts, t.seconds, 0.012, r), 0);
    // The bloom: brightness swells a moment after the strike.
    const N = t.length;
    const sh = filter(noise(N, r), t.rate, 'band', 2600, 0.8);
    const e = new Float32Array(N);
    for (let i = 0; i < N; i++) {
      const x = i / t.rate;
      e[i] = (1 - Math.exp(-x / 0.25)) * Math.exp(-x / 1.1) * 0.08;
    }
    t.mix(applyEnv(sh, e), 0);
    t.mix(tom(t.rate, r, 55, 0.5), 0, 0.15);
    reverb(t.data, t.rate, 0.25, 0.8, 0.4);
  },
  buzzer(t) {
    for (const f of [116, 123]) t.mix(tone(t.rate, { f, dur: 0.75, wave: 'square', a: 0.008, d: 0.2, s: 0.95, r: 0.05, cutoff: 2600 }), 0, 0.5);
    t.mix(tone(t.rate, { f: 58, dur: 0.75, wave: 'saw', a: 0.008, r: 0.05, cutoff: 900 }), 0, 0.3);
  },
  correct(t, r) {
    t.mix(modal(t.rate, freq('A5'), GLOCK, 0.6, 0.001, r), 0, 0.8);
    t.mix(modal(t.rate, freq('E6'), GLOCK, t.seconds - 0.11, 0.001, r), 0.11, 1);
    for (const f of ['A4', 'C#5', 'E5']) t.mix(tone(t.rate, { f: freq(f), dur: 0.25, wave: 'triangle', a: 0.01, d: 0.3, s: 0.4, r: 0.35 }), 0.11, 0.12);
    reverb(t.data, t.rate, 0.15, 0.5);
  },
  wrong(t) {
    t.mix(tone(t.rate, { f: freq('D4'), dur: 0.16, wave: 'square', a: 0.006, d: 0.1, s: 0.8, r: 0.04, cutoff: 1400 }), 0, 0.6);
    t.mix(tone(t.rate, { f: freq('A3'), dur: 0.4, wave: 'square', a: 0.006, d: 0.3, s: 0.7, r: 0.12, cutoff: 1100, glide: freq('Ab3'), glideTime: 0.4, vib: 25, vibDelay: 0.1 }), 0.21, 0.6);
  },
  whoosh(t, r) {
    const N = t.length;
    const nz = noise(N, r);
    const sweep = (i: number) => {
      const x = i / N;
      return 250 * 12 ** Math.sin(Math.PI * Math.min(1, x * 1.2));
    };
    filter(nz, t.rate, 'band', sweep, 1.4);
    const low = filter(pink(N, r), t.rate, 'low', (i) => sweep(i) * 0.6);
    for (let i = 0; i < N; i++) nz[i] += low[i] * 0.8;
    t.mix(applyEnv(nz, swell(N, 0.42)), 0);
  },
  pop(t, r) {
    t.mix(applyEnv(osc(t.rate, t.length, 'sine', (i) => 260 + 700 * Math.exp(-i / (0.012 * t.rate))), perc(t.rate, t.seconds, 0.001, 0.035)), 0);
    t.mix(applyEnv(filter(noise(n(t, 0.01), r), t.rate, 'band', 2500), perc(t.rate, 0.01, 0.0005, 0.002)), 0, 0.2);
  },
  click(t, r) {
    t.mix(applyEnv(filter(noise(n(t, 0.02), r), t.rate, 'band', 3800, 1.5), perc(t.rate, 0.02, 0.0004, 0.003)), 0, 1);
    t.mix(applyEnv(osc(t.rate, n(t, 0.03), 'sine', 1900), perc(t.rate, 0.03, 0.0005, 0.006)), 0, 0.5);
    t.mix(applyEnv(osc(t.rate, n(t, 0.04), 'sine', 420), perc(t.rate, 0.04, 0.001, 0.01)), 0.003, 0.4);
  },
  ticktock(t, r) {
    for (let i = 0; i < t.seconds * 2; i++) knock(t, r, i % 2 ? 1500 : 2050, i * 0.5, i % 2 ? 0.8 : 1);
  },
  countdown(t) {
    for (let i = 0; i < 3; i++) beep(t, freq('A5'), i, 0.16, 0.8, 'triangle');
    beep(t, freq('A6'), 3, 0.6, 0.8, 'triangle');
    beep(t, freq('A5'), 3, 0.6, 0.3, 'square');
  },
  fanfare(t, r) {
    const rate = t.rate;
    const T = 0.13;
    [
      ['G3', 0, T],
      ['G3', T, T],
      ['G3', 2 * T, T],
      ['C4', 3 * T, 2 * T],
      ['G3', 5 * T, T],
      ['C4', 6 * T, 3 * T],
      ['E4', 9 * T, T],
      ['G4', 10 * T, t.seconds - 10 * T - 0.6],
    ].forEach(([note, at, len]) => t.mix(brass(rate, freq(note as string), (len as number) * 0.92), at as number, 0.6));
    for (const note of ['C3', 'E3', 'G3', 'C4']) t.mix(brass(rate, freq(note), t.seconds - 10 * T - 0.6), 10 * T, 0.32);
    t.mix(tom(rate, r, 73, 0.5), 10 * T, 0.45);
    t.mix(tom(rate, r, 73, 0.2), 3 * T, 0.3);
    reverb(t.data, rate, 0.28, 0.7, 0.4);
  },
  levelup(t) {
    const notes = ['C5', 'E5', 'G5', 'C6', 'E6', 'G6'];
    notes.forEach((note, i) => t.mix(tone(t.rate, { f: freq(note), dur: 0.055, wave: 'pulse', a: 0.002, d: 0.05, s: 0.8, r: 0.02 }), i * 0.06, 0.5));
    const at = notes.length * 0.06;
    t.mix(tone(t.rate, { f: freq('C7'), dur: t.seconds - at - 0.4, wave: 'square', a: 0.003, d: 0.3, s: 0.6, r: 0.35, vib: 30, vibRate: 7, vibDelay: 0.05, cutoff: 6000 }), at, 0.4);
    echo(t.data, t.rate, 0.09, 0.3, 0.25);
  },
  coin(t) {
    // Two quick notes a fifth apart, then a bright ring.
    t.mix(tone(t.rate, { f: freq('C6'), dur: 0.05, wave: 'pulse', a: 0.002, s: 1, r: 0.005, cutoff: 7000 }), 0, 0.4);
    t.mix(tone(t.rate, { f: freq('G6'), dur: 0.04, wave: 'pulse', a: 0.002, d: 0.1, s: 0.35, r: 0.4, cutoff: 7000 }), 0.055, 0.4);
    t.mix(modal(t.rate, freq('G7'), GLOCK, 0.4, 0.001), 0.055, 0.1);
  },
  sparkle(t, r) {
    const scale = [0, 2, 4, 7, 9];
    for (let i = 0; i < 26; i++) {
      const x = i / 26;
      const at = x * x * (t.seconds - 0.9) + r() * 0.03;
      const m = 84 + scale[Math.floor(r() * 5)] + 12 * Math.floor(r() * 2);
      t.mix(modal(t.rate, hz(m), GLOCK, 0.7, 0.001, r), at, (1 - x * 0.6) * (0.4 + r() * 0.3));
    }
    const N = t.length;
    const sh = filter(noise(N, r), t.rate, 'high', 6000);
    t.mix(applyEnv(sh, swell(N, 0.15)), 0, 0.08);
    echo(t.data, t.rate, 0.17, 0.35, 0.3);
    reverb(t.data, t.rate, 0.3, 0.7, 0.2);
  },
  bell(t, r) {
    const parts: Partial[] = [
      [0.5, 0.45, 2.6],
      [1, 1, 1.9],
      [1.19, 0.55, 1.4],
      [1.5, 0.35, 1.1],
      [2, 0.7, 0.9],
      [2.51, 0.3, 0.6],
      [3.01, 0.2, 0.45],
      [4.07, 0.12, 0.3],
    ];
    t.mix(modal(t.rate, freq('G4'), parts, t.seconds, 0.002, r), 0);
    reverb(t.data, t.rate, 0.25, 0.75, 0.4);
  },
  whistle(t, r) {
    const blast = (at: number, len: number) => {
      const N = n(t, len);
      const trill = (i: number) => 2900 + 140 * Math.sin((2 * Math.PI * 32 * i) / t.rate);
      const w = osc(t.rate, N, 'sine', trill);
      const air = filter(noise(N, r), t.rate, 'band', 2900, 2);
      for (let i = 0; i < N; i++) w[i] = w[i] * (0.75 + 0.25 * Math.sin((2 * Math.PI * 32 * i) / t.rate)) + air[i] * 0.5;
      t.mix(applyEnv(w, adsr(t.rate, len, 0.015, 0.1, 0.85, 0.04)), at, 0.6);
    };
    blast(0, 0.22);
    blast(0.32, t.seconds - 0.42);
  },
  heartbeat(t, r) {
    const beat = (at: number, amp: number) => {
      const N = n(t, 0.25);
      const b = applyEnv(osc(t.rate, N, 'sine', (i) => 55 + 35 * Math.exp(-i / (0.02 * t.rate))), perc(t.rate, 0.25, 0.006, 0.06));
      // The thud small speakers can play: an octave up and a soft knock.
      const up = applyEnv(osc(t.rate, N, 'triangle', (i) => 110 + 70 * Math.exp(-i / (0.02 * t.rate))), perc(t.rate, 0.25, 0.004, 0.045));
      const thump = applyEnv(filter(noise(N, r), t.rate, 'low', 400), perc(t.rate, 0.25, 0.003, 0.03));
      for (let i = 0; i < N; i++) b[i] = b[i] * 0.6 + up[i] * 0.7 + thump[i] * 0.8;
      t.mix(b, at, amp);
    };
    for (let at = 0; at < t.seconds; at += 1) {
      beat(at, 1);
      beat(at + 0.28, 0.7);
    }
  },
  sting(t, r) {
    t.mix(tom(t.rate, r, 55, 0.6), 0, 0.18);
    for (const note of ['C4', 'Db4', 'G4', 'F#5']) {
      const s = tone(t.rate, { f: freq(note), dur: 0.35, wave: 'saw', voices: 3, detune: 14, a: 0.004, d: 0.5, s: 0.35, r: 1.4, cutoff: 2400, env: 1.5, envDecay: 0.2 });
      for (let i = 0; i < s.length; i++) s[i] *= 0.75 + 0.25 * Math.sin((2 * Math.PI * 9 * i) / t.rate);
      t.mix(s, 0, 0.3);
    }
    t.mix(brass(t.rate, freq('C3'), 0.4), 0, 0.3);
    reverb(t.data, t.rate, 0.35, 0.85, 0.4);
  },
  sadtrombone(t) {
    const rate = t.rate;
    const trombone = (f: number, dur: number, wah: number) => {
      const s = tone(rate, { f, dur, wave: 'saw', voices: 2, detune: 5, a: 0.05, d: 0.2, s: 0.85, r: 0.12, vib: wah ? 25 : 8, vibRate: 5, vibDelay: 0.2 });
      return filter(s, rate, 'low', (i) => 500 + 700 * (wah ? 0.5 + 0.5 * Math.sin((2 * Math.PI * wah * i) / rate - Math.PI / 2) : Math.min(1, i / (0.08 * rate))), 2);
    };
    const notes: [string, number, number][] = [
      ['G3', 0, 0.42],
      ['F#3', 0.5, 0.42],
      ['F3', 1, 0.42],
    ];
    for (const [note, at, len] of notes) t.mix(trombone(freq(note), len, 0), at, 0.6);
    t.mix(trombone(freq('E3'), t.seconds - 1.65, 3.3), 1.5, 0.6);
  },
  typing(t, r) {
    let at = 0.02;
    while (at < t.seconds - 0.1) {
      const space = r() < 0.12;
      const N = n(t, 0.05);
      const k = applyEnv(filter(noise(N, r), t.rate, 'band', space ? 1600 : 2600 + r() * 1800, 1.2), perc(t.rate, 0.05, 0.0005, space ? 0.012 : 0.006));
      const body = applyEnv(osc(t.rate, N, 'sine', space ? 220 : 340 + r() * 120), perc(t.rate, 0.05, 0.001, 0.012));
      for (let i = 0; i < N; i++) k[i] += body[i] * 0.5;
      t.mix(k, at, 0.6 + r() * 0.4);
      // Releasing the key: a softer click.
      t.mix(k, at + 0.05 + r() * 0.03, 0.18);
      at += 0.08 + r() * 0.13 + (r() < 0.08 ? 0.3 : 0);
    }
    reverb(t.data, t.rate, 0.08, 0.3, 0.6);
  },
  shutter(t, r) {
    const snap = (at: number, f: number, amp: number) => {
      const N = n(t, 0.06);
      const c = applyEnv(filter(noise(N, r), t.rate, 'band', f, 1.1), perc(t.rate, 0.06, 0.0004, 0.007));
      const m = modal(t.rate, f * 0.4, [[1, 0.6, 0.012], [2.3, 0.3, 0.008]], 0.06, 0.0005);
      for (let i = 0; i < N; i++) c[i] += m[i];
      t.mix(c, at, amp);
    };
    snap(0, 3200, 1);
    snap(0.012, 1800, 0.5);
    snap(0.11, 2600, 0.8);
    snap(0.125, 1400, 0.4);
    reverb(t.data, t.rate, 0.06, 0.3, 0.6);
  },
  pageturn(t, r) {
    const N = n(t, 0.55);
    const p = filter(noise(N, r), t.rate, 'band', (i) => 1500 + 2500 * (i / N), 0.8);
    // Crinkle: fast random flutter on the level.
    let lvl = 0;
    for (let i = 0; i < N; i++) {
      if (i % 64 === 0) lvl = 0.4 + r() * 0.6;
      p[i] *= lvl;
    }
    t.mix(applyEnv(p, swell(N, 0.7)), 0.02, 0.7);
    const flick = applyEnv(filter(noise(n(t, 0.12), r), t.rate, 'band', 3000, 0.9), perc(t.rate, 0.12, 0.004, 0.03));
    t.mix(flick, 0.5, 0.8);
    t.mix(applyEnv(filter(pink(n(t, 0.2), r), t.rate, 'low', 700), perc(t.rate, 0.2, 0.004, 0.05)), 0.52, 0.5);
  },
  thunder(t, r) {
    const N = t.length;
    const crack = applyEnv(filter(noise(n(t, 0.6), r), t.rate, 'high', 600), perc(t.rate, 0.6, 0.004, 0.09));
    t.mix(crack, 0.05, 0.6);
    // Rumble: brown-ish noise with slow random surges.
    const rum = filter(filter(pink(N, r), t.rate, 'low', 220, 0.6), t.rate, 'low', 400);
    let lvl = 0;
    let target = 1;
    for (let i = 0; i < N; i++) {
      if (i % Math.round(t.rate * 0.18) === 0) target = 0.35 + r() * 0.65;
      lvl += (target - lvl) * 0.0006;
      const x = i / t.rate;
      rum[i] *= lvl * (1 - Math.exp(-x / 0.12)) * Math.exp(-x / 1.6) * 3;
    }
    t.mix(rum, 0);
    reverb(t.data, t.rate, 0.3, 0.9, 0.5);
  },
  birds(t, r) {
    const N = t.length;
    const wind = filter(seamless(pink(N + n(t, 0.5), r), N), t.rate, 'low', 500, 0.707, 2);
    t.mix(wind, 0, 0.15);
    for (let b = 0; b < 4; b++) {
      const base = 2600 + b * 600 + r() * 300;
      let at = r() * 2;
      while (at < t.seconds) {
        const notes = 2 + Math.floor(r() * 5);
        for (let k = 0; k < notes; k++) chirp(t, r, at + k * (0.09 + r() * 0.04), base * (0.9 + r() * 0.25), (b === 0 ? 0.5 : 0.3) * (0.7 + r() * 0.3));
        at += 0.9 + r() * 2.2;
      }
    }
    reverb(t.data, t.rate, 0.2, 0.6, 0.3, true);
  },
  waves(t, r) {
    const N = t.length;
    const sea = seamless(pink(N + n(t, 0.5), r), N);
    const period = t.seconds / 2;
    const level = (i: number) => {
      const ph = ((i / t.rate) % period) / period;
      // A wave: builds, breaks, and drains away.
      return 0.2 + 0.8 * (ph < 0.55 ? Math.sin(((ph / 0.55) * Math.PI) / 2) ** 3 : Math.exp(-(ph - 0.55) * 6));
    };
    filter(sea, t.rate, 'low', (i) => 300 + 2800 * level(i), 0.6, 2);
    const foam = filter(seamless(noise(N + n(t, 0.5), r), N), t.rate, 'high', 3000, 0.6, 2);
    for (let i = 0; i < N; i++) {
      const l = level(i);
      sea[i] = sea[i] * l + foam[i] * l * l * 0.12;
    }
    t.mix(sea, 0);
  },
  rain(t, r) {
    const N = t.length;
    const bed = filter(filter(seamless(pink(N + n(t, 0.5), r), N), t.rate, 'high', 500, 0.7, 2), t.rate, 'low', 7000, 0.7, 2);
    t.mix(bed, 0, 0.7);
    for (let i = 0; i < t.seconds * 60; i++) {
      const at = r() * t.seconds;
      t.mix(applyEnv(osc(t.rate, n(t, 0.03), 'sine', 2000 + r() * 3000), perc(t.rate, 0.03, 0.0005, 0.005)), at, 0.05 + r() * 0.1);
    }
  },
  notification(t, r) {
    t.mix(modal(t.rate, freq('G5'), MARIMBA, 0.6, 0.001, r), 0, 0.9);
    t.mix(modal(t.rate, freq('D6'), MARIMBA, t.seconds - 0.12, 0.001, r), 0.12, 0.9);
    reverb(t.data, t.rate, 0.12, 0.4);
  },
  riser(t, r) {
    const N = t.length;
    const x = (i: number) => i / N;
    const nz = filter(noise(N, r), t.rate, 'band', (i) => 200 * 30 ** x(i), 1.5);
    const saw = osc(t.rate, N, 'saw', (i) => 110 * 8 ** x(i));
    filter(saw, t.rate, 'low', (i) => 400 + 3000 * x(i));
    for (let i = 0; i < N; i++) nz[i] = (nz[i] + saw[i] * 0.25) * x(i) ** 2;
    t.mix(nz, 0);
    reverb(t.data, t.rate, 0.2, 0.6);
  },
  boing(t) {
    const N = t.length;
    const w = osc(t.rate, N, 'sine', (i) => {
      const s = i / t.rate;
      return (140 + 200 * Math.min(1, s / 0.5)) * (1 + 0.35 * Math.sin(2 * Math.PI * 14 * s) * Math.exp(-s / 0.25));
    });
    const h = osc(t.rate, N, 'triangle', (i) => 2 * (140 + 200 * Math.min(1, i / t.rate / 0.5)));
    for (let i = 0; i < N; i++) w[i] += h[i] * 0.2;
    t.mix(applyEnv(w, perc(t.rate, t.seconds, 0.003, 0.25)), 0);
  },
  alarm(t) {
    for (let burst = 0; burst < 2; burst++)
      for (let k = 0; k < 4; k++) beep(t, 1760, burst * 0.9 + k * 0.12, 0.07, 0.5, 'square');
  },
  harp(t, r) {
    const scale = [0, 2, 4, 7, 9];
    const notes: number[] = [];
    for (let o = 0; o < 3; o++) for (const s of scale) notes.push(60 + o * 12 + s);
    notes.forEach((m, i) => t.mix(pluck(t.rate, hz(m), t.seconds - i * 0.05, r, 0.25, 0.9985), i * 0.05, 0.5));
    reverb(t.data, t.rate, 0.3, 0.7, 0.3);
  },
  gameshow(t, r) {
    // A short game-show brass hit with a cymbal: "and the answer is…".
    for (const note of ['C4', 'E4', 'G4', 'C5']) t.mix(brass(t.rate, freq(note), 0.5), 0, 0.4);
    for (const note of ['D4', 'F#4', 'A4', 'D5']) t.mix(brass(t.rate, freq(note), t.seconds - 0.8), 0.38, 0.4);
    t.mix(kick(t.rate, r), 0.38, 0.4);
    t.mix(clap(t.rate, r), 0.38, 0.5);
    crash(t, r, 0.38, t.seconds - 0.4, 0.4);
    reverb(t.data, t.rate, 0.25, 0.7);
  },
  tada(t, r) {
    t.mix(fm(t.rate, freq('C5'), 0.12, 2, 1.5, 0.1, 0.004, 0.2, 0.6, 0.1), 0, 0.4);
    for (const note of ['C4', 'E4', 'G4', 'C5', 'E5']) t.mix(brass(t.rate, freq(note), t.seconds - 0.85), 0.16, 0.35);
    crash(t, r, 0.16, t.seconds - 0.2, 0.25);
    reverb(t.data, t.rate, 0.25, 0.7);
  },
  // ---------- breaks ----------
  breakchime(t, r) {
    // Three soft marimba notes stepping down: "time for a break".
    ['G5', 'E5', 'C5'].forEach((note, i) => t.mix(modal(t.rate, freq(note), MARIMBA, t.seconds - i * 0.32, 0.002, r), i * 0.32, 0.8));
    t.mix(modal(t.rate, freq('C4'), TUBE, t.seconds - 0.64, 0.004, r), 0.64, 0.2);
    reverb(t.data, t.rate, 0.3, 0.75, 0.4);
  },
  backtowork(t, r) {
    // A rising glockenspiel figure that ends on a bright chord: "we start again".
    ['C5', 'E5', 'G5', 'C6'].forEach((note, i) => t.mix(modal(t.rate, freq(note), GLOCK, 0.9, 0.001, r), i * 0.14, 0.6));
    for (const note of ['E6', 'G6', 'C7']) t.mix(modal(t.rate, freq(note), TUBE, t.seconds - 0.6, 0.002, r), 0.56, 0.35);
    reverb(t.data, t.rate, 0.25, 0.7, 0.3);
  },
  singingbowl(t, r) {
    // A struck bowl: pairs of close partials beat slowly, and a soft rub keeps it singing.
    const parts: Partial[] = [];
    for (const [ratio, amp, decay] of [[1, 1, 4], [2.71, 0.5, 2.6], [5.1, 0.22, 1.5], [8.2, 0.08, 0.8]] as Partial[]) {
      parts.push([ratio, amp * 0.6, decay], [ratio * 1.004, amp * 0.4, decay]);
    }
    t.mix(modal(t.rate, 196, parts, t.seconds, 0.003, r), 0);
    t.mix(applyEnv(filter(noise(n(t, 0.03), r), t.rate, 'band', 1500, 1), perc(t.rate, 0.03, 0.0005, 0.006)), 0, 0.15);
    reverb(t.data, t.rate, 0.3, 0.85, 0.5);
  },
  kitchentimer(t, r) {
    // A small bell hit fast by a hammer, twice: the timer is done.
    for (let burst = 0; burst < 2; burst++)
      for (let k = 0; k < 14; k++) t.mix(modal(t.rate, 2350, [[1, 1, 0.25], [2.4, 0.4, 0.12], [3.9, 0.2, 0.06]], 0.3, 0.0008, r), burst * 1 + k * 0.045, 0.35);
    reverb(t.data, t.rate, 0.12, 0.4);
  },
  kettle(t, r) {
    // Water heating up, then the whistle rises and settles.
    const N = t.length;
    const rumble = filter(pink(N, r), t.rate, 'low', (i) => 300 + 900 * (i / N));
    t.mix(applyEnv(rumble, swell(N, 0.6)), 0, 0.5);
    const start = 1.2;
    const len = t.seconds - start - 0.1;
    const w = tone(t.rate, { f: 1650, dur: len, wave: 'sine', a: 0.6, s: 1, r: 0.3, glide: 2150, glideTime: 1.2, vib: 18, vibRate: 7 });
    const air = applyEnv(filter(noise(w.length, r), t.rate, 'band', 2100, 3), adsr(t.rate, len, 0.6, 0.2, 1, 0.3));
    for (let i = 0; i < w.length; i++) w[i] += air[i] * 0.6;
    t.mix(w, start, 0.35);
  },
  doorbell(t, r) {
    // Ding–dong: two tubular notes a major third apart.
    t.mix(modal(t.rate, freq('E5'), TUBE, 1.4, 0.002, r), 0, 0.8);
    t.mix(modal(t.rate, freq('C5'), TUBE, t.seconds - 0.6, 0.002, r), 0.6, 0.8);
    reverb(t.data, t.rate, 0.2, 0.6, 0.4);
  },
  // ---------- game ----------
  dice(t, r) {
    // Dice rolling on a table: quick knocks that slow down and stop.
    let at = 0.01;
    let gap = 0.03;
    while (at < t.seconds - 0.15) {
      knock(t, r, 900 + r() * 1400, at, 0.5 + r() * 0.5);
      at += gap * (0.7 + r() * 0.6);
      gap *= 1.18;
    }
    reverb(t.data, t.rate, 0.08, 0.3, 0.6);
  },
  powerdown(t) {
    const notes = ['G6', 'E6', 'C6', 'G5', 'E5', 'C5'];
    notes.forEach((note, i) => t.mix(tone(t.rate, { f: freq(note), dur: 0.07, wave: 'pulse', a: 0.002, d: 0.05, s: 0.8, r: 0.02 }), i * 0.08, 0.5));
    const at = notes.length * 0.08;
    t.mix(tone(t.rate, { f: freq('C4'), dur: t.seconds - at - 0.3, wave: 'square', a: 0.003, d: 0.3, s: 0.5, r: 0.25, glide: freq('C3'), cutoff: 3000 }), at, 0.35);
  },
  blip(t) {
    t.mix(tone(t.rate, { f: freq('E6'), dur: 0.05, wave: 'triangle', a: 0.002, s: 1, r: 0.02, glide: freq('B6'), glideTime: 0.05 }), 0, 0.7);
  },
  // ---------- transitions ----------
  swipe(t, r) {
    const N = t.length;
    const nz = filter(noise(N, r), t.rate, 'band', (i) => 1200 * 6 ** (i / N), 1.6);
    t.mix(applyEnv(nz, swell(N, 0.55)), 0);
  },
  rewind(t) {
    // A tape spun back: a warbling saw that rises and slows down.
    const N = t.length;
    const w = osc(t.rate, N, 'saw', (i) => {
      const x = i / N;
      return (300 + 1600 * Math.sin(Math.PI * x)) * (1 + 0.15 * Math.sin(2 * Math.PI * 22 * (i / t.rate)));
    });
    filter(w, t.rate, 'low', 3500);
    t.mix(applyEnv(w, swell(N, 0.3)), 0, 0.5);
  },
  drop(t, r) {
    // A falling tone that lands on a soft thud.
    const fall = 0.7;
    t.mix(tone(t.rate, { f: 900, dur: fall, wave: 'sine', a: 0.01, s: 1, r: 0.05, glide: 90, glideTime: fall }), 0, 0.5);
    t.mix(kick(t.rate, r, 1, 0.45, 40), fall, 0.9);
    reverb(t.data, t.rate, 0.2, 0.6, 0.5);
  },
  // ---------- nature (loops) ----------
  wind(t, r) {
    const N = t.length;
    const extra = n(t, 0.5);
    const gust = (i: number) => 0.55 + 0.45 * Math.sin((2 * Math.PI * i) / N) ** 2;
    const w = filter(seamless(pink(N + extra, r), N), t.rate, 'band', (i) => 350 + 650 * gust(i), 0.9, 2);
    for (let i = 0; i < N; i++) w[i] *= gust(i);
    const whistle = filter(seamless(noise(N + extra, r), N), t.rate, 'band', (i) => 900 + 500 * gust(i), 8);
    for (let i = 0; i < N; i++) w[i] += whistle[i] * 0.25 * gust(i) ** 2;
    t.mix(w, 0);
  },
  fire(t, r) {
    const N = t.length;
    const bed = filter(seamless(pink(N + n(t, 0.5), r), N), t.rate, 'low', 900, 0.7, 2);
    t.mix(bed, 0, 0.6);
    // Crackles wrap around the loop's end, so it stays seamless.
    for (let k = 0; k < t.seconds * 14; k++) {
      const at = r() * t.seconds;
      const len = 0.004 + r() * 0.02;
      const c = applyEnv(filter(noise(n(t, len), r), t.rate, 'band', 1500 + r() * 3500, 1.2), perc(t.rate, len, 0.0003, len * 0.3));
      t.mix(c, at, 0.15 + r() * 0.5);
    }
  },
  stream(t, r) {
    const N = t.length;
    const extra = n(t, 0.5);
    const water = filter(filter(seamless(noise(N + extra, r), N), t.rate, 'band', 1800, 0.5, 2), t.rate, 'low', 5000);
    t.mix(water, 0, 0.5);
    // Bubbles: short rising sine blips.
    for (let k = 0; k < t.seconds * 9; k++) {
      const at = r() * t.seconds;
      const len = 0.02 + r() * 0.04;
      const f0 = 500 + r() * 900;
      t.mix(applyEnv(osc(t.rate, n(t, len), 'sine', (i) => f0 * (1 + (i / t.rate / len) * 0.8)), perc(t.rate, len, 0.002, len * 0.4)), at, 0.08 + r() * 0.12);
    }
  },
};

export default effects;
