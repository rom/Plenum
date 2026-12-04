// "Use in…" panel, set-up checks and the signed-in Google Slides import.
// Pure helpers; the components are UseInDialog.svelte,
// AdminIntegrations.svelte and views/GoogleImport.svelte.

import type { EmbedLink } from './types';

/** Integration flags of GET /api/v1/info (integrations). */
export interface IntegrationFlags {
  embed?: boolean;
  powerpoint?: boolean;
  google_slides?: boolean;
  teams?: boolean;
  zoom?: boolean;
  present_from?: boolean;
  google_import?: boolean;
}

/** The tabs of the "Use in…" panel, in order. */
export const USE_IN_TABS = ['powerpoint', 'google-slides', 'teams', 'zoom'] as const;
export type UseInTab = (typeof USE_IN_TABS)[number];

/** The flag that says whether an integration is on. */
export function flagOf(tab: UseInTab): keyof IntegrationFlags {
  return tab === 'google-slides' ? 'google_slides' : tab;
}

/** Number of steps shown for each tab (i18n keys usein.<tab>.1 … n). */
export const USE_IN_STEPS: Record<UseInTab, number> = { powerpoint: 4, 'google-slides': 4, teams: 4, zoom: 3 };

/** Which links each tab offers to copy. */
export function linksFor(tab: UseInTab): ('embed' | 'participant' | 'presenter' | 'join')[] {
  switch (tab) {
    case 'powerpoint':
      return ['embed', 'presenter'];
    case 'google-slides':
      return ['join', 'presenter'];
    case 'teams':
      return ['embed', 'participant'];
    case 'zoom':
      return ['embed', 'join'];
  }
}

export interface Download {
  key: string;
  url: string;
  file: string;
}

/** Downloads of a tab (the packages the server builds; Zoom has none). */
export function downloadsFor(tab: UseInTab): Download[] {
  switch (tab) {
    case 'powerpoint':
      return [{ key: 'usein.dlManifest', url: '/integrations/powerpoint/manifest.xml', file: 'manifest.xml' }];
    case 'google-slides':
      return [{ key: 'usein.dlGoogle', url: '/integrations/google-slides/plenum-google-slides.zip', file: 'plenum-google-slides.zip' }];
    case 'teams':
      return [{ key: 'usein.dlTeams', url: '/integrations/teams/plenum-teams.zip', file: 'plenum-teams.zip' }];
    case 'zoom':
      return [];
  }
}

export type UseInStatus =
  | { kind: 'loading' }
  | { kind: 'embedOff' }
  | { kind: 'off' }
  | { kind: 'revoked' }
  | { kind: 'error' }
  | { kind: 'valid'; until: number; soon: boolean };

/**
 * The status line of a tab: the integration may be off, embed links may be
 * off (the Google Slides add-on does not need them), the link may have been
 * revoked, or it is valid until a date.
 */
export function useInStatus(tab: UseInTab, flags: IntegrationFlags | undefined, link: EmbedLink | null, state: 'loading' | 'ready' | 'revoked' | 'error', now: number): UseInStatus {
  if (flags && flags[flagOf(tab)] === false) return { kind: 'off' };
  if (tab === 'google-slides') return { kind: 'valid', until: 0, soon: false };
  if (flags && flags.embed === false) return { kind: 'embedOff' };
  if (state === 'revoked') return { kind: 'revoked' };
  if (state === 'error') return { kind: 'error' };
  if (state === 'loading' || !link) return { kind: 'loading' };
  return { kind: 'valid', until: link.expires_at, soon: link.expires_at - now < 3 * 24 * 3600 * 1000 };
}

/** Moves between tabs with the arrow, Home and End keys (ARIA tabs). */
export function nextTab<T>(tabs: readonly T[], current: T, key: string): T | null {
  const i = tabs.indexOf(current);
  switch (key) {
    case 'ArrowRight':
    case 'ArrowDown':
      return tabs[(i + 1) % tabs.length];
    case 'ArrowLeft':
    case 'ArrowUp':
      return tabs[(i - 1 + tabs.length) % tabs.length];
    case 'Home':
      return tabs[0];
    case 'End':
      return tabs[tabs.length - 1];
  }
  return null;
}

// ---- Set-up checks (GET /api/v1/admin/integrations/checks) ----

export type CheckStatus = 'pass' | 'warn' | 'fail';

export interface CheckResult {
  id: string;
  status: CheckStatus;
  detail?: string;
  doc: string;
  test?: boolean;
  /** Another message than the usual one: check.<id>.<fix>. */
  fix?: string;
  /** Values of that message besides detail. */
  params?: Record<string, string>;
}

export interface CheckGroup {
  id: string;
  enabled: boolean;
  checks: CheckResult[];
}

export interface ChecksReport {
  checked_at: number;
  groups: CheckGroup[];
  summary: Record<CheckStatus, number>;
}

/** The i18n key of a check group's name. */
export function groupKey(id: string): string {
  if (id === 'general') return 'integrations.host';
  if (id === 'lti') return 'lti.admin.tab';
  return 'integrations.' + id;
}

/** The worst status of a group, for its heading. */
export function worst(checks: CheckResult[]): CheckStatus {
  if (checks.some((c) => c.status === 'fail')) return 'fail';
  if (checks.some((c) => c.status === 'warn')) return 'warn';
  return 'pass';
}

/** The i18n key and parameters of a failing check's fix. */
export function fixMessage(c: CheckResult): { key: string; params: Record<string, string> } {
  const fix = c.fix && /^[a-z_]+$/.test(c.fix) ? c.fix : 'fix';
  return { key: 'check.' + c.id + '.' + fix, params: { ...c.params, detail: c.detail ?? '' } };
}

/** The i18n key and parameters of an outbound test's result. */
export function testMessage(r: { status: CheckStatus; detail?: string }): { key: string; params: Record<string, string> } {
  if (r.status === 'pass') return { key: 'check.test.pass', params: {} };
  const d = r.detail ?? '';
  if (d.startsWith('HTTP ')) return { key: 'check.test.http', params: { status: d.slice(5) } };
  if (d === 'clock_skew' || d === 'invalid_client' || d === 'unreachable') return { key: 'check.test.' + d, params: {} };
  return { key: 'check.test.failed', params: {} };
}

// ---- Signed-in Google Slides import ----

const DRIVE_ID = /^[A-Za-z0-9_-]{10,200}$/;

/** Whether text is a Google Slides or Drive link (or a bare file id). */
export function isGoogleSlidesLink(text: string): boolean {
  const s = text.trim();
  if (DRIVE_ID.test(s)) return true;
  try {
    const u = new URL(s);
    if (u.protocol !== 'https:' || u.username || u.password) return false;
    if (u.hostname === 'docs.google.com') return /^\/presentation(\/u\/\d+)?\/d\/[A-Za-z0-9_-]{10,200}(\/|$)/.test(u.pathname);
    if (u.hostname === 'drive.google.com') return /^\/file(\/u\/\d+)?\/d\/[A-Za-z0-9_-]{10,200}(\/|$)/.test(u.pathname) || (u.pathname === '/open' && DRIVE_ID.test(u.searchParams.get('id') ?? ''));
  } catch {
    /* not a URL */
  }
  return false;
}

export const GOOGLE_TARGET_KEY = 'plenum:google-target';

/** What /import/google was opened with. */
export type GoogleReturn =
  | { kind: 'callback'; state: string; code: string }
  | { kind: 'denied'; state: string; error: string }
  | { kind: 'open'; fileId: string }
  | { kind: 'none' };

/**
 * Reads the query of /import/google: Google's answer to the consent page
 * (code and state, or an error), or Google Drive's "Open with" request
 * (state is JSON with the file ids).
 */
export function readGoogleReturn(search: string): GoogleReturn {
  const q = new URLSearchParams(search);
  const state = q.get('state') ?? '';
  if (state.startsWith('{')) {
    try {
      const s = JSON.parse(state) as { ids?: unknown; exportIds?: unknown; action?: unknown };
      const ids = Array.isArray(s.ids) ? s.ids : Array.isArray(s.exportIds) ? s.exportIds : [];
      const id = typeof ids[0] === 'string' ? ids[0] : '';
      return s.action === 'open' && DRIVE_ID.test(id) ? { kind: 'open', fileId: id } : { kind: 'none' };
    } catch {
      return { kind: 'none' };
    }
  }
  if (!/^[A-Za-z0-9_-]{16,128}$/.test(state)) return { kind: 'none' };
  const err = q.get('error');
  if (err) return { kind: 'denied', state, error: err.slice(0, 40) };
  const code = q.get('code') ?? '';
  if (!code || code.length > 2048) return { kind: 'none' };
  return { kind: 'callback', state, code };
}

/** Where to go after an import. */
export function googleTarget(stored: string | null): 'edit' | 'present' {
  return stored === 'present' ? 'present' : 'edit';
}
