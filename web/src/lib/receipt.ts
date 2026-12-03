// What the phone tells a participant about an answer.
//
//   waiting  stored on the phone, not accepted by the server yet
//            ("Waiting for connection" offline, "Sending…" online)
//   sent     the server accepted it; it is not known to be stored in the
//            database (fast mode, or a durable commit still pending)
//   saved    the server confirmed that it is stored in its database
//
// Only "saved" may show the green tick. In fast mode (live.durability:
// fast) an answer never becomes "saved".

import type { Durability, MyAnswers, Receipt } from './types';

export type ReceiptState = 'waiting' | 'sent' | 'saved';

/** Whether a server result settles a queued action (see Outbox.settled). */
export function settles(kind: string, result: unknown): boolean {
  if (kind !== 'respond') return true;
  const rc = result as Partial<Receipt> | null | undefined;
  return !(rc && rc.durability === 'durable' && !rc.saved);
}

/** Whether a receipt says the answer is stored. */
export function isSaved(rc: Partial<Receipt> | null | undefined): boolean {
  return !!rc && rc.durability === 'durable' && rc.saved === true;
}

export interface SlideReceipt {
  slideId: string;
  round: number;
  /** Queued actions for the slide not yet accepted by the server. */
  queued: number;
  /** Queued actions accepted by the server but not confirmed as stored. */
  accepted: number;
  /** Round of the last acknowledged answer, if any. */
  confirmedRound?: number;
  /** Round of the last answer confirmed as saved, if any. */
  savedRound?: number;
  /** The server's view of the participant's answers. */
  mine?: Pick<MyAnswers, 'answers' | 'entries' | 'durability' | 'unsaved'>;
}

/** The state to show for a slide, or null when there is no answer. */
export function receiptState(s: SlideReceipt): ReceiptState | null {
  if (s.queued > 0) return 'waiting';
  if (s.accepted > 0) return 'sent';
  if (s.savedRound === s.round) return 'saved';
  const m = s.mine;
  const onServer = !!m && (m.answers?.[s.slideId] !== undefined || (m.entries?.[s.slideId] ?? 0) > 0);
  if (onServer && savedOnServer(m!.durability, m!.unsaved, s.slideId)) return 'saved';
  if (s.confirmedRound === s.round || onServer) return 'sent';
  return null;
}

function savedOnServer(d: Durability | undefined, unsaved: string[] | undefined, slideId: string): boolean {
  return d === 'durable' && !(unsaved ?? []).includes(slideId);
}
