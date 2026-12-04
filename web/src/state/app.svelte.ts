import { api, ApiError } from '../lib/api';
import { match, needsReroute, type Match } from '../lib/router';
import { store } from '../lib/storage';
import type { Info, Me } from '../lib/types';

export const app = $state({
  route: match(location.pathname) as Match,
  info: null as Info | null,
  me: null as Me | null,
  meLoaded: false,
  themePref: (store.get('ui-theme') ?? 'system') as 'light' | 'dark' | 'system',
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

export function setThemePref(p: 'light' | 'dark' | 'system') {
  app.themePref = p;
  store.set('ui-theme', p);
}

const mq = window.matchMedia('(prefers-color-scheme: dark)');
const sys = $state({ dark: mq.matches });
mq.addEventListener?.('change', (e) => (sys.dark = e.matches));

/** Theme for operator UI chrome. */
export function uiTheme(): string {
  if (app.themePref === 'system') return sys.dark ? 'dark' : 'light';
  return app.themePref;
}

export function errorText(e: unknown, fallback: string): string {
  if (e instanceof ApiError) return e.message && e.code !== 'internal' ? e.message : fallback;
  return fallback;
}
