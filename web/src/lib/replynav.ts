// Scrolling and zooming the reply lists of the big screen: open text
// answers, prediction reflections, quadrant notes and Q&A questions. The
// presenter scrolls (the index of the first reply the big screen shows)
// and zooms one reply; the server keeps both in the presenter state
// (`replies_scroll`, `replies_zoom`, `replies_unzoom`), so every big
// screen follows. These helpers are free of the DOM so they can be tested.

import type { EntryView, QuestionView, SlideType } from './types';

/** A reply shown enlarged on the big screen (the frame's `replies.zoom`). */
export interface ZoomedReply {
  kind: 'entry' | 'question';
  id: string;
  body: string;
  /** Participants who gave an entry (grouped replies). */
  count?: number;
  area?: string;
  votes?: number;
  answered?: boolean;
}

/** The frame's `replies`: absent when the list is at the top and nothing is zoomed. */
export interface RepliesView {
  top: number;
  zoom?: ZoomedReply;
}

/** Slide types whose reply list the big screen scrolls. */
export function scrollsReplies(t: SlideType | undefined): boolean {
  return t === 'open_text' || t === 'prediction' || t === 'qa';
}

/** Slide types whose replies can be zoomed. */
export function zoomsReplies(t: SlideType | undefined): boolean {
  return scrollsReplies(t) || t === 'quadrant_notes';
}

/** The replies the big screen may show, in its order (as the server's replyList). */
export function screenReplies(o: {
  type: SlideType | undefined;
  entries?: EntryView[];
  questions?: QuestionView[];
  resultsVisible: boolean;
  revealed?: boolean;
}): ZoomedReply[] {
  if (o.type === 'qa') {
    return (o.questions ?? [])
      .filter((q) => q.status === 'visible' || q.status === 'answered')
      .map((q) => ({ kind: 'question', id: q.id, body: q.body, votes: q.votes, answered: q.status === 'answered' }));
  }
  if (!zoomsReplies(o.type) || !o.resultsVisible || (o.type === 'prediction' && !o.revealed)) return [];
  return (o.entries ?? [])
    .filter((e) => !e.status || e.status === 'visible')
    .map((e) => ({ kind: 'entry', id: e.id, body: e.body, count: e.count ?? 1, area: e.area }));
}

/** A first-reply index kept within a list of total replies. */
export function clampTop(top: number, total: number): number {
  if (!Number.isFinite(top) || total <= 0) return 0;
  return Math.min(Math.max(0, Math.round(top)), total - 1);
}

/**
 * The new first reply for a key: arrows move one, PageUp/PageDown a page,
 * Home to the start, End to the last page; null for any other key (or the page keys
 * when they are not taken, as on the big screen, where clickers send
 * them to change slides).
 */
export function keyTop(key: string, top: number, total: number, page = 5, pageKeys = true): number | null {
  const step = Math.max(1, page);
  switch (key) {
    case 'ArrowDown':
      return clampTop(top + 1, total);
    case 'ArrowUp':
      return clampTop(top - 1, total);
    case 'PageDown':
      return pageKeys ? clampTop(top + step, total) : null;
    case 'PageUp':
      return pageKeys ? clampTop(top - step, total) : null;
    case 'Home':
      return 0;
    case 'End':
      // The last page, so the end of the list fills the screen.
      return clampTop(total - step, total);
  }
  return null;
}

/** Wheel movement in whole replies: `unit` pixels per reply; the rest is carried over. */
export function wheelSteps(carry: number, delta: number, unit = 80): { steps: number; carry: number } {
  const sum = carry + (Number.isFinite(delta) ? delta : 0);
  const steps = Math.trunc(sum / unit);
  return { steps, carry: sum - steps * unit };
}

/** The index of the first item whose bottom is below scrollTop (item tops and heights in list pixels). */
export function topIndex(items: { top: number; height: number }[], scrollTop: number): number {
  for (let i = 0; i < items.length; i++) if (items[i].top + items[i].height > scrollTop + 1) return i;
  return Math.max(0, items.length - 1);
}

export interface Throttle<T> {
  /** Sends v now, or at the end of the current wait (the last value wins). */
  push(v: T): void;
  cancel(): void;
}

/** A timer source (tests pass their own). */
export interface Clock {
  set(fn: () => void, ms: number): unknown;
  clear(id: unknown): void;
}

// The browser's timers must be called as plain functions, not as methods.
const timers: Clock = {
  set: (fn, ms) => setTimeout(fn, ms),
  clear: (id) => clearTimeout(id as ReturnType<typeof setTimeout>),
};

/** Sends at most once per `ms`, always ending with the last value pushed. */
export function throttle<T>(send: (v: T) => void, ms = 250, clock: Clock = timers): Throttle<T> {
  let timer: unknown;
  let pending: { v: T } | null = null;
  const tick = () => {
    timer = undefined;
    if (pending) {
      const p = pending;
      pending = null;
      send(p.v);
      timer = clock.set(tick, ms);
    }
  };
  return {
    push(v) {
      if (timer === undefined) {
        send(v);
        timer = clock.set(tick, ms);
      } else pending = { v };
    },
    cancel() {
      if (timer !== undefined) clock.clear(timer);
      timer = undefined;
      pending = null;
    },
  };
}
