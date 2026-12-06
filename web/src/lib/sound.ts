// Sound on the big screen, the presenter console and phones (mirrors
// internal/model/sound.go). Built-in effects are synthesised with the Web
// Audio API at runtime and the sound library (soundlib/) is rendered from
// recipes, so no audio files ship with the app; uploaded tracks play from
// /media with an <audio> element.
//
// Sound never carries information on its own: every cue goes with
// something visible (a new slide, the countdown, the reveal). Cues come
// from the live frames that already exist: this file maps a change from
// one frame to the next onto the sounds to play (cuesFor) and plays them
// (SoundEngine), respecting autoplay rules, mute and volume.

import { libraryId, libraryItem } from './soundlib/index';
import { loadLibrary, type Rendered } from './soundlib/load';
import type { SoundStart } from './soundstart';

export type SoundTarget = 'screen' | 'phones' | 'both';
export type SoundEvent = 'countdown' | 'time_up' | 'reveal' | 'leaderboard' | 'qa_question' | 'answer' | 'reaction';
/** Where a sound engine runs. */
export type Device = 'screen' | 'phone' | 'console';

export interface Sound {
  /** "/media/<id>", "builtin:<name>" or "library:<id>". */
  src: string;
  target?: SoundTarget;
  /** 1–100, default 80. */
  volume?: number;
  loop?: boolean;
  /** Milliseconds, 0–10000. */
  fade_in?: number;
  fade_out?: number;
  title?: string;
  transcript?: string;
  /** When it starts (slide sounds only; see soundstart.ts). */
  start?: SoundStart;
}

export interface SlideSound {
  track?: Sound;
  open?: Sound;
  /** No background track on this slide. */
  silence?: boolean;
}

export interface SoundSettings {
  background?: Sound;
  events?: Partial<Record<SoundEvent, string>>;
  /** The sound each event plays instead of its default ("builtin:…", "library:…" or "/media/…"). */
  effects?: Partial<Record<SoundEvent, string>>;
  /** Seconds to move an event's sound by (time_up, reveal, leaderboard; see soundstart.ts). */
  offsets?: Partial<Record<SoundEvent, number>>;
}

export const BUILTIN_SOUNDS = ['applause', 'chime', 'drumroll', 'fail', 'gong', 'pop', 'success', 'tick', 'whoosh'] as const;
export type BuiltinSound = (typeof BUILTIN_SOUNDS)[number];
export const BUILTIN_PREFIX = 'builtin:';
export const DEFAULT_VOLUME = 80;
export const MAX_FADE_MS = 10000;
export const MAX_TRANSCRIPT = 5000;

/** The targets each event may use (model.soundEventTargets). */
export const EVENT_TARGETS: Record<SoundEvent, string[]> = {
  countdown: ['screen', 'phones', 'both'],
  time_up: ['screen', 'phones', 'both'],
  reveal: ['screen', 'phones', 'both'],
  leaderboard: ['screen', 'phones', 'both'],
  qa_question: ['console'],
  answer: ['phones'],
  reaction: ['screen'],
};
export const SOUND_EVENTS = Object.keys(EVENT_TARGETS) as SoundEvent[];

/** Defaults offered when the author turns event sounds on. */
export const DEFAULT_EVENTS: Partial<Record<SoundEvent, string>> = { countdown: 'screen', time_up: 'screen', reveal: 'both', leaderboard: 'screen' };

/** The built-in effect each event plays by default. */
export const EVENT_EFFECT: Record<SoundEvent, BuiltinSound> = {
  countdown: 'tick',
  time_up: 'gong',
  reveal: 'success',
  leaderboard: 'drumroll',
  qa_question: 'chime',
  answer: 'pop',
  reaction: 'pop',
};

const MEDIA = /^\/media\/[A-Za-z0-9_-]{1,32}$/;

export function builtinName(src: string): BuiltinSound | null {
  if (!src.startsWith(BUILTIN_PREFIX)) return null;
  const n = src.slice(BUILTIN_PREFIX.length);
  return (BUILTIN_SOUNDS as readonly string[]).includes(n) ? (n as BuiltinSound) : null;
}

/** Only uploaded files, built-in effects and library sounds; never third-party addresses. */
export function validSoundSrc(src: string): boolean {
  return builtinName(src) !== null || libraryId(src) !== null || MEDIA.test(src);
}

/** Problems that would make the server reject a sound (editor checks). */
export function soundProblems(s: Sound | undefined): string[] {
  if (!s) return [];
  const p: string[] = [];
  if (!validSoundSrc(s.src)) p.push('sound.problem.src');
  if (s.volume !== undefined && (s.volume < 1 || s.volume > 100)) p.push('sound.problem.volume');
  for (const f of [s.fade_in, s.fade_out]) if (f !== undefined && (f < 0 || f > MAX_FADE_MS)) p.push('sound.problem.fade');
  return [...new Set(p)];
}

/** Whether a sound with this target plays on the device. */
export function playsOn(target: string | undefined, device: Device): boolean {
  const t = target || 'screen';
  if (device === 'console') return t === 'console';
  if (device === 'phone') return t === 'phones' || t === 'both';
  return t === 'screen' || t === 'both';
}

/** Whether an event sound is on for the device. */
export function eventOn(settings: SoundSettings | undefined, ev: SoundEvent, device: Device): boolean {
  return playsOn(settings?.events?.[ev], device) && !!settings?.events?.[ev];
}

/** Whether anything in the presentation can play on the device. */
export function hasSound(settings: SoundSettings | undefined, slides: ({ sound?: SlideSound } | undefined)[], device: Device): boolean {
  if (settings?.background && playsOn(settings.background.target, device)) return true;
  if (SOUND_EVENTS.some((e) => eventOn(settings, e, device))) return true;
  return slides.some((s) => !!s?.sound && ((s.sound.track && playsOn(s.sound.track.target, device)) || (s.sound.open && playsOn(s.sound.open.target, device))));
}

/** The track that should play on a slide: its own, none, or the background. */
export function trackFor(slide: { sound?: SlideSound } | undefined, settings: SoundSettings | undefined, device: Device): Sound | null {
  const ss = slide?.sound;
  if (ss?.track && playsOn(ss.track.target, device)) return ss.track;
  if (ss?.silence) return null;
  const bg = settings?.background;
  return bg && playsOn(bg.target, device) ? bg : null;
}

/** A snapshot of what in a frame can trigger a sound. */
export interface CueState {
  active: boolean;
  slideId?: string;
  slideType?: string;
  /** Quiz or target revealed on the current slide. */
  revealed?: boolean;
  /** Whole seconds left on the running countdown (quiz or timer), or null. */
  left?: number | null;
  /** The voting timer ran out (it stops counting on the server). */
  expired?: boolean;
  /** Questions in the Q&A list (console). */
  questions?: number;
  /** Reactions so far (screen). */
  reactions?: number;
  /** Answers this phone has had confirmed. */
  answered?: number;
  /** This phone's quiz verdict after the reveal. */
  verdict?: 'right' | 'wrong' | 'partial' | 'none' | 'grading' | null;
}

/** Seconds of countdown that tick. */
export const TICK_FROM = 5;

/** One sound to play for a live event: the default effect and the source that plays (the author's choice, or the default). */
export interface Cue {
  event: SoundEvent;
  effect: BuiltinSound;
  src: string;
}

/**
 * The sounds to play for live events: like cuesFor, with the author's
 * choice from settings.effects in place of the default (on phones only for
 * a right answer: a wrong or partly right one keeps its own sound).
 */
export function eventCues(prev: CueState | null, next: CueState, settings: SoundSettings | undefined, device: Device): Cue[] {
  return taggedCues(prev, next, settings, device).map(([event, effect]) => ({ event, effect, src: cueSrc(settings, event, effect, device) }));
}

/** The source an event's effect plays: the author's choice, or the default (on phones a wrong or partly right answer keeps its own sound). */
export function cueSrc(settings: SoundSettings | undefined, event: SoundEvent, effect: BuiltinSound, device: Device): string {
  const custom = device === 'phone' && event === 'reveal' && effect !== 'success' ? undefined : settings?.effects?.[event];
  return custom && validSoundSrc(custom) ? custom : BUILTIN_PREFIX + effect;
}

/** The effect a phone plays for its own quiz verdict, or null. */
export function verdictEffect(verdict: CueState['verdict']): BuiltinSound | null {
  return verdict === 'right' ? 'success' : verdict === 'wrong' ? 'fail' : verdict === 'partial' ? 'chime' : null;
}

/**
 * The effects to play when the state changes from prev to next on a device.
 * Slide sounds (open, track) are handled by the director; this covers the
 * live events. The first state (prev null) plays nothing.
 */
export function cuesFor(prev: CueState | null, next: CueState, settings: SoundSettings | undefined, device: Device): BuiltinSound[] {
  return taggedCues(prev, next, settings, device).map((c) => c[1]);
}

/** The default effects of cuesFor, each with its event. */
function taggedCues(prev: CueState | null, next: CueState, settings: SoundSettings | undefined, device: Device): [SoundEvent, BuiltinSound][] {
  if (!prev || !next.active) return [];
  const on = (e: SoundEvent) => eventOn(settings, e, device);
  const out: [SoundEvent, BuiltinSound][] = [];
  const sameSlide = prev.slideId === next.slideId;
  if (next.slideId && !sameSlide && next.slideType === 'leaderboard' && on('leaderboard')) out.push(['leaderboard', EVENT_EFFECT.leaderboard]);
  if (sameSlide && next.left != null && prev.left != null && next.left < prev.left) {
    if (next.left === 0 && on('time_up')) out.push(['time_up', EVENT_EFFECT.time_up]);
    else if (next.left > 0 && next.left <= TICK_FROM && on('countdown')) out.push(['countdown', EVENT_EFFECT.countdown]);
  }
  if (sameSlide && next.expired && !prev.expired && (prev.left ?? 0) > 0 && on('time_up')) out.push(['time_up', EVENT_EFFECT.time_up]);
  if (sameSlide && on('reveal')) {
    if (device === 'phone') {
      // The phone's own verdict arrives after the reveal (spread out).
      const fx = verdictEffect(next.verdict);
      if (fx && next.verdict !== prev.verdict && next.revealed) out.push(['reveal', fx]);
    } else if (next.revealed && !prev.revealed) out.push(['reveal', EVENT_EFFECT.reveal]);
  }
  if ((next.questions ?? 0) > (prev.questions ?? 0) && on('qa_question')) out.push(['qa_question', EVENT_EFFECT.qa_question]);
  if ((next.answered ?? 0) > (prev.answered ?? 0) && on('answer')) out.push(['answer', EVENT_EFFECT.answer]);
  if ((next.reactions ?? 0) > (prev.reactions ?? 0) && on('reaction')) out.push(['reaction', EVENT_EFFECT.reaction]);
  return out;
}

/** The server time a running countdown ends: the quiz's, or a running voting timer's. */
export function countdownDeadline(quiz: { started_at: number; deadline: number; revealed: boolean } | undefined, timer: { running: boolean; deadline?: number } | undefined): number | null {
  if (quiz && !quiz.revealed && quiz.deadline > quiz.started_at) return quiz.deadline;
  if (timer?.running && timer.deadline) return timer.deadline;
  return null;
}

/** Whole seconds left until deadline (server ms), or null without one. */
export function secondsLeft(deadline: number | undefined | null, serverNow: number): number | null {
  if (!deadline) return null;
  return Math.max(0, Math.ceil((deadline - serverNow) / 1000));
}

// ---------- device preferences ----------

export interface SoundPrefs {
  /** "Play sounds" on this device. */
  on: boolean;
  /** 0–100. */
  volume: number;
}

/** Screens play sound unless switched off; phones only after opting in. */
export function defaultPrefs(device: Device): SoundPrefs {
  return { on: device !== 'phone', volume: 100 };
}

export function loadPrefs(raw: string | null, device: Device): SoundPrefs {
  const d = defaultPrefs(device);
  if (!raw) return d;
  try {
    const p = JSON.parse(raw) as Partial<SoundPrefs>;
    const vol = typeof p.volume === 'number' && Number.isFinite(p.volume) ? Math.min(100, Math.max(0, Math.round(p.volume))) : d.volume;
    return { on: typeof p.on === 'boolean' ? p.on : d.on, volume: vol };
  } catch {
    return d;
  }
}

/**
 * The "sound" option of an embed link: embeds stay silent unless the page
 * that embeds them asks for sound with ?sound=1 (or on/true).
 */
export function embedSound(search: string): boolean {
  const v = new URLSearchParams(search).get('sound');
  return v === '1' || v === 'on' || v === 'true';
}

// ---------- playback ----------

/** The parts of HTMLAudioElement the engine uses. */
export interface AudioLike {
  src: string;
  volume: number;
  loop: boolean;
  paused: boolean;
  play(): Promise<void>;
  pause(): void;
  /** Called when a sound that does not loop has played to its end. */
  onended?: ((this: never, ev: Event) => unknown) | null;
}

export interface EngineDeps {
  /** Creates the Web Audio context (null when unavailable). */
  createContext?: () => AudioContext | null;
  createAudio?: (src: string) => AudioLike;
  setInterval?: (f: () => void, ms: number) => unknown;
  clearInterval?: (h: unknown) => void;
  /** Renders a library sound (soundlib/load.ts). */
  loadLibrary?: (id: string) => Promise<Rendered | null>;
}

/** How long resuming a suspended audio context may take before autoplay counts as blocked. */
const RESUME_WAIT = 300;

function notAllowed(): Error {
  return Object.assign(new Error('audio needs a user gesture'), { name: 'NotAllowedError' });
}

/**
 * A library sound played with Web Audio, behind the same interface as an
 * <audio> element, so tracks fade, loop, mute and resume like uploaded
 * files. Volume changes glide over a few milliseconds (no zipper noise),
 * and pausing fades out briefly (no click).
 */
export class LibraryAudio implements AudioLike {
  paused = true;
  loop = false;
  onended: ((this: never, ev: Event) => unknown) | null = null;
  private vol = 1;
  private buffer: AudioBuffer | null = null;
  private node: AudioBufferSourceNode | null = null;
  private gain: GainNode | null = null;
  private startedAt = 0;
  private offset = 0;
  private token = 0;

  constructor(
    readonly src: string,
    private ctx: AudioContext | null,
    private load: () => Promise<Rendered | null>,
  ) {}

  get volume(): number {
    return this.vol;
  }
  set volume(v: number) {
    this.vol = v;
    if (this.gain && this.ctx) this.gain.gain.setTargetAtTime(v, this.ctx.currentTime, 0.015);
  }

  /** Starts the next play() this many seconds in (wrapped for a loop; past the end, a sound that does not loop stays silent). */
  seek(seconds: number): void {
    this.offset = Math.max(0, seconds);
  }

  async play(): Promise<void> {
    const ctx = this.ctx;
    if (!this.paused || !ctx) return;
    this.paused = false;
    const token = ++this.token;
    try {
      if (ctx.state !== 'running') {
        await Promise.race([ctx.resume().catch(() => {}), new Promise((r) => setTimeout(r, RESUME_WAIT))]);
        if ((ctx.state as string) !== 'running') throw notAllowed();
      }
      if (!this.buffer) {
        const r = await this.load();
        if (!r) throw new Error('unknown library sound');
        this.buffer = ctx.createBuffer(1, r.data.length, r.rate);
        this.buffer.getChannelData(0).set(r.data);
      }
    } catch (e) {
      if (token === this.token) this.paused = true;
      throw e;
    }
    if (token !== this.token) return; // paused while loading
    const node = ctx.createBufferSource();
    const gain = ctx.createGain();
    node.buffer = this.buffer;
    node.loop = this.loop;
    gain.gain.value = this.vol;
    node.connect(gain).connect(ctx.destination);
    const len = this.buffer.duration;
    if (!this.loop && this.offset >= len && len > 0) {
      this.paused = true;
      this.offset = 0;
      return;
    }
    const pos = this.loop && len > 0 ? this.offset % len : this.offset;
    const at = pos > 0 && pos < len ? pos : 0;
    node.start(0, at);
    this.startedAt = ctx.currentTime - at;
    this.node = node;
    this.gain = gain;
    node.onended = () => {
      if (this.node !== node) return;
      this.node = null;
      this.paused = true;
      this.offset = 0;
      this.onended?.call(undefined as never, new Event('ended'));
    };
  }

  pause(): void {
    this.token++;
    if (this.paused) return;
    this.paused = true;
    const { node, gain, ctx, buffer } = this;
    this.node = null;
    this.gain = null;
    if (!node || !ctx || !buffer) return;
    const played = ctx.currentTime - this.startedAt;
    this.offset = this.loop ? played % buffer.duration : played;
    const now = ctx.currentTime;
    gain?.gain.setTargetAtTime(0, now, 0.005);
    try {
      node.stop(now + 0.03);
    } catch {
      /* already stopped */
    }
  }
}

/** The seeking parts of an <audio> element. */
interface Seekable {
  currentTime?: number;
  duration?: number;
  readyState?: number;
  addEventListener?: (type: string, f: () => void, opts?: { once?: boolean }) => void;
}

/**
 * Starts a track seconds in: a library sound at its next play, an <audio>
 * element once its length is known (wrapped for a loop; a track that does
 * not loop and is already over stays silent). The time spent loading is
 * added, so the device lines up with the others.
 */
export function seekAudio(el: AudioLike, seconds: number, now: () => number = Date.now): void {
  if (!(seconds > 0)) return;
  if (el instanceof LibraryAudio) {
    el.seek(seconds);
    return;
  }
  const a = el as AudioLike & Seekable;
  const t0 = now();
  const apply = () => {
    const sec = seconds + (now() - t0) / 1000;
    const d = a.duration;
    if (typeof d === 'number' && Number.isFinite(d) && d > 0) {
      if (!a.loop && sec >= d) {
        a.pause();
        return;
      }
      a.currentTime = a.loop ? sec % d : sec;
    } else a.currentTime = sec;
  };
  if ((a.readyState ?? 0) >= 1) apply();
  else a.addEventListener?.('loadedmetadata', apply, { once: true });
}

/** One playing track (an <audio> element and its fade). */
interface Playing {
  sound: Sound;
  el: AudioLike;
  gain: number; // 0–1 fade position
  fade?: unknown;
}

const FADE_STEP = 50;

function soundGain(s: Sound): number {
  return Math.min(100, Math.max(1, s.volume ?? DEFAULT_VOLUME)) / 100;
}

/**
 * Plays effects and tracks on one device. It never throws: a browser
 * without Web Audio, or one that blocks autoplay, just stays silent and
 * reports blocked so the page can offer an "enable sound" button.
 */
export class SoundEngine {
  /** Device preference: play sounds at all. */
  enabled: boolean;
  /** Local mute (this device). */
  muted = false;
  /** Muted by the presenter (big screen or phones). */
  remoteMuted = false;
  /** 0–1, independent of the system volume. */
  volume = 1;
  /** The browser refused to start audio without a user gesture. */
  blocked = false;
  onchange?: () => void;
  private ctx: AudioContext | null = null;
  private track: Playing | null = null;
  private fadingOut: Playing[] = [];
  private once: AudioLike[] = [];
  private deps: Required<EngineDeps>;
  private prepared = new Set<string>();

  constructor(opts: { enabled?: boolean; volume?: number } = {}, deps: EngineDeps = {}) {
    this.enabled = opts.enabled ?? true;
    this.volume = opts.volume ?? 1;
    this.deps = {
      createContext:
        deps.createContext ??
        (() => {
          const C = typeof window === 'undefined' ? undefined : (window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext);
          return C ? new C() : null;
        }),
      createAudio: deps.createAudio ?? ((src) => new Audio(src)),
      setInterval: deps.setInterval ?? ((f, ms) => setInterval(f, ms)),
      clearInterval: deps.clearInterval ?? ((h) => clearInterval(h as ReturnType<typeof setInterval>)),
      loadLibrary: deps.loadLibrary ?? loadLibrary,
    };
  }

  /** An element for a source: library sounds play through Web Audio, files through <audio>. */
  private audio(src: string): AudioLike {
    const id = libraryId(src);
    if (!id) return this.deps.createAudio(src);
    const el = new LibraryAudio(src, this.context(), () => this.deps.loadLibrary(id));
    el.loop = libraryItem(id)!.loop;
    return el;
  }

  /**
   * Renders the library sounds in srcs ahead of time (the presentation's
   * background track, event sounds, the slide's sounds), so they start on
   * time. Other sources are ignored.
   */
  prepare(srcs: (string | undefined)[]) {
    if (!this.enabled) return;
    for (const src of srcs) {
      const id = src ? libraryId(src) : null;
      if (!id || this.prepared.has(id)) continue;
      this.prepared.add(id);
      void this.deps.loadLibrary(id);
    }
  }

  /** Whether anything may be heard right now. */
  get audible(): boolean {
    return this.enabled && !this.muted && !this.remoteMuted && this.volume > 0;
  }

  /** The sound of the current track, if any. */
  get current(): Sound | null {
    return this.track?.sound ?? null;
  }

  private changed() {
    this.onchange?.();
  }

  private context(): AudioContext | null {
    if (!this.ctx) {
      try {
        this.ctx = this.deps.createContext();
      } catch {
        this.ctx = null;
      }
    }
    return this.ctx;
  }

  /**
   * Starts audio after a user gesture (a click or tap): resumes the Web
   * Audio context and the current track. Call it from the event handler.
   */
  async unlock(): Promise<boolean> {
    const ctx = this.context();
    try {
      if (ctx && ctx.state !== 'running') await ctx.resume();
    } catch {
      /* stays suspended */
    }
    const ok = !ctx || ctx.state === 'running';
    this.blocked = !ok;
    if (ok && this.track && this.audible) await this.start(this.track);
    this.changed();
    return !this.blocked;
  }

  private async start(p: Playing) {
    p.el.volume = this.level(p);
    if (!p.el.paused) return;
    try {
      await p.el.play();
      if (this.blocked) {
        this.blocked = false;
        this.changed();
      }
    } catch (e) {
      if ((e as { name?: string })?.name === 'NotAllowedError' && !this.blocked) {
        this.blocked = true;
        this.changed();
      }
    }
  }

  private level(p: Playing): number {
    return this.audible ? Math.min(1, Math.max(0, this.volume * soundGain(p.sound) * p.gain)) : 0;
  }

  /**
   * Finds out whether the browser lets this page start audio without a
   * user gesture (big screen at start). Sets blocked when it does not.
   */
  async probe(waitMs = 300): Promise<boolean> {
    const ctx = this.context();
    if (!ctx || ctx.state === 'running') return true;
    await Promise.race([ctx.resume().catch(() => {}), new Promise((r) => setTimeout(r, waitMs))]);
    const ok = (ctx.state as string) === 'running';
    if (this.blocked !== !ok) {
      this.blocked = !ok;
      this.changed();
    }
    return ok;
  }

  /** Plays a built-in effect once. */
  effect(name: BuiltinSound, volume = DEFAULT_VOLUME) {
    if (!this.audible) return;
    const ctx = this.context();
    if (!ctx) return;
    const gain = (this.volume * Math.min(100, Math.max(1, volume))) / 100;
    const run = () => {
      try {
        synth(ctx, name, gain);
      } catch {
        /* a broken audio stack must not break the page */
      }
    };
    if (ctx.state === 'running') return run();
    // Allowed after an earlier gesture: resume and play. A browser that
    // waits for a gesture never resolves; report it as blocked.
    let done = false;
    ctx.resume().then(
      () => {
        done = true;
        if ((ctx.state as string) === 'running') run();
        else this.markBlocked();
      },
      () => {
        done = true;
        this.markBlocked();
      },
    );
    setTimeout(() => {
      if (!done) this.markBlocked();
    }, 300);
  }

  private markBlocked() {
    if (this.blocked) return;
    this.blocked = true;
    this.changed();
  }

  /**
   * Plays a sound once: a built-in effect, a library sound or an uploaded
   * file. Returns the element that plays (null for built-in effects and
   * when nothing plays), so a preview can tell when it ended.
   */
  play(s: Sound): AudioLike | null {
    const b = builtinName(s.src);
    if (b) {
      this.effect(b, s.volume ?? DEFAULT_VOLUME);
      return null;
    }
    if (!this.audible || !validSoundSrc(s.src)) return null;
    const el = this.audio(s.src);
    el.loop = false;
    el.volume = Math.min(1, this.volume * soundGain(s));
    this.once.push(el);
    if (this.once.length > 4) this.once.shift()?.pause();
    el.play().catch((e: { name?: string }) => {
      if (e?.name === 'NotAllowedError' && !this.blocked) {
        this.blocked = true;
        this.changed();
      }
    });
    return el;
  }

  /**
   * Sets the track that should be playing. The same track continues (a
   * background track across slide changes); a different one fades out the
   * old and fades in the new; null fades out.
   */
  setTrack(s: Sound | null, seek = 0) {
    if (s && this.track && this.track.sound.src === s.src) {
      this.track.sound = s;
      this.apply();
      return;
    }
    if (this.track) this.fadeOut(this.track);
    this.track = null;
    if (!s) {
      this.changed();
      return;
    }
    const b = builtinName(s.src);
    if (b) {
      // Built-in effects are short: they play once.
      this.play(s);
      this.changed();
      return;
    }
    if (!validSoundSrc(s.src)) return;
    const el = this.audio(s.src);
    el.loop = s.loop ?? true;
    // A device that joined late starts the track where the others are.
    if (seek > 0) seekAudio(el, seek);
    const p: Playing = { sound: s, el, gain: s.fade_in ? 0 : 1 };
    this.track = p;
    if (this.audible) {
      void this.start(p);
      if (s.fade_in) this.fade(p, 1, s.fade_in);
    }
    this.changed();
  }

  private fade(p: Playing, to: number, ms: number, done?: () => void) {
    if (p.fade) this.deps.clearInterval(p.fade);
    const from = p.gain;
    const steps = Math.max(1, Math.round(ms / FADE_STEP));
    let i = 0;
    p.fade = this.deps.setInterval(() => {
      i++;
      p.gain = from + ((to - from) * i) / steps;
      p.el.volume = this.level(p);
      if (i >= steps) {
        this.deps.clearInterval(p.fade);
        p.fade = undefined;
        done?.();
      }
    }, FADE_STEP);
  }

  private fadeOut(p: Playing) {
    const ms = p.sound.fade_out ?? 0;
    if (!ms || p.el.paused || !this.audible) {
      if (p.fade) this.deps.clearInterval(p.fade);
      p.el.pause();
      return;
    }
    this.fadingOut.push(p);
    this.fade(p, 0, ms, () => {
      p.el.pause();
      this.fadingOut = this.fadingOut.filter((x) => x !== p);
    });
  }

  /** Applies mute and volume to what is playing; muting stops tracks. */
  private apply() {
    for (const p of [this.track, ...this.fadingOut]) {
      if (!p) continue;
      p.el.volume = this.level(p);
      if (!this.audible) p.el.pause();
    }
    if (!this.audible) for (const el of this.once) el.pause();
    if (this.audible && this.track) void this.start(this.track);
    this.changed();
  }

  setMuted(m: boolean) {
    this.muted = m;
    this.apply();
  }

  setRemoteMuted(m: boolean) {
    if (this.remoteMuted === m) return;
    this.remoteMuted = m;
    this.apply();
  }

  setEnabled(on: boolean) {
    this.enabled = on;
    this.apply();
  }

  /** Volume 0–100. */
  setVolume(v: number) {
    this.volume = Math.min(100, Math.max(0, v)) / 100;
    this.apply();
  }

  /** Stops everything (the page is closing). */
  stop() {
    for (const p of [this.track, ...this.fadingOut]) {
      if (!p) continue;
      if (p.fade) this.deps.clearInterval(p.fade);
      p.el.pause();
    }
    for (const el of this.once) el.pause();
    this.track = null;
    this.fadingOut = [];
    this.once = [];
    this.ctx?.close?.().catch?.(() => {});
    this.ctx = null;
  }
}

// ---------- synthesis ----------

function noise(ctx: AudioContext, seconds: number): AudioBuffer {
  const n = Math.max(1, Math.floor(ctx.sampleRate * seconds));
  const buf = ctx.createBuffer(1, n, ctx.sampleRate);
  const d = buf.getChannelData(0);
  for (let i = 0; i < n; i++) d[i] = Math.random() * 2 - 1;
  return buf;
}

function tone(ctx: AudioContext, out: AudioNode, type: OscillatorType, freq: number, at: number, dur: number, peak: number, endFreq?: number) {
  const o = ctx.createOscillator();
  const g = ctx.createGain();
  o.type = type;
  o.frequency.setValueAtTime(freq, at);
  if (endFreq) o.frequency.exponentialRampToValueAtTime(endFreq, at + dur);
  g.gain.setValueAtTime(0.0001, at);
  g.gain.exponentialRampToValueAtTime(peak, at + Math.min(0.02, dur / 4));
  g.gain.exponentialRampToValueAtTime(0.0001, at + dur);
  o.connect(g).connect(out);
  o.start(at);
  o.stop(at + dur + 0.05);
}

function burst(ctx: AudioContext, out: AudioNode, at: number, dur: number, peak: number, filter: BiquadFilterType, freq: number, endFreq?: number) {
  const src = ctx.createBufferSource();
  src.buffer = noise(ctx, dur);
  const f = ctx.createBiquadFilter();
  f.type = filter;
  f.frequency.setValueAtTime(freq, at);
  if (endFreq) f.frequency.exponentialRampToValueAtTime(endFreq, at + dur);
  const g = ctx.createGain();
  g.gain.setValueAtTime(0.0001, at);
  g.gain.exponentialRampToValueAtTime(peak, at + dur / 3);
  g.gain.exponentialRampToValueAtTime(0.0001, at + dur);
  src.connect(f).connect(g).connect(out);
  src.start(at);
  src.stop(at + dur + 0.05);
}

/** Synthesises a built-in effect at the given gain (0–1). */
export function synth(ctx: AudioContext, name: BuiltinSound, gain: number) {
  const out = ctx.createGain();
  out.gain.value = Math.min(1, Math.max(0, gain));
  out.connect(ctx.destination);
  const t = ctx.currentTime + 0.01;
  switch (name) {
    case 'tick':
      tone(ctx, out, 'square', 1200, t, 0.05, 0.25);
      break;
    case 'pop':
      tone(ctx, out, 'sine', 700, t, 0.09, 0.5, 180);
      break;
    case 'chime':
      tone(ctx, out, 'sine', 880, t, 0.9, 0.4);
      tone(ctx, out, 'sine', 1320, t + 0.12, 0.8, 0.25);
      break;
    case 'success':
      [523.25, 659.25, 783.99, 1046.5].forEach((f, i) => tone(ctx, out, 'triangle', f, t + i * 0.1, 0.35, 0.35));
      break;
    case 'fail':
      tone(ctx, out, 'triangle', 330, t, 0.25, 0.4, 300);
      tone(ctx, out, 'triangle', 247, t + 0.25, 0.45, 0.4, 200);
      break;
    case 'gong':
      tone(ctx, out, 'sine', 98, t, 3, 0.6);
      tone(ctx, out, 'sine', 196 * 1.48, t, 2.2, 0.2);
      tone(ctx, out, 'sine', 98 * 2.76, t, 1.6, 0.15);
      break;
    case 'whoosh':
      burst(ctx, out, t, 0.6, 0.5, 'bandpass', 300, 3000);
      break;
    case 'drumroll': {
      const n = 40;
      for (let i = 0; i < n; i++) burst(ctx, out, t + i * 0.05, 0.06, 0.15 + (0.45 * i) / n, 'lowpass', 900);
      burst(ctx, out, t + n * 0.05, 0.5, 0.9, 'lowpass', 400);
      tone(ctx, out, 'sine', 70, t + n * 0.05, 0.6, 0.6, 45);
      break;
    }
    case 'applause':
      for (let i = 0; i < 24; i++) burst(ctx, out, t + i * 0.08 + Math.random() * 0.05, 0.12, 0.25 + Math.random() * 0.2, 'bandpass', 1500 + Math.random() * 1500);
      burst(ctx, out, t, 2.2, 0.25, 'bandpass', 2000);
      break;
  }
}
