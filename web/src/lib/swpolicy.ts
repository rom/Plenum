// Service worker policy (pure, shared by the worker and the build).
//
// The worker keeps an offline app shell for participants only:
//  - participant pages (/j/<code>, /join/<code>, /<code>, /q) are network-first;
//    without network the cached shell is served, then an offline page,
//  - hashed build assets (/assets/*) are cache-first (they never change),
//  - a few static files (theme, manifest, icons) are network-first,
//  - everything else is left alone: API calls, event streams, WebSockets,
//    media, and presenter/admin pages, which must never run stale code.
// Caches are versioned by the build; an update deletes older versions.

export const CACHE_PREFIX = 'plenum-shell-';
export const SHELL_URL = '/';
export const OFFLINE_URL = '/offline.html';

/** Static files precached besides the hashed assets of the entry page. */
export const STATIC_FILES = [SHELL_URL, OFFLINE_URL, '/theme.css', '/theme-boot.js', '/manifest.webmanifest', '/favicon.svg', '/logo-mark.svg', '/icon-192.png'];

export type Strategy = 'bypass' | 'participant' | 'asset' | 'static';

// Bare codes with letters need a digit or all capitals (like the router),
// so page names such as /admin are never mistaken for codes.
const PARTICIPANT_RE = /^\/(?:(?:j|join)\/[^/]+|(?=[0-9A-Za-z]*[0-9])[0-9A-Za-z]{4,12}|[A-Z]{4,12}|q)\/?$/;
const BYPASS_PREFIXES = ['/api/', '/media/', '/metrics', '/healthz', '/readyz'];

/** Decides how the worker handles a request. */
export function classify(method: string, mode: string, url: { origin: string; pathname: string }, origin: string): Strategy {
  if (method !== 'GET' || url.origin !== origin) return 'bypass';
  const p = url.pathname;
  if (BYPASS_PREFIXES.some((b) => p.startsWith(b)) || p === '/sw.js') return 'bypass';
  if (mode === 'navigate') return PARTICIPANT_RE.test(p) ? 'participant' : 'bypass';
  if (p.startsWith('/assets/')) return 'asset';
  if (STATIC_FILES.includes(p) && p !== SHELL_URL) return 'static';
  return 'bypass';
}

export function cacheName(version: string): string {
  return CACHE_PREFIX + version;
}

/** Plenum caches other than the current one (left over from older builds). */
export function staleCaches(names: readonly string[], current: string): string[] {
  return names.filter((n) => n.startsWith(CACHE_PREFIX) && n !== current);
}

/** Lazily loaded chunks a participant needs offline: the UI translations. */
export const LANGUAGE_CHUNK = /^(?:en|sv|nb|da|fi)-[A-Za-z0-9_-]+\.js$/;

/**
 * The precache list: the static files, the /assets/ URLs referenced by the
 * built index.html (entry script, styles, preloads) and the language chunks
 * among the given asset file names. Operator views and fonts are not
 * precached; fonts are cached when first used.
 */
export function precacheList(indexHtml: string, assetFiles: readonly string[] = []): string[] {
  const out = new Set<string>(STATIC_FILES);
  for (const m of indexHtml.matchAll(/(?:src|href)="(\/assets\/[^"?#]+)[^"]*"/g)) out.add(m[1]);
  for (const f of assetFiles) if (LANGUAGE_CHUNK.test(f)) out.add('/assets/' + f);
  return [...out];
}

/** Short deterministic version id (two FNV-1a 32-bit hashes) of the build. */
export function versionOf(parts: readonly string[]): string {
  const fnv = (seed: number) => {
    let h = seed >>> 0;
    for (const part of parts) {
      for (let i = 0; i < part.length; i++) {
        h ^= part.charCodeAt(i);
        h = Math.imul(h, 0x01000193) >>> 0;
      }
      h ^= 0xff;
      h = Math.imul(h, 0x01000193) >>> 0;
    }
    return h.toString(16).padStart(8, '0');
  };
  return fnv(0x811c9dc5) + fnv(0x01234567);
}

/** Whether a network response may be stored in the shell cache. */
export function cacheable(res: { ok: boolean; type: string; headers: { get(n: string): string | null } }): boolean {
  if (!res.ok || (res.type !== 'basic' && res.type !== 'default')) return false;
  return !/no-store/i.test(res.headers.get('Cache-Control') ?? '');
}
