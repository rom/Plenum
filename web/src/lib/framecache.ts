// Last participant frame per join code, kept on the phone so that a
// participant who reloads without network (the offline app shell) still
// sees the current question and their queued answers instead of a spinner.
// Frames hold only what every participant sees (no personal data).

import type { KV } from './storage';

const PREFIX = 'plenum:frame:';
export const MAX_FRAME_BYTES = 256 * 1024;
export const MAX_FRAME_AGE_MS = 12 * 60 * 60 * 1000;

interface Saved {
  at: number;
  frame: { type: string; code: string };
}

/** Saves a frame; false when it is too large or storage refuses it. */
export function saveFrame(kv: KV, code: string, frame: { type: string; code: string }, now = Date.now()): boolean {
  if (!code || frame?.type !== 'state' || frame.code !== code) return false;
  try {
    const raw = JSON.stringify({ at: now, frame } satisfies Saved);
    if (raw.length > MAX_FRAME_BYTES) return false;
    kv.setItem(PREFIX + code, raw);
    return true;
  } catch {
    return false;
  }
}

/** Loads a saved frame for code if it is recent and well formed. */
export function loadFrame<T>(kv: KV, code: string, now = Date.now()): T | null {
  let raw: string | null;
  try {
    raw = kv.getItem(PREFIX + code);
  } catch {
    return null;
  }
  if (!raw) return null;
  try {
    const s = JSON.parse(raw) as Saved;
    const age = now - s.at;
    if (typeof s.at !== 'number' || age < 0 || age > MAX_FRAME_AGE_MS) throw new Error('stale');
    if (!s.frame || s.frame.type !== 'state' || s.frame.code !== code) throw new Error('bad');
    return s.frame as T;
  } catch {
    try {
      kv.removeItem(PREFIX + code);
    } catch {
      /* ignore */
    }
    return null;
  }
}
