// Reactive sound for one page (big screen, embed, phone or console): an
// engine from lib/sound.ts with the device's "Play sounds" preference,
// mute and volume, fed by the live frames the page already receives.

import {
  builtinName,
  countdownDeadline,
  cueSrc,
  EVENT_EFFECT,
  eventCues,
  eventOn,
  verdictEffect,
  loadPrefs,
  playsOn,
  secondsLeft,
  SoundEngine,
  trackFor,
  type CueState,
  type Device,
  type EngineDeps,
  type SlideSound,
  type Sound,
  type SoundSettings,
} from '../lib/sound';
import { store } from '../lib/storage';
import { countdownEnd, nextRun, OFFSET_EVENTS, startTime, StartScheduler, type Anchors, type OffsetEvent, type StartAnchor, type Timed, type TimerRun } from '../lib/soundstart';

/** What the page knows about the live session, from its latest frame. */
export interface SoundInput {
  settings?: SoundSettings;
  slide?: { id: string; type?: string; sound?: SlideSound };
  active: boolean;
  revealed?: boolean;
  quiz?: { started_at: number; deadline: number; revealed: boolean };
  timer?: { running: boolean; deadline?: number; expired?: boolean; remaining?: number; duration?: number };
  /** When the slide opened and its answer was revealed (server ms, from the frame). Without slideAt the device's own first sight of the slide counts. */
  slideAt?: number;
  revealAt?: number;
  /** The slide's countdown for start times, when timer is left out because the clock is not shown on this device. */
  clock?: SoundInput['timer'];
  /** Frame server_time minus the local clock when it arrived. */
  skew?: number;
  questions?: number;
  reactions?: number;
  answered?: number;
  verdict?: CueState['verdict'];
  /** The presenter muted this kind of device. */
  remoteMuted?: boolean;
}

export interface SoundDirector {
  readonly on: boolean;
  readonly volume: number;
  readonly muted: boolean;
  readonly remoteMuted: boolean;
  readonly blocked: boolean;
  /** The track playing now (title and transcript for the controls). */
  readonly track: Sound | null;
  update(input: SoundInput): void;
  /** Turns "Play sounds" on or off (a user gesture: also unlocks audio). */
  setOn(on: boolean): void;
  setVolume(v: number): void;
  setMuted(m: boolean): void;
  /** Plays one sound now (the end of a break), if sound is on. */
  cue(src: string): void;
  /** Starts audio after a click or tap when the browser blocked it. */
  unlock(): Promise<boolean>;
  /** Checks whether audio may start without a gesture (big screen). */
  probe(): Promise<boolean>;
  stop(): void;
}

/** Reactions make at most one sound per this many milliseconds. */
const REACTION_GAP = 1500;
const CLOCK_MS = 250;

/**
 * Creates the sound of a page. persist: false keeps the preference in
 * memory only (embeds, previews); off: true never plays (silent embeds).
 */
export function soundDirector(device: Device, opts: { persist?: boolean; off?: boolean; deps?: EngineDeps } = {}): SoundDirector {
  const key = 'sound:' + device;
  const prefs = loadPrefs(opts.persist === false ? null : store.get(key), device);
  if (opts.off) prefs.on = false;
  const engine = new SoundEngine({ enabled: prefs.on, volume: prefs.volume / 100 }, opts.deps);
  const s = $state({ on: prefs.on, volume: prefs.volume, muted: false, remoteMuted: false, blocked: false, track: null as Sound | null });
  engine.onchange = () => {
    s.blocked = engine.blocked;
    s.track = engine.current;
  };
  let last: SoundInput | null = null;
  let prev: CueState | null = null;
  let lastSlide: string | undefined;
  let lastActive = false;
  let lastReaction = 0;
  let clock: ReturnType<typeof setInterval> | undefined;
  // Sounds with a start time wait here (see lib/soundstart.ts).
  const sched = new StartScheduler();
  let skew = 0;
  let seenAt = 0;
  let run: TimerRun | null = null;
  let verdictAt = 0;
  let lastVerdict: CueState['verdict'] = null;
  const serverNow = () => Date.now() + skew;

  const save = () => {
    if (opts.persist !== false && !opts.off) store.set(key, JSON.stringify({ on: s.on, volume: s.volume }));
  };

  function cueState(i: SoundInput): CueState {
    const deadline = countdownDeadline(i.quiz, i.timer);
    return {
      active: i.active,
      slideId: i.slide?.id,
      slideType: i.slide?.type,
      revealed: i.revealed ?? i.quiz?.revealed,
      left: deadline === null ? null : secondsLeft(deadline, Date.now() + (i.skew ?? 0)),
      expired: i.timer?.expired,
      questions: i.questions,
      reactions: i.reactions,
      answered: i.answered,
      verdict: i.verdict,
    };
  }

  /** Whether an event's sound is moved by an offset (and so scheduled). */
  function delayed(set: SoundSettings | undefined, ev: string): boolean {
    return ev in OFFSET_EVENTS && !!set?.offsets?.[ev as OffsetEvent];
  }

  /** The slide's sound start keys and times on this device. */
  function timed(i: SoundInput, anchors: Anchors, keys: Record<StartAnchor, string>): Timed[] {
    const out: Timed[] = [];
    if (!i.active || !i.slide) return out;
    const base = `${i.slide.id}@${anchors.slide}:`;
    const ss = i.slide.sound;
    const open = ss?.open;
    if (open?.start && playsOn(open.target, device)) {
      out.push({ key: base + 'open:' + keys[open.start.at], at: startTime(open.start, anchors), seekable: false, fire: () => engine.play(open) });
    }
    const track = ss?.track;
    if (track?.start && playsOn(track.target, device)) {
      out.push({
        key: base + 'track:' + keys[track.start.at],
        at: startTime(track.start, anchors),
        seekable: !builtinName(track.src),
        fire: (seek) => engine.setTrack(track, seek),
      });
    }
    const set = i.settings;
    for (const ev of Object.keys(OFFSET_EVENTS) as OffsetEvent[]) {
      const off = set?.offsets?.[ev];
      if (!off || !eventOn(set, ev, device)) continue;
      const { anchor } = OFFSET_EVENTS[ev];
      if (ev === 'leaderboard' && i.slide.type !== 'leaderboard') continue;
      let at = startTime({ at: anchor, offset: off }, anchors);
      let effect = EVENT_EFFECT[ev];
      if (ev === 'reveal' && device === 'phone') {
        // The phone's own verdict arrives after the reveal: it plays once known.
        const fx = verdictEffect(i.verdict);
        if (!fx) continue;
        effect = fx;
        at = at === null ? null : Math.max(at, verdictAt);
      }
      const src = cueSrc(set, ev, effect, device);
      out.push({ key: base + 'ev:' + ev + ':' + keys[anchor], at, seekable: false, fire: () => engine.play({ src }) });
    }
    return out;
  }

  function step() {
    if (!last) return;
    const next = cueState(last);
    const now = Date.now();
    for (const c of eventCues(prev, next, last.settings, device)) {
      // Events moved by an offset play from the scheduler instead.
      if (delayed(last.settings, c.event)) continue;
      // Reactions can arrive in floods.
      if (c.event === 'reaction') {
        if (now - lastReaction < REACTION_GAP) continue;
        lastReaction = now;
      }
      engine.play({ src: c.src });
    }
    prev = next;
    // Tick while a countdown runs; stop the clock otherwise.
    if (next.left != null && next.left > 0 && !clock) clock = setInterval(step, CLOCK_MS);
    else if ((next.left == null || next.left === 0) && clock) {
      clearInterval(clock);
      clock = undefined;
    }
  }

  return {
    get on() {
      return s.on;
    },
    get volume() {
      return s.volume;
    },
    get muted() {
      return s.muted;
    },
    get remoteMuted() {
      return s.remoteMuted;
    },
    get blocked() {
      return s.blocked;
    },
    get track() {
      return s.track;
    },
    update(i) {
      last = i;
      s.remoteMuted = !!i.remoteMuted;
      engine.setRemoteMuted(!!i.remoteMuted);
      // Library sounds are rendered ahead of time, so they start on cue.
      const ss = i.settings;
      engine.prepare([ss?.background?.src, ...Object.values(ss?.effects ?? {}), i.slide?.sound?.open?.src, i.slide?.sound?.track?.src]);
      const slideId = i.slide?.id;
      skew = i.skew ?? 0;
      const now = serverNow();
      const fresh = slideId !== lastSlide || !lastActive;
      if (fresh) {
        seenAt = now;
        run = null;
        lastVerdict = null;
      }
      const clk = i.clock ?? i.timer;
      run = nextRun(run, clk && clk.duration !== undefined ? { ...clk, remaining: clk.remaining ?? 0, duration: clk.duration } : undefined);
      if (i.verdict !== lastVerdict) {
        // A verdict already there when the device arrives is not news.
        verdictAt = i.verdict && !fresh ? now : 0;
        lastVerdict = i.verdict ?? null;
      }
      const revealed = i.revealed ?? i.quiz?.revealed;
      const anchors: Anchors = {
        slide: i.slideAt || seenAt,
        countdown_end: countdownEnd(i.quiz, i.revealAt, clk, run.deadline),
        reveal: revealed && i.revealAt ? i.revealAt : null,
      };
      const keys: Record<StartAnchor, string> = {
        slide: '',
        countdown_end: i.quiz ? 'q' + i.quiz.started_at : 't' + run.run,
        reveal: 'r' + (anchors.reveal ?? ''),
      };
      const items = timed(i, anchors, keys);
      sched.sync(items, now);
      if (i.active && (slideId !== lastSlide || !lastActive)) {
        const open = i.slide?.sound?.open;
        if (open && !open.start && playsOn(open.target, device)) engine.play(open);
      }
      // A soundtrack with a start time waits: until then the slide plays
      // as if it had none (the background track, unless silenced).
      const own = i.slide?.sound?.track;
      const ownKey = own?.start ? items.find((x) => x.key.includes(':track:'))?.key : undefined;
      const waiting = !!ownKey && !sched.started(ownKey);
      const slide = waiting && i.slide ? { ...i.slide, sound: { ...i.slide.sound, track: undefined } } : i.slide;
      engine.setTrack(i.active ? trackFor(slide, i.settings, device) : null);
      lastSlide = slideId;
      lastActive = i.active;
      step();
    },
    setOn(on) {
      s.on = on;
      save();
      engine.setEnabled(on);
      if (on) void engine.unlock();
    },
    setVolume(v) {
      s.volume = Math.min(100, Math.max(0, Math.round(v)));
      save();
      engine.setVolume(s.volume);
    },
    setMuted(m) {
      s.muted = m;
      engine.setMuted(m);
    },
    cue(src) {
      if (src) engine.play({ src });
    },
    unlock() {
      return engine.unlock();
    },
    probe() {
      return engine.probe();
    },
    stop() {
      clearInterval(clock);
      clock = undefined;
      sched.clear();
      engine.stop();
    },
  };
}
