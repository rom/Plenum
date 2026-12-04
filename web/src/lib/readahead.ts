// Self-paced read-ahead (see internal/live/ahead.go). In a self-paced
// session the broadcast frame carries no questions, only their revision
// (`deck`). Each phone fetches its own window: the questions it has reached,
// the one it is on and the next few along every branch, so moving on stays
// instant and works for a while offline. The phone walks its skip logic
// over the participant's question order (ids only) and stops where it has
// no content yet.
import { END_SURVEY, branchTarget } from './branching';
import type { KV } from './storage';
import type { Answer, Slide } from './types';

/** A participant's window onto a self-paced session (POST /live/{code}/ahead). */
export interface AheadView {
  /** Revision of the self-paced questions; the frame carries the same value. */
  deck: string;
  /** Ids of every self-paced question in this participant's order. */
  order: string[];
  /** The server's view of the participant's path (ids), for the total. */
  path: string[];
  /** Some slide has skip logic: the total is an estimate. */
  branching?: boolean;
  /** The questions handed out to this participant. */
  slides: Slide[];
}

export interface KnownPath {
  /** Ids of the questions on the participant's path that the phone has. */
  path: string[];
  /** The next question on the path whose content has not arrived yet, or null at the end. */
  stop: string | null;
}

/**
 * The participant's path over their question order: the same walk as the
 * server's (rules in order, then "otherwise", invalid or backward targets
 * fall back to the next question), stopping at the first question the phone
 * has not received.
 */
export function aheadPath(view: Pick<AheadView, 'order' | 'slides'> | null, answerOf: (id: string) => Answer | undefined): KnownPath {
  const path: string[] = [];
  if (!view) return { path, stop: null };
  const pos = new Map(view.order.map((id, k) => [id, k]));
  const known = new Map(view.slides.map((s) => [s.id, s]));
  for (let k = 0; k < view.order.length; ) {
    const id = view.order[k];
    const s = known.get(id);
    if (!s) return { path, stop: id };
    path.push(id);
    const t = branchTarget(s, answerOf(id));
    if (t === END_SURVEY) break;
    const j = t ? pos.get(t) : undefined;
    k = j !== undefined && j > k ? j : k + 1;
  }
  return { path, stop: null };
}

/** The question after slideId on the known path: the stop, or END_SURVEY at the end. */
export function nextOnPath(p: KnownPath, slideId: string): string {
  const i = p.path.indexOf(slideId);
  if (i < 0) return END_SURVEY;
  return i + 1 < p.path.length ? p.path[i + 1] : (p.stop ?? END_SURVEY);
}

/**
 * How many questions the participant's path has: exact when the phone knows
 * all of it, otherwise the known part plus what the server's path has from
 * the stop onwards.
 */
export function pathTotal(p: KnownPath, serverPath: string[]): number {
  if (!p.stop) return p.path.length;
  const i = serverPath.indexOf(p.stop);
  return p.path.length + (i >= 0 ? serverPath.length - i : 1);
}

/**
 * Merges a fresh window into the phone's: the server's copies win; questions
 * the phone already had stay (after a server restart it may send fewer)
 * unless they left the order (deleted or hidden).
 */
export function mergeAhead(prev: AheadView | null, next: AheadView): AheadView {
  if (!prev) return next;
  const inOrder = new Set(next.order);
  const fresh = new Map(next.slides.map((s) => [s.id, s]));
  for (const s of prev.slides) if (inOrder.has(s.id) && !fresh.has(s.id)) fresh.set(s.id, s);
  const slides = next.order.map((id) => fresh.get(id)).filter((s): s is Slide => !!s);
  return { ...next, slides };
}

const PREFIX = 'plenum:ahead:';
export const MAX_AHEAD_BYTES = 512 * 1024;
export const MAX_AHEAD_AGE_MS = 12 * 60 * 60 * 1000;

/** Keeps the window on the phone, so an offline reload can go on answering. */
export function saveAhead(kv: KV, code: string, view: AheadView, now = Date.now()): boolean {
  if (!code || !view || !Array.isArray(view.order) || !Array.isArray(view.slides)) return false;
  try {
    const raw = JSON.stringify({ at: now, view });
    if (raw.length > MAX_AHEAD_BYTES) return false;
    kv.setItem(PREFIX + code, raw);
    return true;
  } catch {
    return false;
  }
}

/** The saved window for code, if recent and well formed. */
export function loadAhead(kv: KV, code: string, now = Date.now()): AheadView | null {
  let raw: string | null;
  try {
    raw = kv.getItem(PREFIX + code);
  } catch {
    return null;
  }
  if (!raw) return null;
  try {
    const s = JSON.parse(raw) as { at: number; view: AheadView };
    const age = now - s.at;
    if (typeof s.at !== 'number' || age < 0 || age > MAX_AHEAD_AGE_MS) throw new Error('stale');
    const v = s.view;
    if (!v || typeof v.deck !== 'string' || !Array.isArray(v.order) || !Array.isArray(v.slides) || !Array.isArray(v.path)) throw new Error('bad');
    return v;
  } catch {
    try {
      kv.removeItem(PREFIX + code);
    } catch {
      /* ignore */
    }
    return null;
  }
}
