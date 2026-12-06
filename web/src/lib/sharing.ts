// Pure helpers for sharing presentations and the e-mail account flows.
// The server is the authority on access; these only shape the UI.

export type ShareRole = 'viewer' | 'co-host' | 'moderator' | 'editor' | 'co-owner';
export type Access = 'owner' | 'role' | ShareRole;
export type PresAction = 'read' | 'write' | 'present' | 'results' | 'delete' | 'share' | 'moderate' | 'cohost';

export const shareRoles: ShareRole[] = ['viewer', 'co-host', 'moderator', 'editor', 'co-owner'];
/** Groups can have every role but co-host, which is chosen per person. */
export const groupShareRoles: ShareRole[] = shareRoles.filter((r) => r !== 'co-host');

const shareActions: Record<ShareRole, PresAction[]> = {
  viewer: ['read', 'results'],
  'co-host': ['read', 'results', 'cohost'],
  moderator: ['read', 'results', 'moderate', 'cohost'],
  editor: ['read', 'results', 'moderate', 'cohost', 'write', 'present'],
  'co-owner': ['read', 'results', 'moderate', 'cohost', 'write', 'present', 'delete', 'share'],
};

/** What a co-host may do during a live session (auth.Caps on the server). */
export type CohostCap = 'replies' | 'qa' | 'followup' | 'slides';
export const cohostCaps: CohostCap[] = ['replies', 'qa', 'followup', 'slides'];
/** New co-hosts get everything but slide control. */
export const defaultCohostCaps: CohostCap[] = ['replies', 'qa', 'followup'];

export function isCohostCap(c: unknown): c is CohostCap {
  return typeof c === 'string' && (cohostCaps as string[]).includes(c);
}

/** Turns one capability on or off; the result is in display order without repeats. */
export function toggleCap(caps: readonly string[] | undefined, cap: CohostCap, on: boolean): CohostCap[] {
  const set = new Set((caps ?? []).filter(isCohostCap));
  if (on) set.add(cap);
  else set.delete(cap);
  return cohostCaps.filter((c) => set.has(c));
}

/** The moderator view of a presentation (link for the moderator role). */
export function moderatorLink(origin: string, id: string): string {
  return `${origin.replace(/\/$/, '')}/moderate/${encodeURIComponent(id)}`;
}

export function isShareRole(r: unknown): r is ShareRole {
  return typeof r === 'string' && (shareRoles as string[]).includes(r);
}

/** What a share role lets someone do (for list items under "Shared with me"). */
export function shareAllows(role: string | undefined, action: PresAction): boolean {
  return isShareRole(role) && shareActions[role].includes(action);
}

/** Which share roles a user with global role can be given (mirrors auth.ShareRoleFits). */
export function rolesFor(globalRole: string | undefined): ShareRole[] {
  if (globalRole === 'analyst') return ['viewer'];
  return shareRoles;
}

/** Whether a colleague search should be sent for q. */
export function searchReady(q: string, mode: 'prefix' | 'exact' = 'prefix'): boolean {
  const v = q.trim();
  if (mode === 'exact') return looksLikeEmail(v);
  return [...v].length >= 3 && v.length <= 320;
}

/** A loose client-side check; the server validates for real. */
export function looksLikeEmail(v: string): boolean {
  return /^[^\s@<>",;]+@[^\s@<>",;]+$/.test(v.trim()) && v.trim().length <= 320;
}

/**
 * Reads a one-time link fragment ("#token=…" or "#invite=1&token=…").
 * Returns null when there is no plausible token.
 */
export function parseResetHash(hash: string): { token: string; invite: boolean } | null {
  const q = new URLSearchParams(hash.replace(/^#/, ''));
  const token = q.get('token') ?? '';
  if (!/^[A-Za-z0-9_-]{16}\.[A-Za-z0-9_-]{43}$/.test(token)) return null;
  return { token, invite: q.get('invite') === '1' };
}

/** Moves the highlighted suggestion with arrow keys, wrapping around. */
export function moveActive(current: number, count: number, key: string): number {
  if (count <= 0) return -1;
  if (key === 'ArrowDown') return current < 0 || current >= count - 1 ? 0 : current + 1;
  if (key === 'ArrowUp') return current <= 0 ? count - 1 : current - 1;
  if (key === 'Home') return 0;
  if (key === 'End') return count - 1;
  return current;
}

/** Display name for an owner or grantee: "Name <email>" or just the e-mail. */
export function personLabel(p: { name?: string; email?: string }): string {
  const name = (p.name ?? '').trim();
  const email = (p.email ?? '').trim();
  if (name && email && name !== email) return `${name} (${email})`;
  return email || name;
}

// --- "@" syntax in the share dialog: "@ada @bo carl@example.com".

/** At most this many names or addresses in one go (server: MaxBulkShareTokens). */
export const MAX_SHARE_TOKENS = 20;

export interface ShareToken {
  /** As typed (an address taken from "Name <address>" is the address). */
  raw: string;
  kind: 'mention' | 'email' | 'invalid';
  /** The name after "@" or the address, lower case. */
  value: string;
}

const MENTION = /^[\p{L}\p{N}._'-]{1,120}$/u;
const SEPARATOR = /[\s,;]+/u;
// An address in angle brackets with an optional display name before it:
// "Ada Lovelace <ada@x.org>", "\"Lovelace, Ada\" <ada@x.org>", "<ada@x.org>".
const NAMED_ADDRESS = /(?:"[^"<>]*"|(?<=^|[\s,;])[^\s,;<>"@]+(?:[ \t]+[^\s,;<>"@]+)*)?\s*<([^<>\s]+@[^<>\s]+)>/gu;

/** Splits typed or pasted input into @names and e-mail addresses. Commas,
 *  semicolons and white space separate; "Ada <ada@x.org>" (as copied from a
 *  mail program) counts as the address; repeats are dropped. */
export function parseShareTokens(input: string): ShareToken[] {
  const text = (input ?? '').replace(NAMED_ADDRESS, (_m, addr: string) => ' ' + addr + ' ');
  const out: ShareToken[] = [];
  const seen = new Set<string>();
  for (const raw of text.split(SEPARATOR)) {
    if (!raw) continue;
    const tok = classify(raw);
    const key = tok.kind + ':' + tok.value;
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(tok);
  }
  return out;
}

function classify(raw: string): ShareToken {
  if (raw.startsWith('@')) {
    const rest = raw.slice(1);
    if (rest.includes('@')) return looksLikeEmail(rest) ? { raw, kind: 'email', value: rest.toLowerCase() } : { raw, kind: 'invalid', value: raw.toLowerCase() };
    return MENTION.test(rest) ? { raw, kind: 'mention', value: rest.toLowerCase() } : { raw, kind: 'invalid', value: raw.toLowerCase() };
  }
  return looksLikeEmail(raw) ? { raw, kind: 'email', value: raw.toLowerCase() } : { raw, kind: 'invalid', value: raw.toLowerCase() };
}

/** What the server is sent for a token. */
export function tokenText(t: ShareToken): string {
  return t.kind === 'mention' ? '@' + t.value : t.kind === 'email' ? t.value : t.raw;
}

/** Whether the input needs the bulk endpoint (anything but one address). */
export function isBulkInput(input: string): boolean {
  const toks = parseShareTokens(input);
  return toks.length > 1 || toks.some((t) => t.kind !== 'email');
}

/** The word around the caret: where it starts and ends, and the text to
 *  search for (without "@"). `mention` tells whether it starts with "@". */
export function wordAt(input: string, caret: number): { start: number; end: number; query: string; mention: boolean } | null {
  const v = input ?? '';
  const c = Math.max(0, Math.min(caret, v.length));
  let start = c;
  while (start > 0 && !SEPARATOR.test(v[start - 1])) start--;
  let end = c;
  while (end < v.length && !SEPARATOR.test(v[end])) end++;
  const word = v.slice(start, end);
  if (!word) return null;
  const mention = word.startsWith('@') && !word.slice(1).includes('@');
  return { start, end, query: mention ? word.slice(1) : word, mention };
}

/** Replaces input[start, end) with text; the result and the new caret. */
export function replaceWord(input: string, start: number, end: number, text: string): { value: string; caret: number } {
  let after = input.slice(end);
  let before = input.slice(0, start);
  if (!text) {
    // Removing a word also removes one separating space.
    if (/^\s/.test(after)) after = after.replace(/^\s+/, '');
    else before = before.replace(/\s+$/, '');
    return { value: before + after, caret: before.length };
  }
  const sep = after && !/^[\s,;]/.test(after) ? ' ' : '';
  return { value: before + text + sep + after, caret: before.length + text.length + sep.length };
}

export type BulkStatus =
  | 'shared'
  | 'updated'
  | 'unchanged'
  | 'not_found'
  | 'ambiguous'
  | 'too_short'
  | 'email_required'
  | 'invalid'
  | 'duplicate'
  | 'owner'
  | 'self'
  | 'role_not_allowed'
  | 'limit';

export interface BulkPerson {
  id: string;
  email: string;
  name: string;
}

/** One token's outcome from POST …/access/bulk. */
export interface BulkResult {
  token: string;
  status: BulkStatus;
  user?: BulkPerson;
  candidates?: BulkPerson[];
  notified?: boolean;
}

/** Whether a bulk result means the person now has the chosen access. */
export function bulkOK(status: string): boolean {
  return status === 'shared' || status === 'updated' || status === 'unchanged';
}

/** The tokens to leave in the input after a bulk share: those that need
 *  fixing (not found, invalid, …), not those shared or with a choice. */
export function leftover(results: Array<{ token: string; status: string }>): string {
  return results
    .filter((r) => !bulkOK(r.status) && r.status !== 'ambiguous' && r.status !== 'duplicate' && r.status !== 'owner' && r.status !== 'self')
    .map((r) => r.token)
    .join(' ');
}
