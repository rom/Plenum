import { describe, expect, it, vi } from 'vitest';
import {
  canDecide,
  daysUntil,
  deleteOutcome,
  download,
  fetchFile,
  filenameFrom,
  retentionChoice,
  retentionDays,
  retentionText,
  saveBlob,
  shortHash,
  validateRetention,
  type DeletionRequest,
} from '../src/lib/compliance';
import { ApiError } from '../src/lib/api';

const req = (over: Partial<DeletionRequest> = {}): DeletionRequest => ({
  id: 'r', action: 'user.delete', target_type: 'user', target_id: 'u', label: 'x', reason: '', requested_by: 'a1',
  requested_at: 0, expires_at: 2000, status: 'pending', ...over,
});

describe('delete outcomes', () => {
  it('distinguishes hard delete, trash and pending approval', () => {
    expect(deleteOutcome(undefined)).toEqual({ kind: 'deleted' });
    expect(deleteOutcome({ status: 'trashed', purge_at: 5 })).toEqual({ kind: 'trashed', purgeAt: 5 });
    expect(deleteOutcome({ status: 'trashed' })).toEqual({ kind: 'trashed', purgeAt: 0 });
    expect(deleteOutcome({ status: 'pending_approval', request: req() })).toMatchObject({ kind: 'pending' });
    expect(deleteOutcome({ status: 'pending_approval' })).toEqual({ kind: 'deleted' });
  });
});

describe('retention', () => {
  const bounds = { min_days: 7, max_days: 90, allow_forever: false, allow_override: true };
  it('maps days to choices and back', () => {
    expect(retentionChoice(0)).toBe('inherit');
    expect(retentionChoice(-1)).toBe('forever');
    expect(retentionChoice(30)).toBe('days');
    expect(retentionDays('inherit', 5)).toBe(0);
    expect(retentionDays('forever', 5)).toBe(-1);
    expect(retentionDays('days', 5)).toBe(5);
  });
  it('validates bounds (boundary values)', () => {
    expect(validateRetention('inherit', 0, bounds)).toBe('');
    expect(validateRetention('days', 6, bounds)).toBe('retention.outOfRange');
    expect(validateRetention('days', 7, bounds)).toBe('');
    expect(validateRetention('days', 90, bounds)).toBe('');
    expect(validateRetention('days', 91, bounds)).toBe('retention.outOfRange');
    expect(validateRetention('days', 0, bounds)).toBe('retention.invalid');
    expect(validateRetention('days', 2.5, bounds)).toBe('retention.invalid');
    expect(validateRetention('forever', 0, bounds)).toBe('retention.foreverNotAllowed');
    expect(validateRetention('forever', 0, { ...bounds, allow_forever: true })).toBe('');
    expect(validateRetention('days', 10, { ...bounds, allow_override: false })).toBe('retention.locked');
    expect(validateRetention('days', 5000, { ...bounds, min_days: 0, max_days: 0 })).toBe('');
  });
  it('describes the effective retention', () => {
    expect(retentionText({ effective_days: 0 })).toEqual({ key: 'retention.keptUntilDeleted' });
    expect(retentionText({ effective_days: 30 })).toEqual({ key: 'retention.deletedAfter', params: { count: 30 } });
  });
});

describe('four eyes and formatting', () => {
  it('only another admin may decide a pending, unexpired request', () => {
    expect(canDecide(req(), 'a2', 1000)).toBe(true);
    expect(canDecide(req(), 'a1', 1000)).toBe(false);
    expect(canDecide(req(), 'a2', 2000)).toBe(false);
    expect(canDecide(req({ status: 'approved' }), 'a2', 1000)).toBe(false);
  });
  it('formats days and hashes', () => {
    expect(daysUntil(86_400_000 * 2 + 1, 0)).toBe(3);
    expect(daysUntil(0, 5)).toBe(0);
    expect(shortHash('a'.repeat(64))).toBe('aaaaaaaa…aaaaaaaa');
    expect(shortHash('abc')).toBe('abc');
    expect(filenameFrom('attachment; filename="x.zip"', 'f')).toBe('x.zip');
    expect(filenameFrom(null, 'f')).toBe('f');
  });
});

describe('file downloads', () => {
  it('fetches a file with its name and headers', async () => {
    const fetchFn = vi.fn(async () => new Response('PK', { status: 200, headers: { 'Content-Disposition': 'attachment; filename="my.zip"' } }));
    const f = await fetchFile('/x', 'fallback.zip', { 'X-Participant': 't' }, fetchFn);
    expect(f.name).toBe('my.zip');
    expect(await f.blob.text()).toBe('PK');
    expect(fetchFn).toHaveBeenCalledWith('/x', { headers: { 'X-Participant': 't' }, credentials: 'same-origin' });
  });
  it('turns errors into ApiError', async () => {
    const json = vi.fn(async () => new Response(JSON.stringify({ error: { code: 'rate_limited', message: 'slow' } }), { status: 429 }));
    await expect(fetchFile('/x', 'f', {}, json)).rejects.toMatchObject({ status: 429, code: 'rate_limited', message: 'slow' });
    const text = vi.fn(async () => new Response('nope', { status: 500, statusText: 'Server Error' }));
    await expect(fetchFile('/x', 'f', {}, text)).rejects.toMatchObject({ status: 500, code: 'http_500' });
    const down = vi.fn(async () => {
      throw new TypeError('offline');
    });
    const err = await fetchFile('/x', 'f', {}, down).catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err.code).toBe('network');
  });
  it('saves through a temporary link', async () => {
    vi.useFakeTimers();
    const a = { href: '', download: '', click: vi.fn(), remove: vi.fn() };
    const doc = { createElement: vi.fn(() => a), body: { appendChild: vi.fn() } } as unknown as Document;
    saveBlob(new Blob(['x']), 'n.json', doc);
    expect(a.download).toBe('n.json');
    expect(a.click).toHaveBeenCalled();
    expect(a.remove).toHaveBeenCalled();
    vi.runAllTimers();
    const fetchFn = vi.fn(async () => new Response('{}', { status: 200 }));
    await download('/y', 'fallback.json', {}, fetchFn, doc);
    expect(a.download).toBe('fallback.json');
    vi.useRealTimers();
  });
});
