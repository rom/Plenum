import { describe, expect, it, vi } from 'vitest';
import { Api, ApiError, parseResponse, withRetry, type Fetch } from '../src/lib/api';

const json = (status: number, body: unknown, headers: Record<string, string> = {}) =>
  new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...headers } });

describe('Api', () => {
  it('sends JSON with CSRF on mutations only', async () => {
    const calls: [string, RequestInit][] = [];
    const f: Fetch = async (u, init) => {
      calls.push([u, init!]);
      return json(200, { ok: true });
    };
    const a = new Api(f, '/base');
    a.csrf = 'tok';
    expect(await a.get('/x')).toEqual({ ok: true });
    await a.post('/y', { a: 1 });
    await a.put('/z', { b: 2 });
    await a.del('/w');
    await a.post('/empty');
    expect(calls[0][0]).toBe('/base/x');
    expect((calls[0][1].headers as Record<string, string>)['X-CSRF-Token']).toBeUndefined();
    expect((calls[1][1].headers as Record<string, string>)['X-CSRF-Token']).toBe('tok');
    expect(calls[1][1].body).toBe('{"a":1}');
    expect(calls[2][1].method).toBe('PUT');
    expect(calls[3][1].method).toBe('DELETE');
    expect(calls[4][1].body).toBe('{}');
  });
  it('sends raw bodies with a content type', async () => {
    let init: RequestInit | undefined;
    const a = new Api(async (_u, i) => ((init = i), json(201, { id: 1 })));
    await a.request('/up', { raw: 'yaml: true', contentType: 'application/yaml' });
    expect(init?.method).toBe('POST');
    expect((init?.headers as Record<string, string>)['Content-Type']).toBe('application/yaml');
    await a.request('/up', { raw: 'x' });
    expect((init?.headers as Record<string, string>)['Content-Type']).toBeUndefined();
  });
  it('maps network failures to retryable ApiError', async () => {
    const a = new Api(async () => {
      throw new TypeError('Failed to fetch');
    });
    const e: any = await a.get("/x").catch((x: any) => x);
    expect(e).toBeInstanceOf(ApiError);
    expect(e.status).toBe(0);
    expect(e.retryable).toBe(true);
  });
  it('rethrows aborts untouched', async () => {
    const abort = new DOMException('aborted', 'AbortError');
    const a = new Api(async () => {
      throw abort;
    });
    await expect(a.get('/x')).rejects.toBe(abort);
  });
});

describe('parseResponse', () => {
  it('handles 204, JSON, text and malformed JSON', async () => {
    expect(await parseResponse(new Response(null, { status: 204 }))).toBeUndefined();
    expect(await parseResponse(new Response('hi', { status: 200, headers: { 'Content-Type': 'text/plain' } }))).toBe('hi');
    expect(await parseResponse(new Response('{bad', { status: 200, headers: { 'Content-Type': 'application/json' } }))).toBeNull();
  });
  it('builds errors from the envelope', async () => {
    const e = await parseResponse(json(400, { error: { code: 'invalid', message: 'title: is required', field: 'title' } })).catch((x) => x);
    expect(e).toMatchObject({ status: 400, code: 'invalid', message: 'title: is required', field: 'title', retryable: false });
    const e2 = await parseResponse(new Response('oops', { status: 502, statusText: 'Bad Gateway' })).catch((x) => x);
    expect(e2).toMatchObject({ status: 502, code: 'http_502', retryable: true });
    const e3: any = await parseResponse(json(429, { error: { code: 'rate_limited', message: 'slow' } }, { 'Retry-After': '2' })).catch((x) => x);
    expect(e3.retryAfter).toBe(2000);
    expect(e3.retryable).toBe(true);
  });
});

describe('withRetry', () => {
  it('retries retryable errors then succeeds', async () => {
    let n = 0;
    const sleeps: number[] = [];
    const onRetry = vi.fn();
    const v = await withRetry(
      async () => {
        if (++n < 3) throw new ApiError(503, 'busy', 'busy');
        return 'ok';
      },
      { sleep: async (ms) => void sleeps.push(ms), onRetry },
    );
    expect(v).toBe('ok');
    expect(n).toBe(3);
    expect(onRetry).toHaveBeenCalledTimes(2);
    expect(sleeps).toHaveLength(2);
  });
  it('honours Retry-After', async () => {
    const sleeps: number[] = [];
    let n = 0;
    await withRetry(
      async () => {
        if (n++ === 0) {
          const e = new ApiError(429, 'rate_limited', 'x') as ApiError & { retryAfter: number };
          e.retryAfter = 1234;
          throw e;
        }
        return 1;
      },
      { sleep: async (ms) => void sleeps.push(ms) },
    );
    expect(sleeps).toEqual([1234]);
  });
  it('does not retry client errors or foreign errors', async () => {
    let n = 0;
    await expect(withRetry(async () => (n++, Promise.reject(new ApiError(409, 'locked', 'x'))), { sleep: async () => {} })).rejects.toMatchObject({ code: 'locked' });
    expect(n).toBe(1);
    await expect(withRetry(async () => Promise.reject(new Error('boom')), { sleep: async () => {} })).rejects.toThrow('boom');
  });
  it('gives up after the attempt budget', async () => {
    let n = 0;
    await expect(withRetry(async () => (n++, Promise.reject(new ApiError(0, 'network', 'x'))), { attempts: 3, sleep: async () => {} })).rejects.toMatchObject({ status: 0 });
    expect(n).toBe(3);
  });
  it('uses real timers by default', async () => {
    vi.useFakeTimers();
    let n = 0;
    const p = withRetry(async () => {
      if (n++ === 0) throw new ApiError(503, 'busy', 'x');
      return 'done';
    }, { backoff: { base: 10, max: 10 } });
    await vi.advanceTimersByTimeAsync(20);
    await expect(p).resolves.toBe('done');
    vi.useRealTimers();
  });
});
