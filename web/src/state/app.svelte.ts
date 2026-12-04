import { api, ApiError } from '../lib/api';
import { match, needsReroute, type Match } from '../lib/router';
import { store } from '../lib/storage';
import type { Info, Me } from '../lib/types';
import { isPref, legacyChoice, pickPref, PREF_KEY, resolveTheme, SYNCED_KEY } from '../lib/uitheme';

export const app = $state({
  route: match(location.pathname) as Match,
  info: null as Info | null,
  me: null as Me | null,
  meLoaded: false,
  // The appearance in effect (lib/uitheme.ts): the user's choice or the
  // organisation default, cached on this device for the next first paint.
  themePref: pickPref({ signedIn: false, cached: store.get(PREF_KEY) }),
  toast: null as { text: string; kind: 'ok' | 'error' } | null,
  announce: '',
});

export function navigate(path: string, replace = false) {
  if (path === location.pathname + location.search) return;
  if (replace) history.replaceState(null, '', path);
  else history.pushState(null, '', path);
  routedPath = here();
  app.route = match(location.pathname);
  window.scrollTo(0, 0);
}

// The location the current route was built for. Following an in-page link
// (#section) also fires popstate; the view must not be rebuilt then, or it
// loses its state (for example the selected admin tab).
const here = () => location.pathname + location.search + location.hash;
let routedPath = here();
window.addEventListener('popstate', () => {
  const now = here();
  const reroute = needsReroute(routedPath, now, (id) => !!document.getElementById(id));
  routedPath = now;
  if (reroute) app.route = match(location.pathname);
});

/** Intercepts clicks on same-origin <a> links for client-side navigation. */
export function linkHandler(e: MouseEvent) {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = (e.target as HTMLElement).closest('a');
  if (!a || a.target || a.hasAttribute('download') || a.origin !== location.origin) return;
  const href = a.getAttribute('href') ?? '';
  if (!href.startsWith('/') || href.startsWith('/api/') || href.startsWith('/media/')) return;
  e.preventDefault();
  navigate(href);
}

export async function loadInfo() {
  try {
    app.info = await api.get<Info>('/api/v1/info');
  } catch {
    /* offline: views cope without info */
  }
}

export async function loadMe(): Promise<Me | null> {
  try {
    const me = await api.get<Me>('/api/v1/auth/me');
    api.csrf = me.csrf;
    app.me = me;
  } catch (e) {
    if (!(e instanceof ApiError) || e.status !== 401) console.warn('auth/me failed', e);
    app.me = null;
  }
  app.meLoaded = true;
  return app.me;
}

export function can(perm: string): boolean {
  return !!app.me?.permissions.includes(perm);
}

let toastTimer: ReturnType<typeof setTimeout> | undefined;
export function toast(text: string, kind: 'ok' | 'error' = 'ok') {
  app.toast = { text, kind };
  app.announce = text;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (app.toast = null), 3500);
}

/**
 * Changes the appearance: at once on this device, and for the signed-in
 * user on the server (all their devices). Rejects when the server refuses.
 */
export async function setThemePref(p: string): Promise<void> {
  if (!isPref(p)) return;
  app.themePref = p;
  store.set(PREF_KEY, p);
  if (!app.me || app.me.mfa_pending) return;
  await api.put('/api/v1/auth/appearance', { theme: p });
  app.me.user.ui_theme = p;
  store.set(SYNCED_KEY, '1');
}

/**
 * Follows the account and the organisation default once they are known
 * (called whenever the account or /api/v1/info changes).
 */
export function syncThemePref(): void {
  const signedIn = !!app.me && !app.me.mfa_pending;
  const user = app.me?.user.ui_theme || undefined;
  if (signedIn) {
    // A light or dark choice from the header button of an older version
    // (kept only on this device) becomes the account's choice, once.
    const legacy = legacyChoice(store.get(PREF_KEY), store.get(SYNCED_KEY), user);
    if (legacy) {
      setThemePref(legacy).catch(() => {});
      return;
    }
  }
  const p = pickPref({ signedIn, user, org: app.info?.app_theme, cached: store.get(PREF_KEY) });
  app.themePref = p;
  if (signedIn) {
    store.set(PREF_KEY, p);
    store.set(SYNCED_KEY, '1');
  }
}

const mq = window.matchMedia('(prefers-color-scheme: dark)');
const sys = $state({ dark: mq.matches });
mq.addEventListener?.('change', (e) => (sys.dark = e.matches));

/** Theme for operator UI chrome: the appearance in effect, "system" resolved to light or dark. */
export function uiTheme(): string {
  return resolveTheme(app.themePref, sys.dark);
}

export function errorText(e: unknown, fallback: string): string {
  if (e instanceof ApiError) return e.message && e.code !== 'internal' ? e.message : fallback;
  return fallback;
}
