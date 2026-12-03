// Result sharing links.
//
// A result link is /s/<token>: a read-only, printable page of approved
// aggregate results for people without an account. It is not an embed
// link (the live big screen for iframes) and not sharing with colleagues
// (accounts with a role). The server renders what recipients see; this
// module holds the types, the form defaults and checks, and helpers for
// the recipient page.

import type { BreakdownSpec } from './breakdown';

export type ShareMode = 'live' | 'frozen';
export type LeaderboardMode = 'hidden' | 'top' | 'anonymous';
export type ShareState = 'active' | 'revoked' | 'expired' | 'erased';

/** The session id that means "the latest session". */
export const LATEST = 'latest';
export const MAX_LEADERBOARD = 10;
export const MAX_SESSIONS = 10;
export const MAX_LABEL = 120;
/** Expiry choices offered in the dialog (days; 0 = never). */
export const EXPIRY_CHOICES = [0, 1, 7, 30, 90, 365] as const;

export interface ShareSpec {
  sessions: string[];
  questions: boolean;
  open_text: boolean;
  qa: boolean;
  leaderboard: LeaderboardMode;
  leaderboard_size?: number;
  breakdowns: BreakdownSpec[];
  show_code: boolean;
  embed: boolean;
}

export interface ShareInput extends ShareSpec {
  label: string;
  mode: ShareMode;
  expires_in_days: number;
}

export interface ResultLink {
  id: string;
  label: string;
  mode: ShareMode;
  state: ShareState;
  spec: ShareSpec;
  created_by: string;
  created_by_name?: string;
  created_at: number;
  expires_at?: number;
  revoked_at?: number;
  erased_at?: number;
  last_viewed_at?: number;
  view_count: number;
}

export interface ResultLinkList {
  links: ResultLink[];
  embed_enabled: boolean;
  max_expiry_days: number;
  max_leaderboard: number;
  min_group: number;
}

export interface CreatedLink {
  link: ResultLink;
  url: string;
  token: string;
}

// ---- the shared document ----

export type BlockKind = 'bars' | 'columns' | 'words' | 'list' | 'plot' | 'table' | 'stats';

export interface ShareBar {
  label: string;
  value: number;
  display: string;
  highlight?: boolean;
}

export interface ShareBlock {
  kind: BlockKind;
  title?: string;
  bars?: ShareBar[];
  max?: number;
  words?: { text: string; count: number }[];
  items?: string[];
  points?: { x: number; y: number; label?: string }[];
  x_label?: string;
  y_label?: string;
  quadrants?: string[];
  head?: string[];
  rows?: string[][];
  more?: number;
}

export interface ShareSlide {
  number?: number;
  type?: string;
  kind: 'question' | 'leaderboard' | 'chart' | 'breakdown';
  title: string;
  respondents?: number;
  show_count?: boolean;
  suppressed?: boolean;
  blocks: ShareBlock[];
}

export interface ShareQuestion {
  body: string;
  votes: number;
  answered?: boolean;
  replies?: string[];
}

export interface ShareSection {
  session: string;
  participants: number;
  slides: ShareSlide[];
  qa?: ShareQuestion[];
}

export interface ShareDoc {
  title: string;
  lang?: string;
  generated_at: number;
  min_group: number;
  sections: ShareSection[];
}

export interface SharedResults {
  mode: ShareMode;
  created_at: number;
  expires_at?: number;
  embed: boolean;
  code?: string;
  join_url?: string;
  theme: string;
  font?: string;
  primary_color?: string;
  accent_color?: string;
  doc: ShareDoc;
}

/** Why a link shows no results (from the API error code). */
export type ShareProblem = 'invalid' | 'revoked' | 'expired' | 'erased' | 'unavailable' | 'framed' | 'busy' | 'error';

export function shareProblem(status: number, code: string): ShareProblem {
  switch (code) {
    case 'share_invalid':
      return 'invalid';
    case 'share_revoked':
      return 'revoked';
    case 'share_expired':
      return 'expired';
    case 'share_erased':
      return 'erased';
    case 'share_unavailable':
      return 'unavailable';
    case 'rate_limited':
      return 'busy';
  }
  if (status === 404) return 'invalid';
  if (status === 410) return 'unavailable';
  if (status === 429) return 'busy';
  return 'error';
}

const TOKEN_RE = /^r1_[A-Za-z0-9_-]{43}$/;

/** Reports whether s looks like a result link token (the server checks it). */
export function isShareToken(s: unknown): s is string {
  return typeof s === 'string' && TOKEN_RE.test(s);
}

/** The token of a /s/<token> path, or null. */
export function tokenFromPath(path: string): string | null {
  const m = /^\/s\/([^/?#]+)\/?$/.exec(path ?? '');
  return m && isShareToken(m[1]) ? m[1] : null;
}

/** A new link: the latest session, charts only, live, no expiry. */
export function defaultShareInput(): ShareInput {
  return {
    label: '',
    mode: 'live',
    expires_in_days: 30,
    sessions: [LATEST],
    questions: true,
    open_text: false,
    qa: false,
    leaderboard: 'hidden',
    leaderboard_size: 5,
    breakdowns: [],
    show_code: false,
    embed: false,
  };
}

/** Problems that keep a link from being created (keys of i18n texts). */
export function shareProblems(s: ShareInput): string[] {
  const out: string[] = [];
  if (!s.label.trim()) out.push('rshare.needLabel');
  if (!s.sessions.length) out.push('rshare.needSession');
  if (s.sessions.length > MAX_SESSIONS) out.push('rshare.tooManySessions');
  if (!s.questions && !s.open_text && !s.qa && s.leaderboard === 'hidden' && !s.breakdowns.length) out.push('rshare.needSection');
  if (s.leaderboard !== 'hidden') {
    const n = s.leaderboard_size ?? 0;
    if (!Number.isInteger(n) || n < 1 || n > MAX_LEADERBOARD) out.push('rshare.badLeaderboard');
  }
  if (s.breakdowns.some((b) => !b.source || !b.target || b.source === b.target)) out.push('rshare.badBreakdown');
  return out;
}

/** The body sent to the API (trimmed, without unused fields). */
export function shareBody(s: ShareInput): ShareInput {
  const out: ShareInput = { ...s, label: s.label.trim().slice(0, MAX_LABEL), breakdowns: s.breakdowns.map((b) => ({ ...b })) };
  if (out.leaderboard === 'hidden') delete out.leaderboard_size;
  return out;
}

/** Width of a bar in percent of its block's maximum (0–100). */
export function barPercent(value: number, max: number | undefined): number {
  if (!max || max <= 0 || !Number.isFinite(value) || value <= 0) return 0;
  return Math.max(0, Math.min(100, (value / max) * 100));
}

/** Font size (rem) of a word in a shared word cloud, 1–2.6. */
export function wordSize(count: number, maxCount: number): number {
  if (maxCount <= 0) return 1;
  return Math.round((1 + 1.6 * Math.sqrt(Math.max(0, count) / maxCount)) * 100) / 100;
}

/** Whether the page runs inside a frame. */
export function inFrame(w: { self: unknown; top: unknown } | undefined = typeof window === 'undefined' ? undefined : window): boolean {
  try {
    return !!w && w.self !== w.top;
  } catch {
    return true; // cross-origin access to top throws: framed
  }
}
