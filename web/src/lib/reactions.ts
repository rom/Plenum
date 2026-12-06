// Emoji reactions: the sets participants can send (as internal/model
// reactions.go), the running totals the presenter console shows, and the
// emoji bubbles on the big screen.
//
// A reaction is the id of an emoji of the picture library ("1f44f", code
// points in hex). The keys of the first version ("like", "clap", …) still
// mean their emoji.
//
// Bubbles: a frame carries the reactions received since the previous frame
// (the server clears them after each broadcast), so each frame's counts
// start one burst. This module holds the state outside Svelte's reactivity
// so that a burst is added exactly once per frame, however often the
// component re-renders.

import { emojiChars } from './artref';

/** The emoji of the first version's keys. */
export const REACTION_EMOJI: Record<string, string> = { like: '👍', love: '❤️', laugh: '😂', wow: '😮', clap: '👏' };
/** The first version's keys and their emoji ids. */
export const LEGACY_REACTIONS: Record<string, string> = { like: '1f44d', love: '2764-fe0f', laugh: '1f602', wow: '1f62e', clap: '1f44f' };
/** The standard set (as model.DefaultReactions). */
export const DEFAULT_REACTIONS = ['1f44d', '2764-fe0f', '1f602', '1f62e', '1f44f'];
/** A set has 1 to MAX_REACTIONS emoji (as the server checks). */
export const MAX_REACTIONS = 8;

/** The canonical key of a reaction: an emoji id ("emoji:" references and first-version keys mapped); '' when it is none. */
export function reactionKey(k: string | undefined | null): string {
  if (!k) return '';
  const s = k.trim().toLowerCase();
  if (LEGACY_REACTIONS[s]) return LEGACY_REACTIONS[s];
  const id = s.startsWith('emoji:') ? s.slice(6) : s;
  return emojiChars(id) ? id : '';
}

/** The characters of a reaction ('' when it is none). */
export function reactionChar(k: string): string {
  return REACTION_EMOJI[k] ?? emojiChars(reactionKey(k));
}

/** i18n keys of the standard emoji's names (the others are named by the emoji library). */
const LEGACY_NAME: Record<string, string> = Object.fromEntries(Object.entries(LEGACY_REACTIONS).map(([k, id]) => [id, 'reaction.' + k]));

/**
 * The accessible name of a reaction: the standard emoji have their own
 * text; others take the library's name (lookup, once the emoji library is
 * loaded) or a generic fallback.
 */
export function reactionName(k: string, t: (key: string) => string, lookup?: (id: string) => string | undefined): string {
  const id = reactionKey(k);
  if (LEGACY_NAME[id]) return t(LEGACY_NAME[id]);
  return lookup?.(id) || t('reaction.emoji');
}

/** Whether naming a set needs the emoji library (an emoji outside the standard set). */
export function needsLibrary(set: readonly string[] | undefined): boolean {
  return !!set?.some((k) => !LEGACY_NAME[reactionKey(k)]);
}

interface SlideLike { reaction_mode?: string; reaction_set?: string[] }
interface SettingsLike { reactions?: boolean; reaction_set?: string[] }

/** The set participants can send on a slide (as model.Settings.ReactionSetFor); [] when off. */
export function reactionSetFor(settings: SettingsLike, slide?: SlideLike | null): string[] {
  if (!settings.reactions) return [];
  if (slide?.reaction_mode === 'off') return [];
  if (slide?.reaction_mode === 'custom' && slide.reaction_set?.length) return slide.reaction_set;
  return settings.reaction_set?.length ? settings.reaction_set : DEFAULT_REACTIONS;
}

/** Adds an emoji to a set (no repeats, at most MAX_REACTIONS); returns the new set. */
export function addReaction(set: readonly string[], k: string): string[] {
  const id = reactionKey(k);
  if (!id || set.includes(id) || set.length >= MAX_REACTIONS) return [...set];
  return [...set, id];
}

/** Moves the emoji at i by dir (-1 earlier, 1 later); returns the new set. */
export function moveReaction(set: readonly string[], i: number, dir: -1 | 1): string[] {
  const j = i + dir;
  const out = [...set];
  if (i < 0 || i >= out.length || j < 0 || j >= out.length) return out;
  [out[i], out[j]] = [out[j], out[i]];
  return out;
}

/**
 * The running totals to show, as [emoji id, count]: every emoji received
 * on the slide (count > 0), in the order of the set, then any others (sent
 * before the set changed) by count.
 */
export function totalsList(set: readonly string[] | undefined, totals: Record<string, number> | undefined): [string, number][] {
  if (!totals) return [];
  const sum = new Map<string, number>();
  for (const [k, n] of Object.entries(totals)) {
    const id = reactionKey(k);
    if (!id || !Number.isFinite(n) || n <= 0) continue;
    sum.set(id, (sum.get(id) ?? 0) + Math.floor(n));
  }
  const order = (set ?? []).map(reactionKey);
  return [...sum.entries()].sort((a, b) => {
    const ia = order.indexOf(a[0]);
    const ib = order.indexOf(b[0]);
    if (ia >= 0 && ib >= 0) return ia - ib;
    if (ia >= 0 || ib >= 0) return ia >= 0 ? -1 : 1;
    return b[1] - a[1] || a[0].localeCompare(b[0]);
  });
}

/** The total number of reactions in a totals list. */
export function totalOf(list: [string, number][]): number {
  return list.reduce((a, [, n]) => a + n, 0);
}

/**
 * Whether a screen reader should hear about new reactions now: at most
 * once per gap (ms), and only when the total grew.
 */
export function shouldAnnounce(prevTotal: number, total: number, lastAt: number, now: number, gap = 30000): boolean {
  return total > prevTotal && now - lastAt >= gap;
}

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
    const kinds = Object.entries(counts).filter(([k, n]) => reactionChar(k) && Number.isFinite(n) && n > 0);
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
          e: reactionChar(k),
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
