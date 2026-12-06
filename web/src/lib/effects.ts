// Slide effects (confetti, rain, an earthquake, …): when a slide's effect
// plays, the particle scenes drawn on a canvas behind the slide content and
// the screen motions (shake, zoom). Pure logic, drawn and timed by
// components/SlideEffects.svelte, which owns the canvas, the animation
// frames, reduced motion and hidden tabs. The model is validated by the
// server (internal/model/effects.go; the lists are kept in step by a test).
//
// Safety rules: nothing flashes more than three times a second (fireworks
// bursts are spaced by FlashGuard, light changes are slow), the shake is a
// few pixels for at most a few seconds and never loops, and every scene is
// capped in particles.

export type EffectKind =
  | 'confetti' | 'fireworks' | 'rain' | 'snow' | 'bubbles' | 'earthquake'
  | 'lava' | 'spotlights' | 'sunshine' | 'leaves' | 'zoom_in' | 'zoom_out';
export type EffectWhen = 'start' | 'loop' | 'results' | 'close';
export type EffectIntensity = 'low' | 'medium' | 'high';

/** A slide's visual effect (model.SlideEffect). */
export interface SlideEffect {
  kind: EffectKind;
  when?: EffectWhen;
  intensity?: EffectIntensity;
  /** Seconds of a one-off effect (absent: the effect's own length). */
  duration?: number;
  /** Also on participants' phones (particle effects only). */
  phones?: boolean;
}

export const EFFECT_KINDS: EffectKind[] = ['confetti', 'fireworks', 'rain', 'snow', 'bubbles', 'earthquake', 'lava', 'spotlights', 'sunshine', 'leaves', 'zoom_in', 'zoom_out'];
export const EFFECT_TIMINGS: EffectWhen[] = ['start', 'loop', 'results', 'close'];
export const EFFECT_INTENSITIES: EffectIntensity[] = ['low', 'medium', 'high'];
export const MAX_EFFECT_DURATION = 20;
export const MAX_EARTHQUAKE_DURATION = 3;

/** Each effect's own length in ms (a one-off effect without a duration). */
const DEFAULT_MS: Record<EffectKind, number> = {
  confetti: 5000, fireworks: 6000, rain: 8000, snow: 8000, bubbles: 7000, earthquake: 1200,
  lava: 8000, spotlights: 8000, sunshine: 8000, leaves: 8000, zoom_in: 1400, zoom_out: 1400,
};

/** Effects that move the slide itself instead of drawing behind it. */
export function isMotion(kind: EffectKind): boolean {
  return kind === 'earthquake' || kind === 'zoom_in' || kind === 'zoom_out';
}

/** The timings the editor offers: results and close need a slide that takes answers; an earthquake never loops. */
export function timingsFor(kind: EffectKind, interactive: boolean): EffectWhen[] {
  return EFFECT_TIMINGS.filter((w) => (interactive || (w !== 'results' && w !== 'close')) && !(kind === 'earthquake' && w === 'loop'));
}

/** The longest duration the editor accepts, in seconds. */
export function maxDuration(kind: EffectKind): number {
  return kind === 'earthquake' ? MAX_EARTHQUAKE_DURATION : MAX_EFFECT_DURATION;
}

/** How long a one-off effect plays, in ms. */
export function durationMs(e: SlideEffect): number {
  const d = Math.floor(e.duration ?? 0);
  return d > 0 ? Math.min(d, maxDuration(e.kind)) * 1000 : DEFAULT_MS[e.kind];
}

/** The default length of a kind in whole seconds (the editor's placeholder). */
export function defaultSeconds(kind: EffectKind): number {
  return Math.max(1, Math.round(DEFAULT_MS[kind] / 1000));
}

/**
 * Cleans an effect the way the server does, for the editor: a timing the
 * slide cannot use becomes "start", a loop has no duration, an effect that
 * would move phone screens is never sent to phones.
 */
export function cleanEffect(e: SlideEffect | undefined, interactive: boolean): SlideEffect | undefined {
  if (!e || !EFFECT_KINDS.includes(e.kind)) return undefined;
  const when = e.when && timingsFor(e.kind, interactive).includes(e.when) ? e.when : 'start';
  const out: SlideEffect = { kind: e.kind, when, intensity: e.intensity && EFFECT_INTENSITIES.includes(e.intensity) ? e.intensity : 'medium' };
  const d = Math.floor(e.duration ?? 0);
  if (when !== 'loop' && d > 0) out.duration = Math.min(d, maxDuration(e.kind));
  if (e.phones && !isMotion(e.kind)) out.phones = true;
  return out;
}

// ---------- timing ----------

/** What a device knows about the live slide, on the server clock. */
export interface FxSnapshot {
  slide: string;
  active: boolean;
  /** The presenter turned effects off. */
  off: boolean;
  /** Results shown or the answer revealed. */
  results: boolean;
  /** Voting closed: locked, the countdown or the quiz time is over. */
  closed: boolean;
  /** When the slide opened (server ms). */
  slideAt?: number;
  /** Now (server ms). */
  now: number;
}

/** The live state a big screen passes with the slide (components/SlideStage.svelte). */
export interface FxStage {
  active?: boolean;
  off?: boolean;
  results?: boolean;
  closed?: boolean;
  slideAt?: number;
  /** Server time minus this device's time. */
  skew?: number;
  /** A quiz question's end (server ms). */
  deadline?: number;
}

/** What a device passes to the effect, from a frame's live state. */
export function fxState(st: { active: boolean; effects_off?: boolean; results_visible: boolean; revealed?: boolean; locked: boolean; slide_at?: number },
  timer: { expired?: boolean } | undefined, quiz: { started_at: number; deadline: number; revealed: boolean } | undefined, serverTime: number, now = Date.now()): FxStage {
  return {
    active: st.active,
    off: !!st.effects_off,
    results: st.results_visible || !!st.revealed || !!quiz?.revealed,
    closed: st.locked || !!timer?.expired,
    slideAt: st.slide_at,
    skew: serverTime - now,
    // A quiz without a time limit has its deadline at its start: no deadline.
    deadline: quiz && quiz.deadline > quiz.started_at ? quiz.deadline : undefined,
  };
}

/** One run of an effect. */
export interface FxPlay {
  id: number;
  loop: boolean;
  /** Length in ms (0 for a loop). */
  duration: number;
  /** Ms already over when the device starts it (it joined late). */
  offset: number;
  /** Server time it ends (Infinity for a loop). */
  until: number;
}

let playIds = 0;

/**
 * Decides when a slide's effect plays: once when the slide opens, the
 * results are shown or voting closes, or in a loop while the slide is
 * shown. Leaving the slide, a stopped session or the presenter's switch
 * stops it. A device that joins late plays only what is left of a
 * start effect; a change seen when the slide is first shown (results
 * already visible) never fires.
 */
export class FxDirector {
  private key = '';
  private results = false;
  private closed = false;
  private started = false;
  play: FxPlay | null = null;

  update(effect: SlideEffect | undefined, s: FxSnapshot): FxPlay | null {
    const key = s.slide + '|' + (effect ? JSON.stringify(effect) : '');
    if (key !== this.key) {
      this.key = key;
      this.play = null;
      this.started = false;
      this.results = s.results;
      this.closed = s.closed;
    }
    const rose = (now: boolean, before: boolean) => now && !before;
    const results = rose(s.results, this.results);
    const closed = rose(s.closed, this.closed);
    this.results = s.results;
    this.closed = s.closed;
    if (!effect || !s.active || s.off) {
      this.play = null;
      return null;
    }
    if (this.play && s.now >= this.play.until) this.play = null;
    const when = effect.when ?? 'start';
    const once = (offset: number) => {
      const duration = durationMs(effect);
      this.play = { id: ++playIds, loop: false, duration, offset, until: s.now - offset + duration };
    };
    if (when === 'loop') {
      if (!this.play) this.play = { id: ++playIds, loop: true, duration: 0, offset: 0, until: Infinity };
    } else if (when === 'start') {
      if (!this.started) {
        this.started = true;
        const age = Math.max(0, s.now - (s.slideAt ?? s.now));
        if (age < durationMs(effect)) once(age);
      }
    } else if ((when === 'results' && results) || (when === 'close' && closed)) {
      once(0);
    }
    return this.play;
  }
}

// ---------- random numbers ----------

/** A small seeded generator (mulberry32): the same seed draws the same scene. */
export function seeded(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

// ---------- flash safety ----------

/** Minimum time between two fireworks bursts (WCAG 2.3.1: at most three flashes a second). */
export const BURST_GAP = 500;

/** Spaces bright events so that no second holds more than three. */
export class FlashGuard {
  private last = -Infinity;
  times: number[] = [];
  constructor(private gap = BURST_GAP) {}
  allow(t: number): boolean {
    if (t - this.last < this.gap) return false;
    this.last = t;
    this.times.push(t);
    if (this.times.length > 32) this.times.shift();
    return true;
  }
}

/** The most events within any window of the given length (tests and checks). */
export function maxInWindow(times: number[], windowMs = 1000): number {
  const sorted = [...times].sort((a, b) => a - b);
  let best = 0;
  for (let i = 0, j = 0; i < sorted.length; i++) {
    while (sorted[i] - sorted[j] > windowMs) j++;
    best = Math.max(best, i - j + 1);
  }
  return best;
}

// ---------- screen motion ----------

export interface Motion {
  /** Offset in CSS pixels. */
  x: number;
  y: number;
  scale: number;
}

const SHAKE_PX: Record<EffectIntensity, number> = { low: 3, medium: 6, high: 10 };
const ZOOM: Record<EffectIntensity, number> = { low: 0.03, medium: 0.06, high: 0.1 };
/** A looping zoom breathes slowly: one in-and-out every 6 s. */
export const ZOOM_PERIOD = 6000;
export const MAX_SHAKE_PX = 10;

const ease = (p: number) => (p < 0.5 ? 2 * p * p : 1 - (-2 * p + 2) ** 2 / 2);

/**
 * The slide's motion at t ms into a run: a decaying shake of a few pixels,
 * a zoom in or out that settles back (or, at the slide's start, grows from
 * smaller/larger to the normal size), or a slow breathing zoom in a loop.
 * Null when the motion is over.
 */
export function motionAt(e: SlideEffect, t: number, duration: number, loop: boolean): Motion | null {
  const intensity = e.intensity ?? 'medium';
  if (e.kind === 'earthquake') {
    if (t >= duration) return null;
    const amp = SHAKE_PX[intensity] * (1 - t / duration) ** 1.5;
    const s = t / 1000;
    return {
      x: amp * (0.7 * Math.sin(2 * Math.PI * 6.3 * s) + 0.3 * Math.sin(2 * Math.PI * 11 * s + 0.4)),
      y: amp * 0.6 * Math.sin(2 * Math.PI * 7.7 * s + 1),
      scale: 1,
    };
  }
  if (e.kind !== 'zoom_in' && e.kind !== 'zoom_out') return null;
  const sign = e.kind === 'zoom_in' ? 1 : -1;
  const amp = ZOOM[intensity];
  if (loop) return { x: 0, y: 0, scale: 1 + sign * amp * 0.5 * (1 - Math.cos((2 * Math.PI * t) / ZOOM_PERIOD)) };
  if (t >= duration) return null;
  const p = t / duration;
  // At the slide's start the content arrives: from smaller (zoom in) or
  // larger (zoom out) to its size. Later it pulses in or out and back.
  if (e.when === undefined || e.when === 'start') return { x: 0, y: 0, scale: 1 - sign * amp * (1 - ease(p)) };
  return { x: 0, y: 0, scale: 1 + sign * amp * Math.sin(Math.PI * ease(p)) };
}

// ---------- particle scenes ----------

/** The subset of the canvas 2D context the scenes draw with. */
export interface Ctx {
  globalAlpha: number;
  fillStyle: string | CanvasGradient | CanvasPattern;
  strokeStyle: string | CanvasGradient | CanvasPattern;
  lineWidth: number;
  lineCap: CanvasLineCap;
  save(): void;
  restore(): void;
  clearRect(x: number, y: number, w: number, h: number): void;
  fillRect(x: number, y: number, w: number, h: number): void;
  beginPath(): void;
  closePath(): void;
  moveTo(x: number, y: number): void;
  lineTo(x: number, y: number): void;
  quadraticCurveTo(cx: number, cy: number, x: number, y: number): void;
  arc(x: number, y: number, r: number, a0: number, a1: number): void;
  ellipse(x: number, y: number, rx: number, ry: number, rot: number, a0: number, a1: number): void;
  fill(): void;
  stroke(): void;
  translate(x: number, y: number): void;
  rotate(a: number): void;
  createLinearGradient(x0: number, y0: number, x1: number, y1: number): CanvasGradient;
  createRadialGradient(x0: number, y0: number, r0: number, x1: number, y1: number, r1: number): CanvasGradient;
}

export type SceneKind = Exclude<EffectKind, 'earthquake' | 'zoom_in' | 'zoom_out'>;

export interface SceneOptions {
  kind: SceneKind;
  intensity?: EffectIntensity;
  /** Canvas size in device pixels. */
  width: number;
  height: number;
  loop: boolean;
  /** Ms of a one-off run. */
  duration: number;
  seed?: number;
  /** Theme colours (the stage's chart colours, primary, accent). */
  colors?: string[];
  /** Text colour of the theme (rain, snow outline). */
  ink?: string;
}

interface Particle {
  x: number; y: number; vx: number; vy: number;
  /** Size in device pixels. */
  r: number;
  /** Angle and its speed. */
  a: number; va: number;
  /** Phase for sway. */
  ph: number;
  c: string;
  age: number;
  /** Seconds to live (fireworks), Infinity otherwise. */
  life: number;
  /** A fireworks rocket (not yet burst). */
  rocket?: boolean;
}

const FALLBACK = ['#e4572e', '#29335c', '#f3a712', '#669bbc', '#a8c686', '#8e7dbe'];
/** Autumn colours for leaves and warm ones for lava (fixed, they mean something). */
const AUTUMN = ['#b5462b', '#d9822b', '#c99a2e', '#8a5a2b', '#6b8e23'];
const INTENSITY: Record<EffectIntensity, number> = { low: 0.5, medium: 1, high: 1.6 };
/** Particles at medium intensity on a 1280×720 canvas. */
const BASE_CAP: Record<SceneKind, number> = {
  confetti: 130, fireworks: 220, rain: 140, snow: 120, bubbles: 36, leaves: 34, lava: 7, spotlights: 3, sunshine: 12,
};
export const HARD_CAP = 400;

/** How many particles (or blobs, beams, rays) a scene may hold. */
export function particleCap(kind: SceneKind, intensity: EffectIntensity, width: number, height: number): number {
  const fixed = kind === 'lava' || kind === 'spotlights' || kind === 'sunshine';
  const area = fixed ? 1 : Math.min(1.5, Math.max(0.4, (width * height) / (1280 * 720)));
  return Math.max(1, Math.min(HARD_CAP, Math.round(BASE_CAP[kind] * INTENSITY[intensity] * area)));
}

/** Share of a one-off run during which new particles appear. */
const EMIT_SHARE: Partial<Record<SceneKind, number>> = { confetti: 0.45, fireworks: 0.75 };

/** A particle effect in motion: step it, then draw it. */
export class Scene {
  t = 0;
  parts: Particle[] = [];
  readonly cap: number;
  readonly guard = new FlashGuard();
  private rand: () => number;
  private carry = 0;
  private colors: string[];
  private ink: string;
  private s: number;
  private nextRocket = 0;
  /** Blob, beam or ray phases of the ambient scenes. */
  private phases: number[];

  constructor(readonly o: SceneOptions) {
    this.rand = seeded(o.seed ?? 1);
    this.cap = particleCap(o.kind, o.intensity ?? 'medium', o.width, o.height);
    this.colors = o.colors?.length ? o.colors : FALLBACK;
    this.ink = o.ink ?? '#6e7191';
    this.s = Math.max(0.5, Math.min(o.width, o.height) / 720);
    this.phases = Array.from({ length: this.cap }, () => this.rand() * Math.PI * 2);
  }

  /** The scene's size changed (a resize of the canvas). */
  resize(width: number, height: number) {
    this.o.width = width;
    this.o.height = height;
    this.s = Math.max(0.5, Math.min(width, height) / 720);
  }

  get emitting(): boolean {
    return this.o.loop || this.t < this.o.duration * (EMIT_SHARE[this.o.kind] ?? 0.8);
  }

  /** Over: a one-off run past its length with nothing left to draw. */
  done(): boolean {
    if (this.o.loop) return false;
    if (this.t >= this.o.duration + 4000) return true;
    return this.t >= this.o.duration && (this.ambient || this.parts.length === 0);
  }

  get ambient(): boolean {
    return this.o.kind === 'lava' || this.o.kind === 'spotlights' || this.o.kind === 'sunshine';
  }

  /** Overall opacity: fades in, and a one-off ambient scene fades out at its end. */
  envelope(): number {
    const fin = Math.min(1, this.t / 600);
    if (this.o.loop || !this.ambient) return fin;
    return Math.max(0, Math.min(fin, (this.o.duration - this.t) / 1000));
  }

  /** Advances the scene by dt ms (long gaps, such as a hidden tab, count as 50 ms). */
  step(dtMs: number) {
    const dt = Math.min(Math.max(dtMs, 0), 50) / 1000;
    this.t += dt * 1000;
    if (this.ambient) return;
    if (this.emitting) this.emit(dt);
    const { width: w, height: h, kind } = this.o;
    const s = this.s;
    const out: Particle[] = [];
    for (const p of this.parts) {
      p.age += dt;
      switch (kind) {
        case 'confetti':
          p.vy = Math.min(p.vy + 160 * s * dt, 260 * s);
          p.x += p.vx * dt + Math.sin(this.t / 330 + p.ph) * 30 * s * dt;
          p.y += p.vy * dt;
          p.a += p.va * dt;
          break;
        case 'fireworks':
          if (p.rocket) {
            p.y += p.vy * dt;
            if (p.age >= p.life && this.guard.allow(this.t)) {
              this.burst(p, out);
              continue;
            }
          } else {
            p.vx *= 1 - 0.9 * dt;
            p.vy = p.vy * (1 - 0.9 * dt) + 70 * s * dt;
            p.x += p.vx * dt;
            p.y += p.vy * dt;
          }
          break;
        case 'leaves':
          p.x += p.vx * dt + Math.sin(this.t / 700 + p.ph) * 40 * s * dt;
          p.y += p.vy * dt;
          p.a += p.va * dt;
          break;
        case 'snow':
          p.x += Math.sin(this.t / 900 + p.ph) * 16 * s * dt;
          p.y += p.vy * dt;
          break;
        case 'bubbles':
          p.x += Math.sin(this.t / 600 + p.ph) * 18 * s * dt;
          p.y += p.vy * dt;
          break;
        default: // rain
          p.x += p.vx * dt;
          p.y += p.vy * dt;
      }
      const gone = p.age > p.life || p.y > h + 40 * s || p.y < -60 * s || p.x < -80 * s || p.x > w + 80 * s;
      if (!gone || (p.rocket && p.age < p.life)) out.push(p);
    }
    this.parts = out;
  }

  /** Population a falling scene keeps: particles per second = cap / time to cross the screen. */
  private emit(dt: number) {
    const { width: w, height: h, kind } = this.o;
    const s = this.s;
    const r = this.rand;
    if (kind === 'fireworks') {
      // Rockets at a steady pace; bursts are spaced by the flash guard.
      const every = { low: 1500, medium: 1000, high: 700 }[this.o.intensity ?? 'medium'];
      if (this.t >= this.nextRocket && this.parts.length < this.cap - 40) {
        this.nextRocket = this.t + every * (0.8 + r() * 0.4);
        const life = 0.9 + r() * 0.5;
        const rise = h * (0.45 + r() * 0.3);
        this.parts.push({ x: w * (0.12 + r() * 0.76), y: h + 4, vx: 0, vy: -rise / life, r: 2.4 * s, a: 0, va: 0, ph: 0, c: this.colors[Math.floor(r() * this.colors.length)], age: 0, life, rocket: true });
      }
      return;
    }
    const speed: Record<string, number> = { confetti: 170, rain: 850, snow: 50, bubbles: 65, leaves: 70 };
    const cross = (h / s) / speed[kind];
    this.carry += (this.cap / cross) * dt;
    while (this.carry >= 1) {
      this.carry -= 1;
      if (this.parts.length >= this.cap) {
        this.carry = 0;
        break;
      }
      const c = this.colors[Math.floor(r() * this.colors.length)];
      const base = { a: r() * Math.PI * 2, ph: r() * Math.PI * 2, age: 0, life: Infinity, c };
      if (kind === 'confetti') this.parts.push({ ...base, x: r() * w, y: -10 * s, vx: (r() - 0.5) * 70 * s, vy: (60 + r() * 120) * s, r: (6 + r() * 5) * s, va: (r() - 0.5) * 9 });
      else if (kind === 'rain') this.parts.push({ ...base, x: r() * (w + h * 0.15) - h * 0.15, y: -30 * s, vx: 120 * s, vy: (750 + r() * 250) * s, r: (14 + r() * 12) * s, va: 0, c: this.ink });
      else if (kind === 'snow') this.parts.push({ ...base, x: r() * w, y: -8 * s, vx: 0, vy: (30 + r() * 45) * s, r: (1.6 + r() * 2.8) * s, va: 0 });
      else if (kind === 'bubbles') this.parts.push({ ...base, x: r() * w, y: h + 24 * s, vx: 0, vy: -(40 + r() * 55) * s, r: (7 + r() * 15) * s, va: 0 });
      else this.parts.push({ ...base, x: r() * w, y: -20 * s, vx: (r() - 0.3) * 30 * s, vy: (45 + r() * 45) * s, r: (9 + r() * 7) * s, va: (r() - 0.5) * 2.4, c: AUTUMN[Math.floor(r() * AUTUMN.length)] });
    }
  }

  private burst(rocket: Particle, out: Particle[]) {
    const n = Math.min({ low: 30, medium: 48, high: 64 }[this.o.intensity ?? 'medium'], this.cap - this.parts.length);
    const r = this.rand;
    for (let i = 0; i < n; i++) {
      const a = (i / n) * Math.PI * 2 + r() * 0.2;
      const v = (70 + r() * 110) * this.s;
      out.push({ x: rocket.x, y: rocket.y, vx: Math.cos(a) * v, vy: Math.sin(a) * v, r: (1.6 + r() * 1.2) * this.s, a: 0, va: 0, ph: 0, c: rocket.c, age: 0, life: 1.1 + r() * 0.6 });
    }
  }

  /** Runs the scene forward to t ms in fixed steps (a late join, a still frame). */
  advance(toMs: number) {
    const target = Math.min(toMs, this.t + 8000);
    while (this.t < target) this.step(Math.min(50, target - this.t));
  }

  draw(ctx: Ctx) {
    const { width: w, height: h, kind } = this.o;
    ctx.clearRect(0, 0, w, h);
    const env = this.envelope();
    if (env <= 0) return;
    ctx.save();
    ctx.globalAlpha = env;
    if (kind === 'lava') this.drawLava(ctx);
    else if (kind === 'spotlights') this.drawSpotlights(ctx);
    else if (kind === 'sunshine') this.drawSunshine(ctx);
    else for (const p of this.parts) this.drawParticle(ctx, p, env);
    ctx.restore();
  }

  private drawParticle(ctx: Ctx, p: Particle, env: number) {
    const kind = this.o.kind;
    const s = this.s;
    if (kind === 'confetti') {
      ctx.save();
      ctx.translate(p.x, p.y);
      ctx.rotate(p.a);
      ctx.fillStyle = p.c;
      // A flat strip that flutters: its height follows the turn.
      ctx.fillRect(-p.r / 2, -p.r / 4, p.r, (p.r / 2) * Math.max(0.15, Math.abs(Math.cos(p.a * 1.7 + p.ph))));
      ctx.restore();
    } else if (kind === 'fireworks') {
      ctx.globalAlpha = env * (p.rocket ? 0.9 : Math.max(0, 1 - p.age / p.life));
      ctx.fillStyle = p.c;
      ctx.beginPath();
      ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2);
      ctx.fill();
      if (p.rocket) {
        ctx.strokeStyle = p.c;
        ctx.lineWidth = 1.5 * s;
        ctx.beginPath();
        ctx.moveTo(p.x, p.y);
        ctx.lineTo(p.x, p.y + 14 * s);
        ctx.stroke();
      }
    } else if (kind === 'rain') {
      ctx.globalAlpha = env * 0.45;
      ctx.strokeStyle = p.c;
      ctx.lineWidth = 1.4 * s;
      ctx.lineCap = 'round';
      ctx.beginPath();
      ctx.moveTo(p.x, p.y);
      ctx.lineTo(p.x - (p.vx / p.vy) * p.r, p.y - p.r);
      ctx.stroke();
    } else if (kind === 'snow') {
      ctx.globalAlpha = env * 0.9;
      ctx.fillStyle = '#ffffff';
      ctx.strokeStyle = this.ink;
      ctx.lineWidth = 0.6 * s;
      ctx.beginPath();
      ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
    } else if (kind === 'bubbles') {
      ctx.globalAlpha = env * 0.6;
      ctx.strokeStyle = p.c;
      ctx.lineWidth = 1.6 * s;
      ctx.beginPath();
      ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2);
      ctx.stroke();
      ctx.beginPath();
      ctx.arc(p.x - p.r * 0.35, p.y - p.r * 0.35, p.r * 0.22, 0, Math.PI * 2);
      ctx.fillStyle = '#ffffff';
      ctx.fill();
    } else {
      // A leaf: two curves meeting at the tip, and a midrib.
      ctx.save();
      ctx.translate(p.x, p.y);
      ctx.rotate(p.a);
      ctx.globalAlpha = env * 0.9;
      ctx.fillStyle = p.c;
      ctx.beginPath();
      ctx.moveTo(-p.r, 0);
      ctx.quadraticCurveTo(0, -p.r * 0.75, p.r, 0);
      ctx.quadraticCurveTo(0, p.r * 0.75, -p.r, 0);
      ctx.closePath();
      ctx.fill();
      ctx.strokeStyle = 'rgba(60, 35, 15, 0.55)';
      ctx.lineWidth = 0.8 * s;
      ctx.beginPath();
      ctx.moveTo(-p.r * 1.25, 0);
      ctx.lineTo(p.r * 0.8, 0);
      ctx.stroke();
      ctx.restore();
    }
  }

  /** Lava: a warm glow along the bottom and blobs that rise and sink slowly, as in a lava lamp. */
  private drawLava(ctx: Ctx) {
    const { width: w, height: h } = this.o;
    const t = this.t / 1000;
    const band = h * 0.2;
    const glow = ctx.createLinearGradient(0, h - band * 1.3, 0, h);
    glow.addColorStop(0, 'rgba(255, 94, 58, 0)');
    glow.addColorStop(1, 'rgba(232, 72, 34, 0.32)');
    ctx.fillStyle = glow;
    ctx.fillRect(0, h - band * 1.3, w, band * 1.3);
    for (let i = 0; i < this.cap; i++) {
      const ph = this.phases[i];
      const rad = Math.min(w, h) * (0.05 + 0.04 * ((i * 7) % 5) / 4);
      const x = ((i + 0.5) / this.cap) * w + Math.sin(t * 0.21 + ph) * w * 0.03;
      const y = h - band * (0.25 + 0.75 * (0.5 + 0.5 * Math.sin(t * (0.35 + (i % 3) * 0.08) + ph)));
      const g = ctx.createRadialGradient(x, y, rad * 0.1, x, y, rad);
      g.addColorStop(0, 'rgba(255, 196, 92, 0.55)');
      g.addColorStop(0.6, 'rgba(240, 92, 40, 0.4)');
      g.addColorStop(1, 'rgba(200, 50, 30, 0)');
      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.ellipse(x, y, rad, rad * (0.85 + 0.15 * Math.sin(t * 0.9 + ph)), 0, 0, Math.PI * 2);
      ctx.fill();
    }
  }

  /** Spotlights: soft beams from below that sweep slowly, as if searching. */
  private drawSpotlights(ctx: Ctx) {
    const { width: w, height: h } = this.o;
    const t = this.t / 1000;
    const len = Math.hypot(w, h) * 0.95;
    for (let i = 0; i < this.cap; i++) {
      const ox = ((i + 1) / (this.cap + 1)) * w;
      const oy = h + 10;
      const a = -Math.PI / 2 + Math.sin(t * (0.45 + i * 0.12) + this.phases[i]) * 0.55;
      const half = 0.11;
      const g = ctx.createLinearGradient(ox, oy, ox + Math.cos(a) * len, oy + Math.sin(a) * len);
      g.addColorStop(0, 'rgba(255, 244, 214, 0.22)');
      g.addColorStop(1, 'rgba(255, 244, 214, 0)');
      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.moveTo(ox, oy);
      ctx.lineTo(ox + Math.cos(a - half) * len, oy + Math.sin(a - half) * len);
      ctx.lineTo(ox + Math.cos(a + half) * len, oy + Math.sin(a + half) * len);
      ctx.closePath();
      ctx.fill();
    }
  }

  /** Sunshine: a warm glow in the top corner with rays that turn slowly. */
  private drawSunshine(ctx: Ctx) {
    const { width: w, height: h } = this.o;
    const t = this.t / 1000;
    const ox = w * 0.06;
    const oy = -h * 0.06;
    const len = Math.hypot(w, h) * 0.9;
    const n = this.cap;
    const turn = Math.sin(t * 0.25) * 0.08;
    for (let i = 0; i < n; i++) {
      const a = (i + 0.5) * (Math.PI / 2 / n) + turn;
      const half = (Math.PI / 2 / n) * (i % 2 ? 0.22 : 0.32);
      const g = ctx.createLinearGradient(ox, oy, ox + Math.cos(a) * len, oy + Math.sin(a) * len);
      g.addColorStop(0, 'rgba(255, 214, 102, 0.26)');
      g.addColorStop(1, 'rgba(255, 214, 102, 0)');
      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.moveTo(ox, oy);
      ctx.lineTo(ox + Math.cos(a - half) * len, oy + Math.sin(a - half) * len);
      ctx.lineTo(ox + Math.cos(a + half) * len, oy + Math.sin(a + half) * len);
      ctx.closePath();
      ctx.fill();
    }
    const r = Math.min(w, h) * 0.28;
    const sun = ctx.createRadialGradient(ox, oy, 0, ox, oy, r);
    sun.addColorStop(0, 'rgba(255, 226, 130, 0.6)');
    sun.addColorStop(1, 'rgba(255, 214, 102, 0)');
    ctx.fillStyle = sun;
    ctx.beginPath();
    ctx.arc(ox, oy, r, 0, Math.PI * 2);
    ctx.fill();
  }
}

/** A still picture of a scene, for reduced motion: the scene a moment after it began. */
export function stillScene(o: SceneOptions): Scene {
  const sc = new Scene({ ...o, loop: true });
  sc.advance(o.kind === 'fireworks' ? 2600 : 2200);
  return sc;
}

/** The theme colours for a scene, read from the stage's custom properties. */
export function themeColors(read: (name: string) => string): { colors: string[]; ink: string } {
  const colors = ['--chart-1', '--chart-2', '--chart-3', '--chart-4', '--chart-5', '--chart-6', '--primary', '--accent']
    .map((n) => read(n).trim())
    .filter((c) => c !== '');
  return { colors: colors.length ? colors : FALLBACK, ink: read('--muted').trim() || '#6e7191' };
}
