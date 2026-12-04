// A small sample-level synthesiser for the sound library. Every library
// sound is rendered from a recipe (recipes.ts) into a Float32Array with
// these building blocks: band-limited oscillators, envelopes that always
// start and end at zero (no clicks), a state-variable filter, seeded
// noise, modal (bell and bar) partials, plucked strings, drums, a
// Freeverb-style reverb and a loudness normaliser. It is plain arithmetic
// on arrays, so the same recipe renders identically in every browser and
// in the tests, without Web Audio.
//
// Loops are rendered on a circular buffer: anything that rings past the
// end (a note's release, the reverb tail) wraps around to the start, so
// the loop repeats without a seam.

/** The sample rate library sounds are rendered at. */
export const RATE = 32000;

/** A seeded pseudo-random generator (mulberry32): the same sound every time. */
export function rng(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** The output of one recipe: mono samples, circular when it loops. */
export class Track {
  readonly data: Float32Array;
  constructor(
    readonly seconds: number,
    readonly rate: number,
    readonly loop: boolean,
  ) {
    this.data = new Float32Array(Math.max(1, Math.round(seconds * rate)));
  }

  get length(): number {
    return this.data.length;
  }

  /** Adds src at time t (seconds). Loops wrap around; one-shots drop what falls outside. */
  mix(src: Float32Array, t: number, gain = 1): void {
    const d = this.data;
    const n = d.length;
    let i0 = Math.round(t * this.rate);
    if (this.loop) {
      i0 = ((i0 % n) + n) % n;
      for (let i = 0, j = i0; i < src.length; i++, j++) {
        if (j >= n) j -= n;
        d[j] += src[i] * gain;
      }
      return;
    }
    const from = Math.max(0, -i0);
    const to = Math.min(src.length, n - i0);
    for (let i = from; i < to; i++) d[i0 + i] += src[i] * gain;
  }
}

// ---------- notes and patterns ----------

const SEMI: Record<string, number> = { C: 0, D: 2, E: 4, F: 5, G: 7, A: 9, B: 11 };

/** MIDI number of a note name such as "C4", "F#3" or "Bb2" (NaN if not a note). */
export function midi(name: string): number {
  const m = /^([A-G])(#|b)?(-?\d)$/.exec(name);
  if (!m) return NaN;
  return 12 * (Number(m[3]) + 1) + SEMI[m[1]] + (m[2] === '#' ? 1 : m[2] === 'b' ? -1 : 0);
}

/** Frequency in Hz of a MIDI number. */
export function hz(m: number): number {
  return 440 * 2 ** ((m - 69) / 12);
}

/** Frequency of a note name. */
export function freq(name: string): number {
  return hz(midi(name));
}

const CHORDS: Record<string, number[]> = {
  '': [0, 4, 7],
  m: [0, 3, 7],
  '7': [0, 4, 7, 10],
  maj7: [0, 4, 7, 11],
  m7: [0, 3, 7, 10],
  sus2: [0, 2, 7],
  sus4: [0, 5, 7],
  add9: [0, 4, 7, 14],
  m9: [0, 3, 7, 10, 14],
  '6': [0, 4, 7, 9],
  dim: [0, 3, 6],
  '5': [0, 7],
};

/** MIDI notes of a chord such as "Am7" or "F#m" with its root in the given octave. */
export function chord(name: string, octave = 3): number[] {
  const m = /^([A-G])(#|b)?(.*)$/.exec(name);
  if (!m || !(m[3] in CHORDS)) return [];
  const root = midi(m[1] + (m[2] ?? '') + octave);
  return CHORDS[m[3]].map((i) => root + i);
}

/** One event of a step pattern: its start, length (in steps) and value. */
export interface Step {
  step: number;
  len: number;
  value: string;
}

/**
 * Parses a step pattern: tokens separated by spaces (bar lines "|" are
 * ignored), "." is a rest and "_" holds the previous note one step more.
 * "C4 _ E4 . | G4" gives C4 (2 steps), E4 (1) and G4 (1) at steps 0, 2, 4.
 */
export function steps(pattern: string): Step[] {
  const out: Step[] = [];
  let i = 0;
  for (const tok of pattern.split(/\s+/)) {
    if (!tok || tok === '|') continue;
    if (tok === '_') {
      if (out.length && out[out.length - 1].step + out[out.length - 1].len === i) out[out.length - 1].len++;
    } else if (tok !== '.') out.push({ step: i, len: 1, value: tok });
    i++;
  }
  return out;
}

/** Number of steps in a pattern. */
export function stepCount(pattern: string): number {
  return pattern.split(/\s+/).filter((t) => t && t !== '|').length;
}

/** The time of a step with swing: every second step is delayed by swing × the step length. */
export function stepTime(step: number, stepDur: number, swing = 0): number {
  return step * stepDur + (step % 2 === 1 ? swing * stepDur : 0);
}

// ---------- envelopes ----------

const ms = (rate: number, s: number) => Math.max(1, Math.round(s * rate));

/**
 * An ADSR envelope for a note held for hold seconds: linear attack,
 * exponential decay to the sustain level, and a release that reaches
 * exactly zero. Attack and release are at least 3 ms (no clicks).
 */
export function adsr(rate: number, hold: number, a: number, d: number, s: number, r: number): Float32Array {
  const aN = ms(rate, Math.max(0.003, a));
  const holdN = Math.max(aN, Math.round(hold * rate));
  const rN = ms(rate, Math.max(0.003, r));
  const env = new Float32Array(holdN + rN);
  const dk = d > 0 ? 1 / (d * rate) : Infinity;
  for (let i = 0; i < holdN; i++) {
    if (i < aN) env[i] = i / aN;
    else env[i] = s + (1 - s) * Math.exp(-(i - aN) * dk * 4);
  }
  const from = env[holdN - 1];
  for (let i = 0; i < rN; i++) {
    const x = 1 - (i + 1) / rN;
    env[holdN + i] = from * x * x;
  }
  return env;
}

/** A percussive envelope: a short linear attack and an exponential decay (time constant decay) that ends at zero. */
export function perc(rate: number, seconds: number, attack: number, decay: number): Float32Array {
  const n = ms(rate, seconds);
  const aN = ms(rate, Math.max(0.0015, attack));
  const env = new Float32Array(n);
  const k = 1 / (Math.max(0.001, decay) * rate);
  const tail = Math.min(n, ms(rate, 0.006));
  for (let i = 0; i < n; i++) {
    let v = i < aN ? i / aN : Math.exp(-(i - aN) * k);
    if (i >= n - tail) v *= (n - 1 - i) / tail;
    env[i] = v;
  }
  return env;
}

/** Multiplies a by b in place (up to the shorter length; the rest of a is silenced). */
export function applyEnv(a: Float32Array, env: Float32Array): Float32Array {
  for (let i = 0; i < a.length; i++) a[i] *= i < env.length ? env[i] : 0;
  return a;
}

/**
 * Makes a loop of n samples from a longer buffer: the part after n fades
 * into the start (equal power), so continuous sounds (noise, drones) have
 * no seam where the loop repeats.
 */
export function seamless(a: Float32Array, n: number): Float32Array {
  const out = a.slice(0, n);
  const f = Math.min(n, a.length - n);
  for (let i = 0; i < f; i++) {
    const x = (i + 0.5) / f;
    out[i] = a[i] * Math.sin((x * Math.PI) / 2) + a[n + i] * Math.cos((x * Math.PI) / 2);
  }
  return out;
}

/** Fades the first and last seconds of a buffer in place. */
export function fadeEdges(a: Float32Array, rate: number, fin: number, fout: number): void {
  const nIn = Math.min(a.length, Math.round(fin * rate));
  const nOut = Math.min(a.length, Math.round(fout * rate));
  for (let i = 0; i < nIn; i++) a[i] *= i / nIn;
  for (let i = 0; i < nOut; i++) a[a.length - 1 - i] *= i / nOut;
}

// ---------- oscillators ----------

export type Wave = 'sine' | 'triangle' | 'saw' | 'square' | 'pulse';

function blep(t: number, dt: number): number {
  if (t < dt) {
    t /= dt;
    return t + t - t * t - 1;
  }
  if (t > 1 - dt) {
    t = (t - 1) / dt;
    return t * t + t + t + 1;
  }
  return 0;
}

/**
 * Renders n samples of an oscillator. f is a frequency in Hz or a function
 * of the sample index. Saw, square and pulse (25 %) are band-limited
 * (PolyBLEP), so high notes do not alias into harsh noise.
 */
export function osc(rate: number, n: number, wave: Wave, f: number | ((i: number) => number), phase = 0): Float32Array {
  const out = new Float32Array(n);
  let ph = phase - Math.floor(phase);
  const fixed = typeof f === 'number';
  for (let i = 0; i < n; i++) {
    const fr = fixed ? (f as number) : (f as (i: number) => number)(i);
    const dt = Math.min(0.49, Math.max(1e-7, fr / rate));
    let v: number;
    switch (wave) {
      case 'sine':
        v = Math.sin(2 * Math.PI * ph);
        break;
      case 'triangle':
        v = ph < 0.5 ? 4 * ph - 1 : 3 - 4 * ph;
        break;
      case 'saw':
        v = 2 * ph - 1 - blep(ph, dt);
        break;
      case 'square':
        v = (ph < 0.5 ? 1 : -1) + blep(ph, dt) - blep((ph + 0.5) % 1, dt);
        break;
      default:
        v = (ph < 0.25 ? 1 : -1) + blep(ph, dt) - blep((ph + 0.75) % 1, dt) - 0.5;
    }
    out[i] = v;
    ph += dt;
    if (ph >= 1) ph -= 1;
  }
  return out;
}

/** White noise from a seeded generator. */
export function noise(n: number, rand: () => number): Float32Array {
  const out = new Float32Array(n);
  for (let i = 0; i < n; i++) out[i] = rand() * 2 - 1;
  return out;
}

/** Pink-ish noise (Paul Kellet's economy filter): softer, like rain or the sea. */
export function pink(n: number, rand: () => number): Float32Array {
  const out = new Float32Array(n);
  let b0 = 0;
  let b1 = 0;
  let b2 = 0;
  for (let i = 0; i < n; i++) {
    const w = rand() * 2 - 1;
    b0 = 0.99765 * b0 + w * 0.099046;
    b1 = 0.963 * b1 + w * 0.2965164;
    b2 = 0.57 * b2 + w * 1.0526913;
    out[i] = (b0 + b1 + b2 + w * 0.1848) * 0.2;
  }
  return out;
}

// ---------- filters ----------

export type FilterMode = 'low' | 'high' | 'band' | 'notch';

/**
 * A state-variable filter (topology-preserving, stable under fast cutoff
 * changes) applied in place. cutoff is Hz or a function of the sample
 * index; q is the resonance (0.707 is flat). passes > 1 runs the filter
 * again with its state kept: for loops, the second pass starts with the
 * state at the loop's end, so the loop has no seam.
 */
export function filter(a: Float32Array, rate: number, mode: FilterMode, cutoff: number | ((i: number) => number), q = 0.707, passes = 1): Float32Array {
  let ic1 = 0;
  let ic2 = 0;
  const k = 1 / Math.max(0.1, q);
  const fixed = typeof cutoff === 'number';
  const coef = (fc: number) => Math.tan((Math.PI * Math.min(rate * 0.45, Math.max(10, fc))) / rate);
  let g = fixed ? coef(cutoff as number) : 0;
  const src = passes > 1 ? a.slice() : a;
  for (let p = 0; p < passes; p++) {
    for (let i = 0; i < a.length; i++) {
      // A moving cutoff is updated every 8 samples (0.25 ms): inaudible, and much cheaper.
      if (!fixed && (i & 7) === 0) g = coef((cutoff as (i: number) => number)(i));
      const a1 = 1 / (1 + g * (g + k));
      const x = src[i];
      const v3 = x - ic2;
      const v1 = a1 * ic1 + g * a1 * v3;
      const v2 = ic2 + g * v1;
      ic1 = 2 * v1 - ic1;
      ic2 = 2 * v2 - ic2;
      a[i] = mode === 'low' ? v2 : mode === 'band' ? v1 : mode === 'high' ? x - k * v1 - v2 : x - k * v1;
    }
  }
  return a;
}

// ---------- voices ----------

export interface ToneOpts {
  /** Frequency in Hz. */
  f: number;
  /** Seconds the note is held (the release follows). */
  dur: number;
  wave?: Wave;
  a?: number;
  d?: number;
  s?: number;
  r?: number;
  /** Detuned copies (cents apart) for a fuller sound. */
  voices?: number;
  detune?: number;
  /** Glide to this frequency over glideTime seconds. */
  glide?: number;
  glideTime?: number;
  /** Vibrato depth in cents, rate in Hz, starting after vibDelay seconds. */
  vib?: number;
  vibRate?: number;
  vibDelay?: number;
  /** Low-pass cutoff (Hz); with env, the cutoff opens by env × cutoff and closes over envDecay. */
  cutoff?: number;
  q?: number;
  env?: number;
  envDecay?: number;
}

/** A subtractive synth note: oscillators, filter and ADSR. */
export function tone(rate: number, o: ToneOpts): Float32Array {
  const env = adsr(rate, o.dur, o.a ?? 0.005, o.d ?? 0.2, o.s ?? 0.7, o.r ?? 0.08);
  const n = env.length;
  const voices = Math.max(1, o.voices ?? 1);
  const out = new Float32Array(n);
  const glideN = (o.glideTime ?? o.dur) * rate;
  const vibStart = (o.vibDelay ?? 0) * rate;
  const lnRatio = o.glide ? Math.log(o.glide / o.f) : 0;
  // Vibrato in cents as a frequency factor: 2^(c/1200) ≈ 1 + c·ln2/1200 for small c.
  const vibK = ((o.vib ?? 0) * Math.LN2) / 1200;
  const vibW = (2 * Math.PI * (o.vibRate ?? 5.5)) / rate;
  const vibRamp = 1 / (0.25 * rate);
  for (let v = 0; v < voices; v++) {
    const cents = voices === 1 ? 0 : ((v / (voices - 1)) * 2 - 1) * (o.detune ?? 8);
    const base = o.f * 2 ** (cents / 1200);
    const fn =
      o.glide || o.vib
        ? (i: number) => {
            let fr = o.glide ? base * Math.exp(lnRatio * Math.min(1, i / glideN)) : base;
            if (vibK && i > vibStart) fr *= 1 + vibK * Math.min(1, (i - vibStart) * vibRamp) * Math.sin(vibW * i);
            return fr;
          }
        : base;
    const w = osc(rate, n, o.wave ?? 'saw', fn, v / voices);
    for (let i = 0; i < n; i++) out[i] += w[i] / Math.sqrt(voices);
  }
  if (o.cutoff) {
    const c = o.cutoff;
    const e = o.env ?? 0;
    const k = 1 / (Math.max(0.005, o.envDecay ?? 0.2) * rate);
    filter(out, rate, 'low', e ? (i) => c * (1 + e * Math.exp(-i * k)) : c, o.q ?? 0.707);
  }
  return applyEnv(out, env);
}

/** One partial of a modal sound: frequency ratio, amplitude and decay time constant (seconds). */
export type Partial = [ratio: number, amp: number, decay: number];

/** Struck bars, bells and gongs: a sum of decaying sine partials. */
export function modal(rate: number, f: number, partials: Partial[], seconds: number, attack = 0.002, rand?: () => number): Float32Array {
  const n = ms(rate, seconds);
  const out = new Float32Array(n);
  for (const [ratio, amp, decay] of partials) {
    const fr = f * ratio;
    if (fr >= rate * 0.45) continue;
    const w = (2 * Math.PI * fr) / rate;
    const k = Math.exp(-1 / (decay * rate));
    let e = amp;
    const ph = rand ? rand() * 2 * Math.PI : 0;
    for (let i = 0; i < n; i++) {
      out[i] += e * Math.sin(w * i + ph);
      e *= k;
    }
  }
  return applyEnv(out, perc(rate, seconds, attack, seconds * 10));
}

/** Two-operator FM (electric piano, bells, brass stabs): the index decays with indexDecay. */
export function fm(rate: number, f: number, dur: number, ratio: number, index: number, indexDecay: number, a = 0.004, d = 0.6, s = 0.3, r = 0.2): Float32Array {
  const env = adsr(rate, dur, a, d, s, r);
  const n = env.length;
  const out = new Float32Array(n);
  const wc = (2 * Math.PI * f) / rate;
  const wm = wc * ratio;
  const k = 1 / (Math.max(0.005, indexDecay) * rate);
  for (let i = 0; i < n; i++) out[i] = Math.sin(wc * i + index * Math.exp(-i * k) * Math.sin(wm * i)) * env[i];
  return out;
}

/** A plucked string (Karplus–Strong with a fractional delay); damping 0–1 darkens it. */
export function pluck(rate: number, f: number, seconds: number, rand: () => number, damping = 0.5, decay = 0.996): Float32Array {
  const n = ms(rate, seconds);
  const out = new Float32Array(n);
  const period = rate / f;
  const len = Math.floor(period) + 2;
  const buf = new Float32Array(len);
  // A soft, band-limited excitation sounds less like a buzz than raw noise.
  let lp = 0;
  for (let i = 0; i < len; i++) {
    lp += (rand() * 2 - 1 - lp) * (1 - damping * 0.8);
    buf[i] = lp;
  }
  let prev = 0;
  for (let i = 0; i < n; i++) {
    const pos = i % len;
    const readPos = i - period;
    let v = 0;
    if (readPos >= 0) {
      const i0 = Math.floor(readPos);
      const fr = readPos - i0;
      v = out[i0] * (1 - fr) + (i0 + 1 < n ? out[i0 + 1] : 0) * fr;
      const y = decay * (v * (1 - damping * 0.5) + prev * damping * 0.5);
      prev = v;
      out[i] = y;
    } else out[i] = buf[pos];
  }
  return applyEnv(out, perc(rate, seconds, 0.002, seconds * 10));
}

// ---------- drums ----------

/** A kick drum: a sine sweeping down with a short click. */
export function kick(rate: number, rand: () => number, punch = 1, decay = 0.28, low = 45): Float32Array {
  const len = decay * 3;
  const n = ms(rate, len);
  const sweep = 1 / (0.035 * rate);
  const body = osc(rate, n, 'sine', (i) => low + (low * 2.6 * punch) * Math.exp(-i * sweep));
  applyEnv(body, perc(rate, len, 0.002, decay));
  const click = filter(applyEnv(noise(ms(rate, 0.012), rand), perc(rate, 0.012, 0.0005, 0.003)), rate, 'high', 1500);
  for (let i = 0; i < click.length; i++) body[i] += click[i] * 0.35 * punch;
  return body;
}

/** A snare: a short tone and bright noise. */
export function snare(rate: number, rand: () => number, decay = 0.13, bright = 1): Float32Array {
  const len = decay * 3.5;
  const n = ms(rate, len);
  const out = applyEnv(osc(rate, n, 'triangle', (i) => 185 + 60 * Math.exp(-i / (0.02 * rate))), perc(rate, len, 0.001, decay * 0.45));
  const nz = filter(noise(n, rand), rate, 'band', 2600 * bright, 0.6);
  applyEnv(nz, perc(rate, len, 0.001, decay));
  for (let i = 0; i < n; i++) out[i] = out[i] * 0.5 + nz[i] * 1.1;
  return out;
}

/** A hi-hat (closed with a short decay, open with a long one). */
export function hat(rate: number, rand: () => number, decay = 0.035): Float32Array {
  const len = Math.max(0.03, decay * 4);
  const n = ms(rate, len);
  const nz = filter(filter(noise(n, rand), rate, 'high', 7000, 0.8), rate, 'band', 10500, 0.7);
  return applyEnv(nz, perc(rate, len, 0.0008, decay));
}

/** A hand clap: a few quick bursts and a short tail. */
export function clap(rate: number, rand: () => number): Float32Array {
  const len = 0.3;
  const n = ms(rate, len);
  const out = new Float32Array(n);
  const nz = filter(noise(n, rand), rate, 'band', 1200, 1.2);
  for (const [at, dec, amp] of [
    [0, 0.008, 1],
    [0.011, 0.008, 0.9],
    [0.022, 0.009, 0.8],
    [0.031, 0.07, 0.9],
  ]) {
    const e = perc(rate, len - at, 0.0008, dec);
    const i0 = Math.round(at * rate);
    for (let i = 0; i < e.length && i0 + i < n; i++) out[i0 + i] += nz[i0 + i] * e[i] * amp;
  }
  return out;
}

/** A shaker or brush hit: soft filtered noise with a gentle attack. */
export function shaker(rate: number, rand: () => number, attack = 0.012, decay = 0.05, cutoff = 6000): Float32Array {
  const len = attack + decay * 4;
  const n = ms(rate, len);
  return applyEnv(filter(noise(n, rand), rate, 'high', cutoff, 0.7), perc(rate, len, attack, decay));
}

/** A tom or timpani: a sine with a slight pitch drop and a little noise. */
export function tom(rate: number, rand: () => number, f: number, decay = 0.3): Float32Array {
  const len = decay * 3.5;
  const n = ms(rate, len);
  const out = applyEnv(osc(rate, n, 'sine', (i) => f * (1 + 0.5 * Math.exp(-i / (0.03 * rate)))), perc(rate, len, 0.002, decay));
  const nz = applyEnv(filter(noise(n, rand), rate, 'low', f * 6), perc(rate, len, 0.001, 0.03));
  for (let i = 0; i < n; i++) out[i] += nz[i] * 0.4;
  return out;
}

// ---------- effects and mastering ----------

const COMBS = [1116, 1188, 1277, 1356, 1422, 1491, 1557, 1617];
const ALLPASSES = [556, 441, 341, 225];

/**
 * A Freeverb-style reverb mixed into a buffer in place. size (0–1) is the
 * room size, damp (0–1) darkens the tail, wet is the level of the room.
 * For loops (loop true) the reverb runs twice, so the tail of the end
 * continues into the start.
 */
export function reverb(a: Float32Array, rate: number, wet = 0.25, size = 0.7, damp = 0.4, loop = false): Float32Array {
  const scale = rate / 44100;
  const cb = COMBS.map((l) => new Float32Array(Math.max(1, Math.round(l * scale))));
  const ci = new Int32Array(cb.length);
  const cs = new Float64Array(cb.length);
  const ab = ALLPASSES.map((l) => new Float32Array(Math.max(1, Math.round(l * scale))));
  const ai = new Int32Array(ab.length);
  const fb = 0.7 + 0.28 * size;
  const d1 = damp;
  const d2 = 1 - damp;
  const g = wet * 3;
  const dry = a.slice();
  for (let pass = 0; pass < (loop ? 2 : 1); pass++) {
    for (let n = 0; n < a.length; n++) {
      const x = dry[n] * 0.015;
      let y = 0;
      for (let c = 0; c < cb.length; c++) {
        const buf = cb[c];
        const i = ci[c];
        const o = buf[i];
        cs[c] = o * d2 + cs[c] * d1;
        buf[i] = x + cs[c] * fb;
        ci[c] = i + 1 === buf.length ? 0 : i + 1;
        y += o;
      }
      for (let k = 0; k < ab.length; k++) {
        const buf = ab[k];
        const i = ai[k];
        const b = buf[i];
        buf[i] = y + b * 0.5;
        ai[k] = i + 1 === buf.length ? 0 : i + 1;
        y = b - y;
      }
      a[n] = dry[n] + y * g;
    }
  }
  return a;
}

/** A feedback echo mixed in place (time in seconds); loops wrap. */
export function echo(a: Float32Array, rate: number, time: number, feedback = 0.35, mix = 0.3, loop = false): Float32Array {
  const d = Math.max(1, Math.round(time * rate));
  const line = new Float32Array(d);
  const dry = a.slice();
  let p = 0;
  for (let pass = 0; pass < (loop ? 2 : 1); pass++) {
    for (let n = 0; n < a.length; n++) {
      const y = line[p];
      line[p] = dry[n] + y * feedback;
      if (++p >= d) p = 0;
      if (pass === (loop ? 1 : 0)) a[n] = dry[n] + y * mix;
    }
  }
  return a;
}

/** Window used for loudness measurement (seconds) and its hop. */
const WIN = 0.1;

/**
 * The perceived loudness of samples in dB, approximating ITU-R BS.1770:
 * a weighting that ignores deep bass and favours presence, mean power
 * over 100 ms windows, gated at −70 dB and at 10 dB below the ungated
 * mean, so silence and quiet tails do not lower the measure.
 */
export function loudness(a: Float32Array, rate: number): number {
  const w = a.slice();
  filter(w, rate, 'high', 100, 0.5);
  const hi = filter(w.slice(), rate, 'high', 2000, 0.6);
  for (let i = 0; i < w.length; i++) w[i] += 0.6 * hi[i];
  const win = Math.max(1, Math.round(WIN * rate));
  const hop = Math.max(1, win >> 1);
  const powers: number[] = [];
  for (let s = 0; s === 0 || s + win <= w.length; s += hop) {
    let p = 0;
    const end = Math.min(w.length, s + win);
    for (let i = s; i < end; i++) p += w[i] * w[i];
    powers.push(p / win);
    if (end >= w.length) break;
  }
  const db = (p: number) => 10 * Math.log10(Math.max(1e-12, p));
  let gated = powers.filter((p) => db(p) > -70);
  if (!gated.length) return -120;
  const mean = gated.reduce((x, y) => x + y, 0) / gated.length;
  gated = gated.filter((p) => db(p) > db(mean) - 10);
  return db(gated.reduce((x, y) => x + y, 0) / gated.length);
}

/** The peak level (0–1+) of samples. */
export function peak(a: Float32Array): number {
  let m = 0;
  for (let i = 0; i < a.length; i++) m = Math.max(m, Math.abs(a[i]));
  return m;
}

/** Library loudness target in dB (about −20 LUFS): room to spare for the device volume. */
export const TARGET_DB = -20;
/** Peaks never go above this (−1 dBFS). */
export const CEILING = 0.89;
const KNEE = 0.6;

/**
 * Brings samples to the loudness target (plus trim dB) and keeps peaks
 * under the ceiling with a soft knee, so every library sound plays at a
 * similar perceived volume without clipping.
 */
export function master(t: Track, trim = 0): Track {
  const d = t.data;
  // Remove DC and sub-sonic rumble first (loops: seamlessly).
  filter(d, t.rate, 'high', 25, 0.707, t.loop ? 2 : 1);
  const gain = 10 ** ((TARGET_DB + trim - loudness(d, t.rate)) / 20);
  const range = CEILING - KNEE;
  for (let i = 0; i < d.length; i++) {
    const x = d[i] * gain;
    const ax = Math.abs(x);
    d[i] = ax <= KNEE ? x : Math.sign(x) * (KNEE + range * Math.tanh((ax - KNEE) / range));
  }
  if (!t.loop) fadeEdges(d, t.rate, 0.002, 0.012);
  return t;
}
