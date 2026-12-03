// Embed links and integrations.
//
// An embed link is /embed#<token>: the big screen of one presentation,
// read-only, for iframes in PowerPoint, Teams, Zoom or an intranet page.
// Like the phone remote, the token lives in the URL fragment (never sent
// to the server, never in access logs or Referer headers) and is moved to
// sessionStorage when the page opens.

export const EMBED_STORAGE_KEY = 'plenum:embed-token';

// Signed token: "e1:<id>:<id>:<unix>:<key>.<mac>", URL-safe characters only.
const TOKEN_RE = /^e1:[A-Za-z0-9_:-]{8,400}\.[A-Za-z0-9_-]{16,64}$/;

/** Reports whether s looks like an embed token (the server does the real check). */
export function isEmbedToken(s: unknown): s is string {
  return typeof s === 'string' && TOKEN_RE.test(s);
}

/** Picks the token from the fragment (fresh link) or storage (reload). */
export function takeEmbedToken(hash: string, stored: string | null): { token: string | null; fromHash: boolean } {
  let h = (hash ?? '').replace(/^#/, '');
  try {
    h = decodeURIComponent(h);
  } catch {
    h = '';
  }
  if (isEmbedToken(h)) return { token: h, fromHash: true };
  return { token: isEmbedToken(stored) ? stored : null, fromHash: false };
}

/** The HTML snippet a presenter pastes into an intranet page or LMS. */
export function iframeSnippet(url: string, title: string, sound = false): string {
  const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  return `<iframe src="${esc(url)}" title="${esc(title)}" width="960" height="540" style="border:0" allow="${sound ? 'autoplay; fullscreen' : 'fullscreen'}"></iframe>`;
}

/** Adds the "sound" option to an embed link (before its #token). */
export function withSound(url: string, sound: boolean): string {
  if (!sound) return url;
  const i = url.indexOf('#');
  const [base, frag] = i < 0 ? [url, ''] : [url.slice(0, i), url.slice(i)];
  return base + (base.includes('?') ? '&' : '?') + 'sound=1' + frag;
}

/**
 * Reads the deck link of /present-from?url=… . Only https links are
 * accepted here; the server applies the host allow-list and SSRF checks.
 */
export function presentFromLink(search: string): string | null {
  const raw = new URLSearchParams(search).get('url');
  if (!raw || raw.length > 2048) return null;
  try {
    const u = new URL(raw.trim());
    if (u.protocol !== 'https:' || !u.hostname || u.username || u.password) return null;
    return u.toString();
  } catch {
    return null;
  }
}

/** The host part shown to the user before anything is downloaded. */
export function linkHost(link: string): string {
  try {
    return new URL(link).hostname;
  } catch {
    return '';
  }
}

/** The part of the API client the embed link helpers use. */
export interface EmbedAPI {
  post<T>(path: string, body: unknown): Promise<T>;
  del(path: string): Promise<unknown>;
}

/** Whether a dialog should create a (new) embed link before showing it. */
export function needsEmbedLink(link: { expires_at: number } | null, now: number): boolean {
  return !link || link.expires_at < now + 60_000;
}

/** Creates an embed link (shared by the embed dialog and the "Use in…" panel). */
export function createEmbedLink<T>(api: EmbedAPI, presentationID: string): Promise<T> {
  return api.post<T>('/api/v1/presentations/' + encodeURIComponent(presentationID) + '/embed', {});
}

/** Revokes every embed link of a presentation. */
export function revokeEmbedLinks(api: EmbedAPI, presentationID: string): Promise<unknown> {
  return api.del('/api/v1/presentations/' + encodeURIComponent(presentationID) + '/embed');
}

/** Integration ids as returned by GET /api/v1/admin/integrations. */
export const INTEGRATION_IDS = ['powerpoint', 'google-slides', 'teams', 'zoom'] as const;
export type IntegrationId = (typeof INTEGRATION_IDS)[number];

/** Where an administrator registers each integration (see docs/INTEGRATIONS.md). */
export function registerWhere(id: string): string {
  switch (id) {
    case 'powerpoint':
      return 'https://admin.microsoft.com';
    case 'teams':
      return 'https://admin.teams.microsoft.com';
    case 'zoom':
      return 'https://marketplace.zoom.us';
    case 'google-slides':
      return 'https://script.google.com';
  }
  return '';
}
