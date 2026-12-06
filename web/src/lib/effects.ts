// Slide effects (confetti, rain, an earthquake, a typewriter title, …): when
// a slide's effect plays, the particle and light scenes drawn on a canvas
// behind the slide content, the screen motions (shake, zoom, a slide-in)
// and the title effects (typewriter, heartbeat). Pure logic, drawn and timed by
// components/SlideEffects.svelte, which owns the canvas, the animation
// frames, reduced motion and hidden tabs. The model is validated by the
// server (internal/model/effects.go; the lists are kept in step by a test).
//
// Safety rules: nothing flashes more than three times a second (fireworks
// bursts and lightning strikes are spaced by FlashGuard, light changes are
// slow and low in contrast), the shake is a few pixels for at most a few
// seconds and never loops, and every scene is capped in particles.

import { DEFAULT_REACTIONS, reactionChar } from './reactions';

export type EffectKind =
  | 'confetti' | 'fireworks' | 'rain' | 'snow' | 'bubbles' | 'earthquake'
  | 'lava' | 'spotlights' | 'sunshine' | 'leaves' | 'zoom_in' | 'zoom_out'
  | 'hearts' | 'balloons' | 'streamers' | 'sparkles' | 'emoji' | 'lightning' | 'fog'
  | 'petals' | 'aurora' | 'bokeh' | 'sweep' | 'drumroll' | 'typewriter' | 'reveal' | 'heartbeat';
export type EffectWhen = 'start' | 'loop' | 'results' | 'close';
export type EffectIntensity = 'low' | 'medium' | 'high';
/** Colours of the effects that draw in colour (absent: the effect's own). */
export type EffectPalette = 'theme' | 'brand' | 'warm' | 'cool';
/** Where the wind blows rain, snow, leaves, petals and fog (absent: calm). */
export type EffectWind = 'left' | 'right';

/** A slide's visual effect (model.SlideEffect). */
export interface SlideEffect {
  kind: EffectKind;
  when?: EffectWhen;
  intensity?: EffectIntensity;
  /** Seconds of a one-off effect (absent: the effect's own length). */
  duration?: number;
  /** Also on participants' phones (particle effects only). */
  phones?: boolean;
  /** Colours (kinds in PALETTE_KINDS). */
  palette?: EffectPalette;
  /** Wind direction (kinds in WIND_KINDS). */
  wind?: EffectWind;
}

export const EFFECT_KINDS: EffectKind[] = ['confetti', 'fireworks', 'rain', 'snow', 'bubbles', 'earthquake', 'lava', 'spotlights', 'sunshine', 'leaves', 'zoom_in', 'zoom_out',
  'hearts', 'balloons', 'streamers', 'sparkles', 'emoji', 'lightning', 'fog', 'petals', 'aurora', 'bokeh', 'sweep', 'drumroll', 'typewriter', 'reveal', 'heartbeat'];
export const EFFECT_TIMINGS: EffectWhen[] = ['start', 'loop', 'results', 'close'];
export const EFFECT_INTENSITIES: EffectIntensity[] = ['low', 'medium', 'high'];
export const EFFECT_PALETTES: EffectPalette[] = ['theme', 'brand', 'warm', 'cool'];
export const EFFECT_WINDS: EffectWind[] = ['left', 'right'];
/** The kinds whose colours can be chosen (as effectsWithPalette on the server). */
export const PALETTE_KINDS: EffectKind[] = ['confetti', 'fireworks', 'bubbles', 'leaves', 'hearts', 'balloons', 'streamers', 'sparkles', 'petals', 'aurora', 'bokeh', 'sweep'];
/** The kinds the wind can carry (as effectsWithWind). */
export const WIND_KINDS: EffectKind[] = ['rain', 'snow', 'leaves', 'petals', 'fog'];
/** The kinds that play once only (as effectsNoLoop). */
export const NO_LOOP_KINDS: EffectKind[] = ['earthquake', 'typewriter', 'reveal'];
export const MAX_EFFECT_DURATION = 20;
export const MAX_EARTHQUAKE_DURATION = 3;

/** The picker's categories, in order; every kind is in exactly one. */
export const EFFECT_GROUPS: { id: string; kinds: EffectKind[] }[] = [
  { id: 'celebration', kinds: ['confetti', 'fireworks', 'hearts', 'balloons', 'streamers', 'sparkles', 'emoji'] },
  { id: 'weather', kinds: ['rain', 'snow', 'lightning', 'fog', 'sunshine'] },
  { id: 'nature', kinds: ['leaves', 'petals', 'bubbles', 'lava'] },
  { id: 'light', kinds: ['spotlights', 'sweep', 'aurora', 'bokeh', 'drumroll'] },
  { id: 'motion', kinds: ['earthquake', 'zoom_in', 'zoom_out', 'reveal'] },
  { id: 'text', kinds: ['typewriter', 'heartbeat'] },
];

/** Each effect's own length in ms (a one-off effect without a duration). */
const DEFAULT_MS: Record<EffectKind, number> = {
  confetti: 5000, fireworks: 6000, rain: 8000, snow: 8000, bubbles: 7000, earthquake: 1200,
  lava: 8000, spotlights: 8000, sunshine: 8000, leaves: 8000, zoom_in: 1400, zoom_out: 1400,
  hearts: 6000, balloons: 7000, streamers: 5000, sparkles: 6000, emoji: 6000, lightning: 8000, fog: 10000,
  petals: 8000, aurora: 10000, bokeh: 8000, sweep: 8000, drumroll: 4000, typewriter: 2000, reveal: 1200, heartbeat: 3600,
};

/** Effects that move the slide itself instead of drawing behind it. */
export function isMotion(kind: EffectKind): boolean {
  return kind === 'earthquake' || kind === 'zoom_in' || kind === 'zoom_out' || kind === 'reveal';
}

/** Effects on the slide's title (a typewriter, a heartbeat). */
export function isText(kind: EffectKind): boolean {
  return kind === 'typewriter' || kind === 'heartbeat';
}

/** Effects on the slide content rather than a canvas behind it: big screen only, never on phones (as model.EffectOnContent). */
export function onContent(kind: EffectKind): boolean {
  return isMotion(kind) || isText(kind);
}

/** The timings the editor offers: results and close need a slide that takes answers; a shake or a reveal never loops. */
export function timingsFor(kind: EffectKind, interactive: boolean): EffectWhen[] {
  return EFFECT_TIMINGS.filter((w) => (interactive || (w !== 'results' && w !== 'close')) && !(NO_LOOP_KINDS.includes(kind) && w === 'loop'));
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
  if (e.phones && !onContent(e.kind)) out.phones = true;
  if (e.palette && EFFECT_PALETTES.includes(e.palette) && PALETTE_KINDS.includes(e.kind)) out.palette = e.palette;
  if (e.wind && EFFECT_WINDS.includes(e.wind) && WIND_KINDS.includes(e.kind)) out.wind = e.wind;
  return out;
}

// ---------- timing ----------

/** An effect the presenter played on demand (the frame's effect_play). */
export interface FxPlayNow {
  /** Grows with every play: each is started once. */
  seq: number;
  /** The slide it was played on. */
  slide: string;
  /** When it was played (server ms). */
  at: number;
  effect: SlideEffect;
}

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
  /** The last effect played on demand. */
  play?: FxPlayNow;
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
  /** The last effect played on demand. */
  play?: FxPlayNow;
}

/** What a device passes to the effect, from a frame's live state. */
export function fxState(st: { active: boolean; effects_off?: boolean; results_visible: boolean; revealed?: boolean; locked: boolean; slide_at?: number; effect_play?: FxPlayNow },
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
    ...(st.effect_play ? { play: st.effect_play } : {}),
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
  /** The effect this run plays: the slide's, or one played on demand. */
  effect: SlideEffect;
  /** Played on demand by the presenter. */
  demand?: boolean;
}

let playIds = 0;

/**
 * Decides when a slide's effect plays: once when the slide opens, the
 * results are shown or voting closes, or in a loop while the slide is
 * shown. Leaving the slide, a stopped session or the presenter's switch
 * stops it. A device that joins late plays only what is left of a
 * start effect; a change seen when the slide is first shown (results
 * already visible) never fires. An effect the presenter plays on demand
 * runs once over whatever plays (a loop resumes after it); a device that
 * sees it late plays only what is left.
 */
export class FxDirector {
  private key = '';
  private results = false;
  private closed = false;
  private started = false;
  private seq = -1;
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
    const demand = s.play && s.play.slide === s.slide && s.play.seq !== this.seq ? s.play : undefined;
    if (s.play) this.seq = s.play.seq;
    if (!s.active || s.off) {
      this.play = null;
      return null;
    }
    if (this.play && s.now >= this.play.until) this.play = null;
    const once = (e: SlideEffect, offset: number, now = false) => {
      const duration = durationMs(e);
      this.play = { id: ++playIds, loop: false, duration, offset, until: s.now - offset + duration, effect: e, ...(now ? { demand: true } : {}) };
    };
    if (effect) {
      const when = effect.when ?? 'start';
      if (when === 'loop') {
        if (!this.play) this.play = { id: ++playIds, loop: true, duration: 0, offset: 0, until: Infinity, effect };
      } else if (when === 'start') {
        if (!this.started) {
          this.started = true;
          const age = Math.max(0, s.now - (s.slideAt ?? s.now));
          if (age < durationMs(effect)) once(effect, age);
        }
      } else if ((when === 'results' && results) || (when === 'close' && closed)) {
        once(effect, 0);
      }
    } else if (this.play && !this.play.demand) {
      this.play = null;
    }
    if (demand) {
      const age = Math.max(0, s.now - demand.at);
      if (age < durationMs(demand.effect)) once(demand.effect, age, true);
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

/** A title effect: how much of the title is still hidden (from its end) and its size. */
export interface TitleMotion {
  /** Share of the title hidden from its end, 0 (all shown) to 1. */
  clip: number;
  scale: number;
}

export interface Motion {
  /** Offset in CSS pixels. */
  x: number;
  y: number;
  scale: number;
  /** Opacity of the slide content (a reveal), absent: 1. */
  opacity?: number;
  /** An effect on the slide's title. */
  title?: TitleMotion;
}

const SHAKE_PX: Record<EffectIntensity, number> = { low: 3, medium: 6, high: 10 };
const ZOOM: Record<EffectIntensity, number> = { low: 0.03, medium: 0.06, high: 0.1 };
/** How far the content slides in (CSS pixels). */
const REVEAL_PX: Record<EffectIntensity, number> = { low: 16, medium: 32, high: 48 };
/** How much the title grows on a heartbeat. */
const BEAT: Record<EffectIntensity, number> = { low: 0.03, medium: 0.05, high: 0.08 };
/** A looping zoom breathes slowly: one in-and-out every 6 s. */
export const ZOOM_PERIOD = 6000;
/** A heartbeat: a double beat every 1.2 s (50 a minute, calm). */
export const BEAT_PERIOD = 1200;
/** The typewriter shows the title in this many steps. */
export const TYPE_STEPS = 24;
export const MAX_SHAKE_PX = 10;

const ease = (p: number) => (p < 0.5 ? 2 * p * p : 1 - (-2 * p + 2) ** 2 / 2);
/** A soft bump: 0 outside [0, w), a half sine inside. */
const bump = (u: number, w: number) => (u >= 0 && u < w ? Math.sin((Math.PI * u) / w) : 0);

/**
 * The slide's motion at t ms into a run: a decaying shake of a few pixels,
 * a zoom in or out that settles back (or, at the slide's start, grows from
 * smaller/larger to the normal size), or a slow breathing zoom in a loop;
 * the content sliding in, the title typed out or beating like a heart.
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
  if (e.kind === 'reveal') {
    if (loop || t >= duration) return null;
    const p = ease(Math.max(0, t) / duration);
    return { x: 0, y: REVEAL_PX[intensity] * (1 - p), scale: 1, opacity: p };
  }
  if (e.kind === 'typewriter') {
    if (loop || t >= duration) return null;
    // Typed in the first 85 % of the run, then shown whole.
    const shown = Math.min(1, Math.floor((Math.max(0, t) / (duration * 0.85)) * TYPE_STEPS) / TYPE_STEPS);
    return { x: 0, y: 0, scale: 1, title: { clip: 1 - shown, scale: 1 } };
  }
  if (e.kind === 'heartbeat') {
    if (!loop && t >= duration) return null;
    const u = (Math.max(0, t) % BEAT_PERIOD) / BEAT_PERIOD;
    return { x: 0, y: 0, scale: 1, title: { clip: 0, scale: 1 + BEAT[intensity] * (bump(u, 0.14) + 0.7 * bump(u - 0.24, 0.14)) } };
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

/** The CSS custom properties a title effect sets on the stage content (components/SlideStage.svelte). */
export function titleVars(m: Motion | null): Record<string, string> | undefined {
  if (!m?.title) return undefined;
  return { '--fx-title-clip': `${(m.title.clip * 100).toFixed(2)}%`, '--fx-title-scale': m.title.scale.toFixed(4) };
}

// ---------- particle scenes ----------

/** The subset of the canvas 2D context the scenes draw with. */
export interface Ctx {
  globalAlpha: number;
  fillStyle: string | CanvasGradient | CanvasPattern;
  strokeStyle: string | CanvasGradient | CanvasPattern;
  lineWidth: number;
  lineCap: CanvasLineCap;
  font: string;
  textAlign: CanvasTextAlign;
  textBaseline: CanvasTextBaseline;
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
  fillText(text: string, x: number, y: number): void;
  translate(x: number, y: number): void;
  rotate(a: number): void;
  scale(x: number, y: number): void;
  createLinearGradient(x0: number, y0: number, x1: number, y1: number): CanvasGradient;
  createRadialGradient(x0: number, y0: number, r0: number, x1: number, y1: number, r1: number): CanvasGradient;
}

export type SceneKind = Exclude<EffectKind, 'earthquake' | 'zoom_in' | 'zoom_out' | 'reveal' | 'typewriter' | 'heartbeat'>;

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
  /** Theme colours (the stage's chart colours, primary, accent), or the chosen palette's. */
  colors?: string[];
  /** A palette was chosen: colors replace the effect's own colours. */
  palette?: EffectPalette;
  /** Where the wind blows. */
  wind?: EffectWind;
  /** Text colour of the theme (rain, snow outline). */
  ink?: string;
  /** The characters of an emoji rain (the slide's reaction emoji). */
  emoji?: string[];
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
  /** Seconds to live (fireworks, sparkles), Infinity otherwise. */
  life: number;
  /** A fireworks rocket (not yet burst). */
  rocket?: boolean;
}

const FALLBACK = ['#e4572e', '#29335c', '#f3a712', '#669bbc', '#a8c686', '#8e7dbe'];
/** Autumn colours for leaves and warm ones for lava (fixed, they mean something). */
const AUTUMN = ['#b5462b', '#d9822b', '#c99a2e', '#8a5a2b', '#6b8e23'];
/** The effects' own colours, used unless a palette is chosen. */
const HEARTS = ['#e63946', '#ff6b8b', '#c9184a', '#ff8fab', '#d63384'];
const PETALS = ['#f7c6d9', '#f4a6c1', '#fbd3e0', '#e993b5', '#fde4ec'];
const AURORA = ['#3ddc97', '#4cc9f0', '#7b6cf6', '#2ec4b6'];
/** The fixed palettes. */
export const WARM = ['#e4572e', '#f3a712', '#d1495b', '#ff8c42', '#c9184a', '#ffb703'];
export const COOL = ['#277da1', '#4cc9f0', '#577590', '#43aa8b', '#7b6cf6', '#90e0ef'];
const OWN: Partial<Record<SceneKind, string[]>> = { leaves: AUTUMN, hearts: HEARTS, petals: PETALS, aurora: AURORA };
/** The emoji of an emoji rain without a set. */
export const DEFAULT_EMOJI = DEFAULT_REACTIONS.map(reactionChar);
const EMOJI_FONT = '"Apple Color Emoji", "Segoe UI Emoji", "Noto Color Emoji", system-ui, sans-serif';

const INTENSITY: Record<EffectIntensity, number> = { low: 0.5, medium: 1, high: 1.6 };
/** Particles at medium intensity on a 1280×720 canvas. */
const BASE_CAP: Record<SceneKind, number> = {
  confetti: 130, fireworks: 220, rain: 140, snow: 120, bubbles: 36, leaves: 34, lava: 7, spotlights: 3, sunshine: 12,
  hearts: 40, balloons: 22, streamers: 60, sparkles: 50, emoji: 36, lightning: 90, petals: 40,
  fog: 9, aurora: 4, bokeh: 18, sweep: 2, drumroll: 1,
};
export const HARD_CAP = 400;
/** Scenes drawn from a few fixed shapes (blobs, beams, rays, bands) rather than particles. */
const AMBIENT: SceneKind[] = ['lava', 'spotlights', 'sunshine', 'fog', 'aurora', 'bokeh', 'sweep', 'drumroll'];

/** How many particles (or blobs, beams, rays) a scene may hold. */
export function particleCap(kind: SceneKind, intensity: EffectIntensity, width: number, height: number): number {
  const fixed = AMBIENT.includes(kind);
  const area = fixed ? 1 : Math.min(1.5, Math.max(0.4, (width * height) / (1280 * 720)));
  return Math.max(1, Math.min(HARD_CAP, Math.round(BASE_CAP[kind] * INTENSITY[intensity] * area)));
}

/** Share of a one-off run during which new particles appear. */
const EMIT_SHARE: Partial<Record<SceneKind, number>> = { confetti: 0.45, fireworks: 0.75, emoji: 0.7, streamers: 0.5 };
/** Speed (px/s at 720 px) at which falling or rising particles cross the screen. */
const SPEED: Partial<Record<SceneKind, number>> = { confetti: 170, rain: 850, snow: 50, bubbles: 65, leaves: 70, hearts: 70, balloons: 55, streamers: 130, emoji: 110, lightning: 850, petals: 60 };
/** Lightning strikes are at least this far apart (well under three flashes a second). */
export const STRIKE_GAP = 1000;
/** The brightest a lightning flash lightens the slide (low contrast). */
export const MAX_FLASH_ALPHA = 0.12;
const FLASH_MS = 350;

/** A particle effect in motion: step it, then draw it. */
export class Scene {
  t = 0;
  parts: Particle[] = [];
  readonly cap: number;
  readonly guard: FlashGuard;
  /** A still picture (reduced motion): no flash, a faint bolt. */
  still = false;
  private rand: () => number;
  private carry = 0;
  private colors: string[];
  private ink: string;
  private s: number;
  private nextRocket = 0;
  /** -1 left, 1 right, 0 calm. */
  private windX: number;
  /** Blob, beam or ray phases of the ambient scenes. */
  private phases: number[];
  /** More fixed numbers of the ambient scenes (positions, sizes). */
  private seeds: number[];
  private emoji: string[];
  /** The current lightning bolt: its points (shares of the canvas) and when it struck. */
  bolt: { pts: [number, number][]; at: number } | null = null;
  private nextStrike = 900;

  constructor(readonly o: SceneOptions) {
    this.rand = seeded(o.seed ?? 1);
    this.cap = particleCap(o.kind, o.intensity ?? 'medium', o.width, o.height);
    this.guard = new FlashGuard(o.kind === 'lightning' ? STRIKE_GAP : BURST_GAP);
    const own = OWN[o.kind];
    this.colors = own && !o.palette ? own : o.colors?.length ? o.colors : FALLBACK;
    this.ink = o.ink ?? '#6e7191';
    this.s = Math.max(0.5, Math.min(o.width, o.height) / 720);
    this.windX = o.wind === 'left' ? -1 : o.wind === 'right' ? 1 : 0;
    this.phases = Array.from({ length: this.cap }, () => this.rand() * Math.PI * 2);
    const more = seeded(((o.seed ?? 1) ^ 0x5bd1e995) >>> 0);
    this.seeds = AMBIENT.includes(o.kind) ? Array.from({ length: this.cap * 3 }, more) : [];
    this.emoji = o.emoji?.filter((c) => c !== '').slice(0, 8) ?? [];
    if (!this.emoji.length) this.emoji = DEFAULT_EMOJI;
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
    return AMBIENT.includes(this.o.kind);
  }

  /** Overall opacity: fades in, and a one-off ambient scene fades out at its end. */
  envelope(): number {
    const fin = Math.min(1, this.t / 600);
    if (this.o.loop || !this.ambient) return fin;
    return Math.max(0, Math.min(fin, (this.o.duration - this.t) / 1000));
  }

  /** How much a lightning flash lightens the slide now (0 when none, never in a still picture). */
  flashAlpha(): number {
    if (this.still || !this.bolt) return 0;
    const age = this.t - this.bolt.at;
    return age >= 0 && age < FLASH_MS ? MAX_FLASH_ALPHA * (1 - age / FLASH_MS) : 0;
  }

  /** Advances the scene by dt ms (long gaps, such as a hidden tab, count as 50 ms). */
  step(dtMs: number) {
    const dt = Math.min(Math.max(dtMs, 0), 50) / 1000;
    this.t += dt * 1000;
    if (this.ambient) return;
    if (this.emitting) this.emit(dt);
    if (this.o.kind === 'lightning') this.strike();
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
        case 'petals':
          p.x += p.vx * dt + Math.sin(this.t / (kind === 'petals' ? 500 : 700) + p.ph) * 40 * s * dt;
          p.y += p.vy * dt;
          p.a += p.va * dt;
          break;
        case 'snow':
          p.x += p.vx * dt + Math.sin(this.t / 900 + p.ph) * 16 * s * dt;
          p.y += p.vy * dt;
          break;
        case 'bubbles':
        case 'hearts':
        case 'balloons':
          p.x += Math.sin(this.t / (kind === 'balloons' ? 1100 : 600) + p.ph) * 18 * s * dt;
          p.y += p.vy * dt;
          break;
        case 'streamers':
        case 'emoji':
          p.x += p.vx * dt + Math.sin(this.t / 800 + p.ph) * 20 * s * dt;
          p.y += p.vy * dt;
          p.a += p.va * dt;
          break;
        case 'sparkles':
          break;
        default: // rain, lightning
          p.x += p.vx * dt;
          p.y += p.vy * dt;
      }
      const side = 80 * s + (this.windX ? h * 0.6 : h * 0.15);
      const gone = p.age > p.life || p.y > h + 40 * s || p.y < -60 * s || p.x < -side || p.x > w + side;
      if (!gone || (p.rocket && p.age < p.life)) out.push(p);
    }
    this.parts = out;
  }

  /** A lightning strike now and then, spaced by the flash guard; none once a one-off run stops emitting. */
  private strike() {
    if (!this.emitting || this.t < this.nextStrike) return;
    const every = { low: 5000, medium: 3500, high: 2500 }[this.o.intensity ?? 'medium'];
    this.nextStrike = this.t + every * (0.7 + this.rand() * 0.6);
    if (this.guard.allow(this.t)) this.bolt = { pts: this.boltPath(), at: this.t };
  }

  /** A jagged bolt from the top edge, in shares of the canvas. */
  private boltPath(): [number, number][] {
    const r = this.rand;
    let x = 0.15 + r() * 0.7;
    const end = 0.45 + r() * 0.3;
    const pts: [number, number][] = [[x, 0]];
    for (let i = 1; i <= 9; i++) {
      x += (r() - 0.5) * 0.06;
      pts.push([x, (end * i) / 9]);
    }
    return pts;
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
    // Sparkles live about 1.25 s where they appear; the others cross the screen.
    const cross = kind === 'sparkles' ? 1.25 : (h / s) / SPEED[kind]!;
    this.carry += (this.cap / cross) * dt;
    const wx = this.windX;
    while (this.carry >= 1) {
      this.carry -= 1;
      if (this.parts.length >= this.cap) {
        this.carry = 0;
        break;
      }
      const c = this.colors[Math.floor(r() * this.colors.length)];
      const base = { a: r() * Math.PI * 2, ph: r() * Math.PI * 2, age: 0, life: Infinity, c };
      // With wind, some enter from the side it blows from.
      const fromSide = wx !== 0 && r() < 0.3;
      const top = (y: number) => (fromSide ? { x: wx > 0 ? -15 * s : w + 15 * s, y: r() * h * 0.6 } : { x: r() * w, y });
      if (kind === 'confetti') this.parts.push({ ...base, x: r() * w, y: -10 * s, vx: (r() - 0.5) * 70 * s, vy: (60 + r() * 120) * s, r: (6 + r() * 5) * s, va: (r() - 0.5) * 9 });
      else if (kind === 'rain' || kind === 'lightning') {
        const vy = (750 + r() * 250) * s;
        const vx = wx ? wx * 420 * s : 120 * s;
        const drift = (Math.abs(vx) / vy) * h;
        const x = fromSide ? top(0).x : r() * (w + drift) - (vx > 0 ? drift : 0);
        this.parts.push({ ...base, x, y: fromSide ? r() * h * 0.5 : -30 * s, vx, vy, r: (14 + r() * 12) * s, va: 0, c: this.ink });
      } else if (kind === 'snow') this.parts.push({ ...base, ...top(-8 * s), vx: wx * 70 * s, vy: (30 + r() * 45) * s, r: (1.6 + r() * 2.8) * s, va: 0 });
      else if (kind === 'bubbles') this.parts.push({ ...base, x: r() * w, y: h + 24 * s, vx: 0, vy: -(40 + r() * 55) * s, r: (7 + r() * 15) * s, va: 0 });
      else if (kind === 'hearts') this.parts.push({ ...base, x: r() * w, y: h + 20 * s, vx: 0, vy: -(45 + r() * 50) * s, r: (8 + r() * 9) * s, va: 0, a: (r() - 0.5) * 0.5 });
      else if (kind === 'balloons') this.parts.push({ ...base, x: r() * w, y: h + 40 * s, vx: 0, vy: -(40 + r() * 35) * s, r: (16 + r() * 10) * s, va: 0, a: (r() - 0.5) * 0.25 });
      else if (kind === 'streamers') this.parts.push({ ...base, x: r() * w, y: -50 * s, vx: (r() - 0.5) * 40 * s, vy: (90 + r() * 80) * s, r: (30 + r() * 22) * s, va: (r() - 0.5) * 1.6 });
      else if (kind === 'emoji') this.parts.push({ ...base, x: r() * w, y: -30 * s, vx: (r() - 0.5) * 20 * s, vy: (80 + r() * 70) * s, r: (24 + r() * 14) * s, va: (r() - 0.5) * 0.8, a: (r() - 0.5) * 0.6, c: this.emoji[Math.floor(r() * this.emoji.length)] });
      else if (kind === 'sparkles') this.parts.push({ ...base, x: r() * w, y: r() * h, vx: 0, vy: 0, r: (5 + r() * 8) * s, va: 0, life: 0.9 + r() * 0.7 });
      else if (kind === 'petals') this.parts.push({ ...base, ...top(-15 * s), vx: ((r() - 0.5) * 20 + wx * 80) * s, vy: (35 + r() * 40) * s, r: (6 + r() * 5) * s, va: (r() - 0.5) * 3 });
      else this.parts.push({ ...base, ...top(-20 * s), vx: ((r() - 0.3) * 30 + wx * 90) * s, vy: (45 + r() * 45) * s, r: (9 + r() * 7) * s, va: (r() - 0.5) * 2.4 });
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
    else if (kind === 'fog') this.drawFog(ctx, env);
    else if (kind === 'aurora') this.drawAurora(ctx, env);
    else if (kind === 'bokeh') this.drawBokeh(ctx, env);
    else if (kind === 'sweep') this.drawSweep(ctx, env);
    else if (kind === 'drumroll') this.drawDrumroll(ctx, env);
    else {
      if (kind === 'lightning') this.drawStorm(ctx, env);
      for (const p of this.parts) this.drawParticle(ctx, p, env);
    }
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
    } else if (kind === 'rain' || kind === 'lightning') {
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
    } else if (kind === 'hearts') {
      // Two round lobes and a point.
      ctx.save();
      ctx.translate(p.x, p.y);
      ctx.rotate(p.a + Math.sin(this.t / 700 + p.ph) * 0.15);
      ctx.globalAlpha = env * 0.8;
      ctx.fillStyle = p.c;
      ctx.beginPath();
      ctx.arc(-p.r / 2, 0, p.r / 2, Math.PI, 0);
      ctx.arc(p.r / 2, 0, p.r / 2, Math.PI, 0);
      ctx.lineTo(0, p.r * 1.05);
      ctx.closePath();
      ctx.fill();
      ctx.restore();
    } else if (kind === 'balloons') {
      ctx.save();
      ctx.translate(p.x, p.y);
      ctx.rotate(p.a + Math.sin(this.t / 1100 + p.ph) * 0.08);
      ctx.globalAlpha = env * 0.85;
      // The string, then the balloon, its knot and a highlight.
      ctx.strokeStyle = this.ink;
      ctx.lineWidth = 1 * s;
      ctx.beginPath();
      ctx.moveTo(0, p.r);
      ctx.quadraticCurveTo(p.r * 0.3, p.r * 1.7, 0, p.r * 2.4);
      ctx.stroke();
      ctx.fillStyle = p.c;
      ctx.beginPath();
      ctx.ellipse(0, 0, p.r * 0.8, p.r, 0, 0, Math.PI * 2);
      ctx.fill();
      ctx.beginPath();
      ctx.moveTo(-p.r * 0.12, p.r * 1.12);
      ctx.lineTo(p.r * 0.12, p.r * 1.12);
      ctx.lineTo(0, p.r * 0.95);
      ctx.closePath();
      ctx.fill();
      ctx.globalAlpha = env * 0.45;
      ctx.fillStyle = '#ffffff';
      ctx.beginPath();
      ctx.ellipse(-p.r * 0.3, -p.r * 0.4, p.r * 0.14, p.r * 0.26, -0.5, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    } else if (kind === 'streamers') {
      // A curling ribbon: a wave along its length that rolls as it falls.
      ctx.save();
      ctx.translate(p.x, p.y);
      ctx.rotate(p.a);
      ctx.globalAlpha = env * 0.9;
      ctx.strokeStyle = p.c;
      ctx.lineWidth = 3 * s;
      ctx.lineCap = 'round';
      ctx.beginPath();
      const n = 6;
      for (let i = 0; i <= n; i++) {
        const x = Math.sin(i * 1.1 + this.t / 260 + p.ph) * p.r * 0.18;
        const y = (i / n - 0.5) * p.r;
        if (i === 0) ctx.moveTo(x, y);
        else ctx.lineTo(x, y);
      }
      ctx.stroke();
      ctx.restore();
    } else if (kind === 'sparkles') {
      // A four-pointed star that grows and fades over its short life.
      const k = Math.sin((Math.PI * Math.min(p.age, p.life)) / p.life);
      if (k <= 0) return;
      const r = p.r * (0.4 + 0.6 * k);
      ctx.save();
      ctx.translate(p.x, p.y);
      ctx.rotate(p.a);
      ctx.globalAlpha = env * 0.85 * k;
      ctx.fillStyle = p.c;
      ctx.beginPath();
      ctx.moveTo(0, -r);
      ctx.lineTo(r * 0.22, -r * 0.22);
      ctx.lineTo(r, 0);
      ctx.lineTo(r * 0.22, r * 0.22);
      ctx.lineTo(0, r);
      ctx.lineTo(-r * 0.22, r * 0.22);
      ctx.lineTo(-r, 0);
      ctx.lineTo(-r * 0.22, -r * 0.22);
      ctx.closePath();
      ctx.fill();
      ctx.restore();
    } else if (kind === 'emoji') {
      ctx.save();
      ctx.translate(p.x, p.y);
      ctx.rotate(p.a + Math.sin(this.t / 900 + p.ph) * 0.2);
      ctx.globalAlpha = env * 0.9;
      ctx.font = `${Math.round(p.r)}px ${EMOJI_FONT}`;
      ctx.textAlign = 'center';
      ctx.textBaseline = 'middle';
      ctx.fillStyle = this.ink;
      ctx.fillText(p.c, 0, 0);
      ctx.restore();
    } else {
      // A leaf (two curves meeting at the tip, and a midrib) or a petal.
      ctx.save();
      ctx.translate(p.x, p.y);
      ctx.rotate(p.a);
      ctx.globalAlpha = env * 0.9;
      ctx.fillStyle = p.c;
      ctx.beginPath();
      if (kind === 'petals') {
        ctx.moveTo(0, -p.r);
        ctx.quadraticCurveTo(p.r * 0.9, -p.r * 0.1, 0, p.r);
        ctx.quadraticCurveTo(-p.r * 0.9, -p.r * 0.1, 0, -p.r);
        ctx.closePath();
        ctx.fill();
        ctx.strokeStyle = 'rgba(170, 80, 115, 0.4)';
        ctx.lineWidth = 0.7 * s;
        ctx.stroke();
        ctx.restore();
        return;
      }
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

  /** A soft beam from (ox, oy) at angle a, fading along its length. */
  private beam(ctx: Ctx, ox: number, oy: number, a: number, half: number, len: number, color: string) {
    const g = ctx.createLinearGradient(ox, oy, ox + Math.cos(a) * len, oy + Math.sin(a) * len);
    colorStop(g, 0, color);
    g.addColorStop(1, 'rgba(255, 255, 255, 0)');
    ctx.fillStyle = g;
    ctx.beginPath();
    ctx.moveTo(ox, oy);
    ctx.lineTo(ox + Math.cos(a - half) * len, oy + Math.sin(a - half) * len);
    ctx.lineTo(ox + Math.cos(a + half) * len, oy + Math.sin(a + half) * len);
    ctx.closePath();
    ctx.fill();
  }

  /** Spotlights: soft beams from below that sweep slowly, as if searching. */
  private drawSpotlights(ctx: Ctx) {
    const { width: w, height: h } = this.o;
    const t = this.t / 1000;
    const len = Math.hypot(w, h) * 0.95;
    for (let i = 0; i < this.cap; i++) {
      const a = -Math.PI / 2 + Math.sin(t * (0.45 + i * 0.12) + this.phases[i]) * 0.55;
      this.beam(ctx, ((i + 1) / (this.cap + 1)) * w, h + 10, a, 0.11, len, 'rgba(255, 244, 214, 0.22)');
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
      this.beam(ctx, ox, oy, a, half, len, 'rgba(255, 214, 102, 0.26)');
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

  /** Fog: wide soft banks in the lower part that drift with the wind (slowly when calm). */
  private drawFog(ctx: Ctx, env: number) {
    const { width: w, height: h } = this.o;
    const t = this.t / 1000;
    const speed = (this.windX || 0.3) * 30 * this.s;
    const span = w * 1.6;
    for (let i = 0; i < this.cap; i++) {
      const [a, b, c] = this.seeds.slice(i * 3, i * 3 + 3);
      const rx = w * (0.25 + 0.2 * c);
      const ry = h * (0.12 + 0.1 * a);
      const x = ((((a * span + t * speed * (0.6 + 0.8 * b)) % span) + span) % span) - w * 0.3;
      const y = h * (0.45 + 0.5 * b) + Math.sin(t * 0.15 + this.phases[i]) * h * 0.02;
      // A round soft blob squeezed flat, so the bank fades out on every side.
      ctx.save();
      ctx.translate(x, y);
      ctx.scale(1, ry / rx);
      const g = ctx.createRadialGradient(0, 0, 0, 0, 0, rx);
      g.addColorStop(0, 'rgba(222, 226, 234, 0.2)');
      g.addColorStop(1, 'rgba(222, 226, 234, 0)');
      ctx.globalAlpha = env;
      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.arc(0, 0, rx, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    }
  }

  /** Aurora: curtains of light along the top that wave slowly. */
  private drawAurora(ctx: Ctx, env: number) {
    const { width: w, height: h } = this.o;
    const t = this.t / 1000;
    const steps = 16;
    for (let i = 0; i < this.cap; i++) {
      const ph = this.phases[i];
      const top = (x: number) => h * (0.06 + 0.05 * (i % 3)) + Math.sin((x / w) * (2.2 + i * 0.4) * Math.PI + t * (0.25 + 0.05 * i) + ph) * h * 0.05;
      const depth = h * (0.22 + 0.06 * (i % 2));
      const g = ctx.createLinearGradient(0, h * 0.04, 0, h * 0.2 + depth);
      colorStop(g, 0, this.colors[i % this.colors.length]);
      g.addColorStop(1, 'rgba(255, 255, 255, 0)');
      ctx.globalAlpha = env * (0.22 + 0.06 * Math.sin(t * 0.3 + ph));
      ctx.fillStyle = g;
      ctx.beginPath();
      for (let k = 0; k <= steps; k++) {
        const x = (k / steps) * w;
        if (k === 0) ctx.moveTo(x, top(x));
        else ctx.lineTo(x, top(x));
      }
      for (let k = steps; k >= 0; k--) {
        const x = (k / steps) * w;
        ctx.lineTo(x, top(x) + depth * (0.7 + 0.3 * Math.sin(k * 0.8 + ph)));
      }
      ctx.closePath();
      ctx.fill();
    }
  }

  /** Bokeh: soft out-of-focus lights drifting and glowing slowly. */
  private drawBokeh(ctx: Ctx, env: number) {
    const { width: w, height: h } = this.o;
    const t = this.t / 1000;
    const m = Math.min(w, h);
    for (let i = 0; i < this.cap; i++) {
      const [a, b, c] = this.seeds.slice(i * 3, i * 3 + 3);
      const ph = this.phases[i];
      const r = m * (0.03 + 0.06 * c);
      const span = w + 2 * r;
      const x = (((a * span + t * this.s * (6 + 10 * b)) % span) + span) % span - r;
      const y = b * h + Math.sin(t * 0.2 + ph) * h * 0.03;
      const g = ctx.createRadialGradient(x, y, 0, x, y, r);
      colorStop(g, 0, this.colors[i % this.colors.length]);
      g.addColorStop(1, 'rgba(255, 255, 255, 0)');
      // A slow glow: one rise and fall every 5 s or more.
      ctx.globalAlpha = env * (0.16 + 0.08 * Math.sin(t * (0.6 + 0.6 * c) + ph));
      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.arc(x, y, r, 0, Math.PI * 2);
      ctx.fill();
    }
  }

  /** Sweep: beams from the corners that cross the slide slowly. */
  private drawSweep(ctx: Ctx, env: number) {
    const { width: w, height: h } = this.o;
    const t = this.t / 1000;
    const len = Math.hypot(w, h);
    const corners: [number, number, number][] = [[0, h, -Math.PI / 4], [w, h, (-3 * Math.PI) / 4], [0, 0, Math.PI / 4], [w, 0, (3 * Math.PI) / 4]];
    for (let i = 0; i < this.cap; i++) {
      const [ox, oy, mid] = corners[i % 4];
      ctx.globalAlpha = env * 0.2;
      this.beam(ctx, ox, oy, mid + Math.sin(t * 0.4 + this.phases[i]) * 0.45, 0.09, len, this.colors[i % this.colors.length]);
    }
  }

  /**
   * Drumroll: the edges darken slowly towards the middle and a faint ring
   * pulses a little faster as it builds (never more than twice a second);
   * a one-off run lets go at its end.
   */
  private drawDrumroll(ctx: Ctx, env: number) {
    const { width: w, height: h } = this.o;
    const cx = w / 2;
    const cy = h / 2;
    const p = this.o.loop ? 0.5 + 0.5 * Math.sin(this.t / 4000) : Math.min(1, this.t / Math.max(1, this.o.duration));
    const outer = Math.hypot(w, h) / 2;
    const v = ctx.createRadialGradient(cx, cy, outer * (0.75 - 0.3 * p), cx, cy, outer);
    v.addColorStop(0, 'rgba(10, 12, 20, 0)');
    v.addColorStop(1, `rgba(10, 12, 20, ${(0.12 + 0.2 * p).toFixed(3)})`);
    ctx.globalAlpha = env;
    ctx.fillStyle = v;
    ctx.fillRect(0, 0, w, h);
    const hz = drumrollHz(p);
    const pulse = 0.5 + 0.5 * Math.sin(2 * Math.PI * hz * (this.t / 1000));
    ctx.globalAlpha = env * (0.06 + 0.06 * pulse);
    ctx.strokeStyle = this.colors[0];
    ctx.lineWidth = 6 * this.s;
    ctx.beginPath();
    ctx.arc(cx, cy, Math.min(w, h) * (0.44 - 0.04 * p), 0, Math.PI * 2);
    ctx.stroke();
  }

  /** Lightning: a darker sky at the top, the rain, a faint flash and the bolt of a strike. */
  private drawStorm(ctx: Ctx, env: number) {
    const { width: w, height: h } = this.o;
    const sky = ctx.createLinearGradient(0, 0, 0, h * 0.6);
    sky.addColorStop(0, 'rgba(24, 28, 48, 0.22)');
    sky.addColorStop(1, 'rgba(24, 28, 48, 0)');
    ctx.globalAlpha = env;
    ctx.fillStyle = sky;
    ctx.fillRect(0, 0, w, h * 0.6);
    if (this.still && !this.bolt) this.bolt = { pts: this.boltPath(), at: -Infinity };
    if (!this.bolt) return;
    const flash = this.flashAlpha();
    if (flash > 0) {
      ctx.globalAlpha = env * flash;
      ctx.fillStyle = '#f4f6ff';
      ctx.fillRect(0, 0, w, h);
    }
    const age = this.t - this.bolt.at;
    const k = this.still ? 0.35 : Math.max(0, 1 - age / 600) * 0.75;
    if (k <= 0) return;
    ctx.globalAlpha = env * k;
    ctx.strokeStyle = '#e8ecff';
    ctx.lineWidth = 2.2 * this.s;
    ctx.lineCap = 'round';
    ctx.beginPath();
    this.bolt.pts.forEach(([x, y], i) => (i === 0 ? ctx.moveTo(x * w, y * h) : ctx.lineTo(x * w, y * h)));
    ctx.stroke();
  }
}

/** A gradient stop in a theme colour; a colour the canvas cannot read falls back to a default one instead of throwing. */
function colorStop(g: CanvasGradient, at: number, color: string) {
  try {
    g.addColorStop(at, color);
  } catch {
    g.addColorStop(at, FALLBACK[0]);
  }
}

/** The drumroll's pulse rate in Hz as it builds from 0 to 1: calm, never above 2. */
export function drumrollHz(progress: number): number {
  return 1 + Math.min(1, Math.max(0, progress));
}

/** A still picture of a scene, for reduced motion: the scene a moment after it began. */
export function stillScene(o: SceneOptions): Scene {
  const sc = new Scene({ ...o, loop: true });
  sc.still = true;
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

/** The colours of a palette (absent or theme: the theme's; brand: the presentation's primary and accent colours). */
export function paletteColors(palette: EffectPalette | undefined, read: (name: string) => string): { colors: string[]; ink: string } {
  const theme = themeColors(read);
  if (palette === 'warm') return { ...theme, colors: WARM };
  if (palette === 'cool') return { ...theme, colors: COOL };
  if (palette === 'brand') {
    const brand = ['--primary', '--accent'].map((n) => read(n).trim()).filter((c) => c !== '');
    if (brand.length) return { ...theme, colors: brand };
  }
  return theme;
}

/** The characters of an emoji rain from a reaction set (lib/reactions.ts); the standard emoji when the set is empty. */
export function effectEmoji(set: readonly string[] | undefined): string[] {
  const chars = (set ?? []).map(reactionChar).filter((c) => c !== '');
  return chars.length ? chars : DEFAULT_EMOJI;
}
