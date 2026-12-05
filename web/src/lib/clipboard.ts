// Copying text to the clipboard. The Clipboard API is missing on plain-HTTP
// origins and can be refused by the browser; callers then show the text in
// a read-only field, selected, so the person can copy it themselves.

import { normalizeCode } from './code';

/** The part of `navigator` this module uses (tests pass a stand-in). */
export interface ClipboardHost {
  clipboard?: { writeText?: (text: string) => Promise<void> };
}

/** Copies text. Resolves true when it was copied, false when the
 * Clipboard API is unavailable or refused (show the manual fallback). */
export async function copyText(text: string, host: ClipboardHost | undefined = globalThis.navigator): Promise<boolean> {
  const write = host?.clipboard?.writeText;
  if (typeof write !== 'function') return false;
  try {
    await write.call(host!.clipboard, text);
    return true;
  } catch {
    return false;
  }
}

/** What "copy the code" puts on the clipboard: the bare code people type
 * (no grouping spaces), or the join link when the presentation is joined
 * by QR code only (there is no code to type then). */
export function codeCopyText(code: string, qrOnly: boolean, link: string): string {
  if (qrOnly) return link;
  return normalizeCode(code) || code;
}
