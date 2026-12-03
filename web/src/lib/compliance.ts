// Compliance: legal holds, trash, four-eyes approvals, retention and data
// exports (types and pure helpers; the views call the API).

import { ApiError, type Fetch } from './api';

export interface LegalHold {
  id: string;
  target_type: 'presentation' | 'user';
  target_id: string;
  reason: string;
  case_ref: string;
  created_by: string;
  created_at: number;
  released_by?: string;
  released_at?: number;
  release_reason?: string;
  label: string;
}

export interface TrashItem {
  target_id: string;
  target_type: 'presentation' | 'user';
  owner_id: string;
  label: string;
  deleted_by: string;
  deleted_at: number;
  purge_at: number;
}

export type RequestStatus = 'pending' | 'approved' | 'rejected' | 'cancelled' | 'expired';

export interface DeletionRequest {
  id: string;
  action: 'user.delete' | 'results.erase';
  target_type: string;
  target_id: string;
  label: string;
  reason: string;
  requested_by: string;
  requested_at: number;
  expires_at: number;
  status: RequestStatus;
  decided_by?: string;
  decided_at?: number;
}

export interface Retention {
  days: number;
  effective_days: number;
  global_days: number;
  min_days: number;
  max_days: number;
  allow_override: boolean;
  allow_forever: boolean;
  held: boolean;
}

export interface ChainStatus {
  ok: boolean;
  entries: number;
  first_seq: number;
  head_seq: number;
  head_hash: string;
  purged: boolean;
  break?: { index: number; seq: number; reason: string };
}

export interface AuditVerify {
  chain: ChainStatus;
  signing: { configured: boolean; key_id?: string; public_key?: string };
}

/** What a DELETE answered: done, moved to the trash, or waiting for approval. */
export type DeleteOutcome = { kind: 'deleted' } | { kind: 'trashed'; purgeAt: number } | { kind: 'pending'; request: DeletionRequest };

export function deleteOutcome(res: unknown): DeleteOutcome {
  const r = res as { status?: string; purge_at?: number; request?: DeletionRequest } | undefined;
  if (r?.status === 'trashed') return { kind: 'trashed', purgeAt: r.purge_at ?? 0 };
  if (r?.status === 'pending_approval' && r.request) return { kind: 'pending', request: r.request };
  return { kind: 'deleted' };
}

/** Retention choices the owner may pick ("inherit", "forever", or days). */
export type RetentionChoice = 'inherit' | 'forever' | 'days';

export function retentionChoice(days: number): RetentionChoice {
  if (days === 0) return 'inherit';
  if (days < 0) return 'forever';
  return 'days';
}

/** Translation key and params describing an effective retention. */
export function retentionText(r: Pick<Retention, 'effective_days'>): { key: string; params?: Record<string, number> } {
  if (r.effective_days <= 0) return { key: 'retention.keptUntilDeleted' };
  return { key: 'retention.deletedAfter', params: { count: r.effective_days } };
}

/** Validates an override in days against the admin bounds; returns an error key or ''. */
export function validateRetention(choice: RetentionChoice, days: number, r: Pick<Retention, 'min_days' | 'max_days' | 'allow_forever' | 'allow_override'>): string {
  if (choice === 'inherit') return '';
  if (!r.allow_override) return 'retention.locked';
  if (choice === 'forever') return r.allow_forever ? '' : 'retention.foreverNotAllowed';
  if (!Number.isInteger(days) || days < 1) return 'retention.invalid';
  if ((r.min_days > 0 && days < r.min_days) || (r.max_days > 0 && days > r.max_days)) return 'retention.outOfRange';
  return '';
}

export function retentionDays(choice: RetentionChoice, days: number): number {
  return choice === 'inherit' ? 0 : choice === 'forever' ? -1 : days;
}

/** Days until ms (rounded up, never negative). */
export function daysUntil(ms: number, now = Date.now()): number {
  return Math.max(0, Math.ceil((ms - now) / 86_400_000));
}

/** Whether the signed-in admin may decide a request (four eyes). */
export function canDecide(req: Pick<DeletionRequest, 'status' | 'requested_by' | 'expires_at'>, me: string, now = Date.now()): boolean {
  return req.status === 'pending' && req.requested_by !== me && req.expires_at > now;
}

export function shortHash(h: string): string {
  return h.length > 16 ? h.slice(0, 8) + '…' + h.slice(-8) : h;
}

/** File name from a Content-Disposition header. */
export function filenameFrom(disposition: string | null, fallback: string): string {
  const m = /filename="([^"]+)"/.exec(disposition ?? '');
  return m ? m[1] : fallback;
}

/**
 * Fetches a file (GET, same-origin credentials, optional headers) and
 * returns it with its name. Errors become ApiError like api.request.
 */
export async function fetchFile(url: string, fallback: string, headers: Record<string, string> = {}, fetchFn: Fetch = (i, init) => fetch(i, init)): Promise<{ blob: Blob; name: string }> {
  let res: Response;
  try {
    res = await fetchFn(url, { headers, credentials: 'same-origin' });
  } catch {
    throw new ApiError(0, 'network', 'network error');
  }
  if (!res.ok) {
    let code = 'http_' + res.status;
    let message = res.statusText || 'error';
    try {
      const body = (await res.json()) as { error?: { code?: string; message?: string } };
      code = body.error?.code ?? code;
      message = body.error?.message ?? message;
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, code, message);
  }
  return { blob: await res.blob(), name: filenameFrom(res.headers.get('Content-Disposition'), fallback) };
}

/** Saves a blob through a temporary link (browser only). */
export function saveBlob(blob: Blob, name: string, doc: Document = document): void {
  const url = URL.createObjectURL(blob);
  const a = doc.createElement('a');
  a.href = url;
  a.download = name;
  doc.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export async function download(url: string, fallback: string, headers: Record<string, string> = {}, fetchFn?: Fetch, doc?: Document): Promise<void> {
  const f = await fetchFile(url, fallback, headers, fetchFn);
  saveBlob(f.blob, f.name, doc);
}
