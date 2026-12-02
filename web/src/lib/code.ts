// Join code helpers. Codes are 4–12 digits; people type them with spaces,
// dashes or non-breaking spaces, and sometimes paste a whole join URL.

const SEPARATORS = /[\s\u00a0\u2007\u202f\-\u2013\u2014.]/g;

/** Returns the canonical digits of a typed code, or '' when invalid. */
export function normalizeCode(input: string | null | undefined): string {
  if (!input) return '';
  let s = String(input).trim();
  const m = s.match(/\/j\/([0-9 \-]+)\/?$/);
  if (m) s = m[1];
  // Full-width digits (e.g. from some IMEs) → ASCII.
  s = s.replace(/[\uff10-\uff19]/g, (d) => String.fromCharCode(d.charCodeAt(0) - 0xfee0));
  s = s.replace(SEPARATORS, '');
  return /^[0-9]{4,12}$/.test(s) ? s : '';
}

/** Formats digits in groups of three/four for display: 123 456, 1234 5678. */
export function formatCode(code: string): string {
  const c = normalizeCode(code);
  if (!c) return code ?? '';
  const size = c.length % 4 === 0 && c.length > 6 ? 4 : 3;
  const parts: string[] = [];
  for (let i = 0; i < c.length; i += size) parts.push(c.slice(i, i + size));
  return parts.join(' ');
}

/** Restricts free typing to digits and spaces, max 15 characters. */
export function sanitizeTyping(input: string): string {
  return input.replace(/[^0-9 ]/g, '').replace(/ {2,}/g, ' ').slice(0, 15);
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
