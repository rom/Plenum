// Emoji bubbles for reactions on the big screen. A frame carries the
// reactions received since the previous frame (the server clears them after
// each broadcast), so each frame's counts start one burst. This module holds
// the state outside Svelte's reactivity so that a burst is added exactly
// once per frame, however often the component re-renders.

export const REACTION_EMOJI: Record<string, string> = { like: '👍', love: '❤️', laugh: '😂', wow: '😮', clap: '👏' };

/** At most this many bubbles start per frame, across all kinds. */
export const MAX_PER_BURST = 12;
/** At most this many bubbles are on screen at once; the oldest go first. */
export const MAX_ON_SCREEN = 40;
/** Bubbles are removed after this long even if animationend never fires. */
export const BUBBLE_TTL_MS = 6000;

export interface Bubble {
  id: number;
  e: string;
  /** Horizontal position in percent of the stage width. */
  x: number;
  /** Animation duration in seconds. */
  d: number;
  /** Start delay in seconds, so a burst rises as a stream, not a block. */
  delay: number;
  /** Font size in rem. */
  s: number;
}

/**
 * Bubbles keeps the bubbles on screen. add() ignores counts it has already
 * seen (the same object again, as when a component re-runs without a new
 * frame), so a burst can never repeat.
 */
export class Bubbles {
  list: Bubble[] = [];
  private seq = 0;
  private last: object | undefined;

  /** Adds the burst for counts and returns the new list (unchanged when nothing was added). */
  add(counts: Record<string, number> | undefined): Bubble[] {
    if (!counts || counts === this.last) return this.list;
    this.last = counts;
    const kinds = Object.entries(counts).filter(([k, n]) => REACTION_EMOJI[k] && Number.isFinite(n) && n > 0);
    const total = kinds.reduce((a, [, n]) => a + n, 0);
    if (!total) return this.list;
    // Share the burst between kinds in proportion, at least one each (there
    // are fewer kinds than MAX_PER_BURST), trimming the largest shares.
    const budget = Math.min(total, MAX_PER_BURST);
    const shares = kinds.map(([, n]) => Math.max(1, Math.round((n / total) * budget)));
    for (let sum = shares.reduce((a, b) => a + b, 0); sum > budget; sum--) shares[shares.indexOf(Math.max(...shares))]--;
    const add: Bubble[] = [];
    for (const [j, [k]] of kinds.entries()) {
      for (let i = 0; i < shares[j]; i++) {
        const id = ++this.seq;
        add.push({
          id,
          e: REACTION_EMOJI[k],
          x: 62 + ((id * 37) % 33),
          d: 2.8 + (id % 5) * 0.35,
          delay: Math.min(1.2, add.length * 0.12),
          s: 1.6 + (id % 3) * 0.5,
        });
      }
    }
    this.list = [...this.list, ...add].slice(-MAX_ON_SCREEN);
    return this.list;
  }

  /** Removes one bubble (its animation ended); returns the new list. */
  remove(id: number): Bubble[] {
    if (!this.list.some((b) => b.id === id)) return this.list;
    this.list = this.list.filter((b) => b.id !== id);
    return this.list;
  }

  /** Removes the given bubbles (the fallback timer); returns the new list. */
  removeAll(ids: Set<number>): Bubble[] {
    const next = this.list.filter((b) => !ids.has(b.id));
    if (next.length !== this.list.length) this.list = next;
    return this.list;
  }
}
