// Pure helpers for sharing presentations and the e-mail account flows.
// The server is the authority on access; these only shape the UI.

export type ShareRole = 'viewer' | 'moderator' | 'editor' | 'co-owner';
export type Access = 'owner' | 'role' | ShareRole;
export type PresAction = 'read' | 'write' | 'present' | 'results' | 'delete' | 'share' | 'moderate';

export const shareRoles: ShareRole[] = ['viewer', 'moderator', 'editor', 'co-owner'];

const shareActions: Record<ShareRole, PresAction[]> = {
  viewer: ['read', 'results'],
  moderator: ['read', 'results', 'moderate'],
  editor: ['read', 'results', 'moderate', 'write', 'present'],
  'co-owner': ['read', 'results', 'moderate', 'write', 'present', 'delete', 'share'],
};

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
