// Phone remote control: token handling and which controls to offer.
//
// The remote link is /remote#<token>. The fragment never reaches the server
// (no access logs, no Referer), so the page moves the token into
// sessionStorage and removes it from the address bar at once.

import { isInteractive } from './slides';
import type { LiveState, QuestionView, Slide } from './types';

export const REMOTE_STORAGE_KEY = 'plenum:remote-token';

// Signed token: "r1:<id>:<id>:<unix>:<key>.<mac>", URL-safe characters only.
const TOKEN_RE = /^r1:[A-Za-z0-9_:-]{8,400}\.[A-Za-z0-9_-]{16,64}$/;

/** Reports whether s looks like a remote token (the server does the real check). */
export function isRemoteToken(s: unknown): s is string {
  return typeof s === 'string' && TOKEN_RE.test(s);
}

/**
 * Picks the token from the URL fragment (a freshly scanned link) or from
 * storage (a reload). fromHash tells the caller to store it and clean the URL.
 */
export function takeRemoteToken(hash: string, stored: string | null): { token: string | null; fromHash: boolean } {
  let h = (hash ?? '').replace(/^#/, '');
  try {
    h = decodeURIComponent(h);
  } catch {
    h = '';
  }
  if (isRemoteToken(h)) return { token: h, fromHash: true };
  return { token: isRemoteToken(stored) ? stored : null, fromHash: false };
}

export interface RemoteControls {
  results: boolean;
  lock: boolean;
  reveal: boolean;
  timer: boolean;
  /** Phase to switch to on prediction and before/after slides ('' for none). */
  phase: '' | 'predict' | 'before' | 'after';
}

/** Which slide controls the remote shows for the current slide. */
export function remoteControls(slide: Slide | undefined, state: LiveState | undefined, phase = ''): RemoteControls {
  const none: RemoteControls = { results: false, lock: false, reveal: false, timer: false, phase: '' };
  if (!slide || !state || !isInteractive(slide.type)) return none;
  const quiz = slide.type === 'quiz';
  const numberReveal = slide.type === 'number' && slide.correct_value != null;
  const out: RemoteControls = { results: true, lock: !quiz, reveal: (quiz || numberReveal) && !state.revealed, timer: quiz, phase: '' };
  // Prediction: reveal opens reflections; before/after: switch phases.
  if (slide.type === 'prediction') {
    if (phase === 'reflect') out.phase = 'predict';
    else out.reveal = true;
  }
  if (slide.type === 'before_after') out.phase = phase === 'after' ? 'before' : 'after';
  return out;
}

/** Questions to moderate on the phone: pending first, then the rest; hidden last. */
export function remoteQuestions(qs: QuestionView[] | undefined): QuestionView[] {
  const rank = (q: QuestionView) => (q.status === 'pending' ? 0 : q.status === 'hidden' ? 2 : 1);
  return (qs ?? []).slice().sort((a, b) => rank(a) - rank(b));
}
