// Return address after signing in (the login page's `next` parameter).
// The same rules are applied again on the server for single sign-on
// (internal/server/returnpath.go); keep the two in step.

/** Where a sign-in lands when no (valid) return address is given. */
export const DEFAULT_RETURN = '/dashboard';

/** Longest return address kept (path + query). */
export const MAX_RETURN_LEN = 2048;

/** The path and query of the current page, as the login page's `next`. */
export function currentReturn(loc: { pathname: string; search: string } = location): string {
  return loc.pathname + loc.search;
}

/** Checks a return address and gives back its path and query (the
 *  fragment is dropped), or null when it is not a safe same-origin path:
 *  it must start with a single "/", stay under MAX_RETURN_LEN, contain only
 *  printable ASCII without spaces or backslashes, have no "//" or "\" in its
 *  decoded path, no encoded control characters, and resolve to `origin`.
 *  The login page itself is refused so a sign-in cannot loop. */
export function safeReturnPath(raw: string | null | undefined, origin: string = location.origin): string | null {
  if (!raw || raw.length > MAX_RETURN_LEN) return null;
  if (raw[0] !== '/' || raw[1] === '/') return null;
  // Printable ASCII only: no controls, spaces, backslashes or raw Unicode
  // (a browser's own path and query are always percent-encoded).
  if (!/^[\x21-\x5b\x5d-\x7e]+$/.test(raw)) return null;
  const noFrag = raw.split('#')[0];
  const q = noFrag.indexOf('?');
  const rawPath = q < 0 ? noFrag : noFrag.slice(0, q);
  let path: string;
  let all: string;
  try {
    path = decodeURIComponent(rawPath);
    all = decodeURIComponent(noFrag);
  } catch {
    return null; // malformed percent-encoding
  }
  if (path.includes('//') || path.includes('\\')) return null;
  // eslint-disable-next-line no-control-regex
  if (/[\x00-\x1f\x7f]/.test(all)) return null;
  let u: URL;
  try {
    u = new URL(noFrag, origin);
  } catch {
    return null;
  }
  if (u.origin !== new URL(origin).origin) return null;
  if (u.pathname === '/login') return null;
  return u.pathname + u.search;
}

/** The address to go to after signing in: the safe return path, or the
 *  default page. */
export function returnTarget(raw: string | null | undefined, origin?: string): string {
  return safeReturnPath(raw, origin) ?? DEFAULT_RETURN;
}

/** The single sign-on start URL, carrying the return path when it is not
 *  the default. */
export function ssoStartURL(base: string, next: string): string {
  return next === DEFAULT_RETURN ? base : base + '?next=' + encodeURIComponent(next);
}
