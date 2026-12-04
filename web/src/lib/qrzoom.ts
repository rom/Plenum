// Enlarged join QR codes. Presenters and administrators can click (or press
// Enter or Space on) a join QR code to show it as large as the window
// allows, with the join link and code in large text underneath, for people
// at the back of the room or in front of a small screen. The overlay only
// exists in the window where it was opened: nothing is sent to the server,
// so the phones and other screens do not change.

import { displayHost, displayURL, formatCode } from './code';

/** Keys that open a QR code shown as a button; they must not also reach the presenter shortcuts (Space is "next slide"). */
export function opensZoom(key: string): boolean {
  return key === 'Enter' || key === ' ' || key === 'Spacebar';
}

export interface Focusable {
  focus(): void;
}

/**
 * Keeps Tab inside the overlay. Returns the element to focus instead of the
 * browser's next one, or null when Tab may move on (it stays inside).
 */
export function trapTab<T extends Focusable>(items: readonly T[], active: unknown, back: boolean): T | null {
  if (!items.length) return null;
  const first = items[0];
  const last = items[items.length - 1];
  const at = items.indexOf(active as T);
  if (at < 0) return back ? last : first;
  if (back && at === 0) return last;
  if (!back && at === items.length - 1) return first;
  return null;
}

/** Elements Tab can reach inside the overlay. */
export const FOCUSABLE = 'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

export interface ZoomTexts {
  /** Scan-only links (QR-only presentations): the link as text, for people who cannot scan. */
  qrOnly: boolean;
  /** The address to open, without the scheme. */
  link: string;
  /** The server's host, for "join at". */
  host: string;
  /** The session code, grouped for reading ("123 456"); empty when typing it does not work. */
  code: string;
}

/**
 * What is written under the enlarged QR code: the code and where to type it,
 * or (for QR-only presentations, and links without a code) the link itself.
 */
export function zoomTexts(url: string, code?: string): ZoomTexts {
  const c = code ? formatCode(code) : '';
  return { qrOnly: !c, link: displayURL(url), host: displayHost(url), code: c };
}
