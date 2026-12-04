// Previews in the sound editors: one sound at a time on the whole page.
// Starting a preview stops the one before it (in any sound field or the
// library browser); listeners learn which source is playing so play
// buttons turn into stop buttons and back when a sound ends.

import { BUILTIN_PREFIX, DEFAULT_VOLUME, SoundEngine, type AudioLike } from './sound';

/** How long a built-in effect (no end event) counts as playing. */
const BUILTIN_MS = 1500;

export class Previewer {
  /** The source playing now, or null. */
  current: string | null = null;
  private engine: SoundEngine | null = null;
  private el: AudioLike | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private listeners = new Set<(src: string | null) => void>();

  constructor(private make: () => SoundEngine = () => new SoundEngine({ enabled: true })) {}

  /** Calls fn now and whenever the playing source changes; returns the unsubscribe function. */
  subscribe(fn: (src: string | null) => void): () => void {
    this.listeners.add(fn);
    fn(this.current);
    return () => this.listeners.delete(fn);
  }

  private emit() {
    for (const fn of this.listeners) fn(this.current);
  }

  /** Plays src, or stops it when it is the one playing (a play/stop button). */
  toggle(src: string, volume = DEFAULT_VOLUME) {
    if (this.current === src) this.stop();
    else this.play(src, volume);
  }

  /** Plays src (a library sound, upload or built-in effect) after stopping any other preview. */
  play(src: string, volume = DEFAULT_VOLUME) {
    this.halt();
    this.engine ??= this.make();
    // Called from a click: this lets the browser start audio.
    void this.engine.unlock();
    const el = this.engine.play({ src, volume });
    this.current = src;
    if (el) {
      this.el = el;
      el.onended = () => {
        if (this.el === el) this.stop();
      };
    } else if (src.startsWith(BUILTIN_PREFIX)) {
      this.timer = setTimeout(() => this.stop(), BUILTIN_MS);
    } else {
      // Nothing could play (an invalid source).
      this.current = null;
    }
    this.emit();
  }

  private halt() {
    clearTimeout(this.timer);
    this.el?.pause();
    this.el = null;
  }

  /** Stops the preview, if any. */
  stop() {
    this.halt();
    if (this.current === null) return;
    this.current = null;
    this.emit();
  }

  /** Stops and releases the audio context (the editor closes). */
  dispose() {
    this.stop();
    this.engine?.stop();
    this.engine = null;
  }
}

/** The page's previewer. */
export const previewer = new Previewer();
