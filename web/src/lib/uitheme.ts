// The appearance of the application itself: the colour theme of the
// dashboard, editor, presenter console, catalogue, account, admin and login
// pages. The themes are the server's (internal/theme, served as /theme.css
// with one [data-theme] rule set each, contrast-checked there); the app only
// picks one. The slide stage, the big screen, embeds and the participants'
// phones keep the presentation's own theme.
//
// A preference is "system" (light or dark, as the device prefers), "light",
// "dark", "contrast" or any other theme name. Each user's choice is stored
// on the server (PUT /api/v1/auth/appearance); without one, the
// organisation default (branding.app_theme) applies. The choice in effect
// is cached in localStorage so public/theme-boot.js can apply it before the
// first paint, the login page included.

/** Storage key (under the "plenum:" prefix of lib/storage). public/theme-boot.js reads it too. */
export const PREF_KEY = 'ui-theme';
/** Set once the cached preference comes from the server (older versions kept a device-only choice there). */
export const SYNCED_KEY = 'ui-theme-synced';

export const SYSTEM = 'system';
/** The first choices in Account → Appearance; the other themes follow as swatches. */
export const BASIC_PREFS = [SYSTEM, 'light', 'dark', 'contrast'] as const;

const NAME = /^[a-z]{2,24}$/;

/** Whether v looks like a preference (a theme name or "system"); unknown names fall back to the light theme in CSS. */
export function isPref(v: unknown): v is string {
  return typeof v === 'string' && NAME.test(v);
}

/** The theme a preference shows: "system" follows the device. */
export function resolveTheme(pref: string, systemDark: boolean): string {
  if (!isPref(pref) || pref === SYSTEM) return systemDark ? 'dark' : 'light';
  return pref;
}

/** The login and password pages keep their own light and dark look (lavender and midnight); other themes as chosen. */
export function loginTheme(resolved: string): string {
  if (resolved === 'light') return 'lavender';
  if (resolved === 'dark') return 'midnight';
  return resolved;
}

export interface PrefSources {
  /** Whether a user is signed in (their account was loaded). */
  signedIn: boolean;
  /** The user's own choice ("" or undefined: none). */
  user?: string;
  /** The organisation default (undefined until /api/v1/info has loaded). */
  org?: string;
  /** The cached preference on this device. */
  cached?: string | null;
}

/**
 * The preference in effect. Signed in: the user's choice, else the
 * organisation default (the cache until that is known). Signed out (the
 * login page): the cache, so the page looks as the last user left it, else
 * the organisation default.
 */
export function pickPref({ signedIn, user, org, cached }: PrefSources): string {
  const c = isPref(cached) ? cached : undefined;
  const o = isPref(org) ? org : undefined;
  if (signedIn) return (isPref(user) ? user : undefined) ?? o ?? c ?? SYSTEM;
  return c ?? o ?? SYSTEM;
}

/**
 * A light or dark choice made with the header button of an older version,
 * kept only on this device: it becomes the user's choice once, when the
 * account has none yet.
 */
export function legacyChoice(cached: string | null | undefined, synced: string | null | undefined, user: string | undefined): string | null {
  if (synced || user) return null;
  return cached === 'light' || cached === 'dark' ? cached : null;
}

/** The header button cycles light → dark → system; from any other theme it starts at light. */
export function nextPref(pref: string): string {
  if (pref === 'light') return 'dark';
  if (pref === 'dark') return SYSTEM;
  return 'light';
}

/** Icon of the header button. */
export function prefIcon(pref: string): 'sun' | 'moon' | 'monitor' | 'palette' {
  if (pref === 'light') return 'sun';
  if (pref === 'dark') return 'moon';
  if (pref === SYSTEM) return 'monitor';
  return 'palette';
}

/** Translation key of a preference's name. */
export function prefLabelKey(pref: string): string {
  return (BASIC_PREFS as readonly string[]).includes(pref) ? 'apptheme.' + pref : 'theme.' + pref;
}

/** The themes offered as swatches below the basic choices, in the server's order. */
export function moreThemes(names: readonly string[]): string[] {
  return names.filter((n) => !(BASIC_PREFS as readonly string[]).includes(n));
}

/**
 * Routes whose page is the application (and so shows the user's
 * appearance). The others are the audience's: the join and participant
 * pages, the big screen, embeds, LMS launches and shared results, which
 * use the presentation's theme (or their own).
 */
const AUDIENCE_ROUTES = new Set(['home', 'join', 'qrjoin', 'screen', 'rehearsescreen', 'embed', 'lti', 'sharedresults']);

/** Whether a route (by name, lib/router.ts) is part of the application's own pages. */
export function isAppRoute(name: string): boolean {
  return !AUDIENCE_ROUTES.has(name);
}

/** Login, password reset and unsubscribe pages: the login look (loginTheme). */
const LOGIN_ROUTES = new Set(['login', 'reset', 'unsubscribe']);

/** The data-theme of the document for a route: none on audience pages, the login look on login pages. */
export function documentTheme(route: string, resolved: string): string | null {
  if (!isAppRoute(route)) return null;
  return LOGIN_ROUTES.has(route) ? loginTheme(resolved) : resolved;
}
