// Join code helpers. Codes are 4–12 characters: random codes are digits,
// presenter-chosen codes may also use the letters A–Z ("MATH101"). Codes
// are case-insensitive (shown in upper case); people type them with
// spaces, dashes or non-breaking spaces, and sometimes paste a whole join
// URL.

const SEPARATORS = /[\s   \-–—.]/g;

/** Returns the canonical (upper case) code of typed input, or '' when invalid. */
export function normalizeCode(input: string | null | undefined): string {
  if (!input) return '';
  let s = String(input).trim();
  const m = s.match(/\/j\/([0-9A-Za-z \-]+)\/?$/);
  if (m) s = m[1];
  // Full-width digits (e.g. from some IMEs) → ASCII.
  s = s.replace(/[０-９]/g, (d) => String.fromCharCode(d.charCodeAt(0) - 0xfee0));
  s = s.replace(SEPARATORS, '').toUpperCase();
  return /^[0-9A-Z]{4,12}$/.test(s) ? s : '';
}

/** Formats numeric codes in groups of three/four for display (123 456,
 * 1234 5678); codes with letters are shown as they are (MATH101). */
export function formatCode(code: string): string {
  const c = normalizeCode(code);
  if (!c) return code ?? '';
  if (!/^[0-9]+$/.test(c)) return c;
  const size = c.length % 4 === 0 && c.length > 6 ? 4 : 3;
  const parts: string[] = [];
  for (let i = 0; i < c.length; i += size) parts.push(c.slice(i, i + size));
  return parts.join(' ');
}

/** Restricts free typing to letters, digits and single spaces (letters
 * in upper case), max 15 characters. */
export function sanitizeTyping(input: string): string {
  return input
    .replace(/[^0-9A-Za-z ]/g, '')
    .toUpperCase()
    .replace(/ {2,}/g, ' ')
    .slice(0, 15);
}

/** Builds the public join URL for a code. */
export function joinURL(publicURL: string, code: string): string {
  return publicURL.replace(/\/+$/, '') + '/j/' + normalizeCode(code);
}

/** Pretty host for the join bar ("plenum.example.com"). */
export function displayHost(publicURL: string): string {
  try {
    const u = new URL(publicURL);
    return u.host;
  } catch {
    return publicURL;
  }
}

/** A join URL without its scheme, for reading aloud or typing
 * ("plenum.example.com/q#k3m9…"). */
export function displayURL(url: string): string {
  return url.replace(/^https?:\/\//, '');
}

/** QR join tokens: 16 characters of the server's pseudonym alphabet. */
export function isQRToken(s: unknown): s is string {
  return typeof s === 'string' && /^[a-kmnp-z2-9]{16}$/.test(s);
}

/** Reads the QR join token from a /q#<token> location hash. */
export function qrTokenFromHash(hash: string): string | null {
  const tok = (hash || '').replace(/^#/, '').trim();
  return isQRToken(tok) ? tok : null;
}
