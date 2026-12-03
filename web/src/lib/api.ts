// HTTP client for the Plenum API. All requests are JSON; operator mutations
// carry the CSRF token; participant requests carry the X-Participant token.

import { backoffDelay, retryAfterMs, type BackoffOptions } from './backoff';

export class ApiError extends Error {
  /** The decoded error response (e.g. the current document of a 409). */
  data?: unknown;
  constructor(
    public status: number,
    public code: string,
    message: string,
    public field?: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
  get retryable(): boolean {
    return this.status === 0 || this.status === 429 || this.status === 502 || this.status === 503 || this.status === 504;
  }
}

export type Fetch = (input: string, init?: RequestInit) => Promise<Response>;

export interface RequestOptions {
  method?: string;
  body?: unknown;
  raw?: BodyInit;
  contentType?: string;
  headers?: Record<string, string>;
  signal?: AbortSignal;
}

export class Api {
  csrf = '';
  constructor(
    private fetchFn: Fetch = (i, init) => fetch(i, init),
    private base = '',
  ) {}

  async request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
    const method = opts.method ?? (opts.body !== undefined || opts.raw !== undefined ? 'POST' : 'GET');
    const headers: Record<string, string> = { Accept: 'application/json', ...opts.headers };
    let body: BodyInit | undefined;
    if (opts.raw !== undefined) {
      body = opts.raw;
      if (opts.contentType) headers['Content-Type'] = opts.contentType;
    } else if (opts.body !== undefined) {
      body = JSON.stringify(opts.body);
      headers['Content-Type'] = 'application/json';
    }
    if (method !== 'GET' && method !== 'HEAD' && this.csrf) headers['X-CSRF-Token'] = this.csrf;
    let res: Response;
    try {
      res = await this.fetchFn(this.base + path, { method, headers, body, credentials: 'same-origin', signal: opts.signal });
    } catch (e) {
      if ((e as Error)?.name === 'AbortError') throw e;
      throw new ApiError(0, 'network', 'network error');
    }
    return parseResponse<T>(res);
  }

  get<T>(path: string, headers?: Record<string, string>) {
    return this.request<T>(path, { headers });
  }
  post<T>(path: string, body?: unknown, headers?: Record<string, string>) {
    return this.request<T>(path, { method: 'POST', body: body ?? {}, headers });
  }
  put<T>(path: string, body: unknown) {
    return this.request<T>(path, { method: 'PUT', body });
  }
  patch<T>(path: string, body: unknown) {
    return this.request<T>(path, { method: 'PATCH', body });
  }
  del<T>(path: string) {
    return this.request<T>(path, { method: 'DELETE' });
  }
}

export async function parseResponse<T>(res: Response): Promise<T> {
  if (res.status === 204) return undefined as T;
  const ct = res.headers.get('Content-Type') ?? '';
  let data: unknown = null;
  if (ct.includes('application/json')) {
    try {
      data = await res.json();
    } catch {
      data = null;
    }
  } else {
    data = await res.text().catch(() => '');
  }
  if (!res.ok) {
    const err = (data as { error?: { code?: string; message?: string; field?: string } } | null)?.error;
    const e = new ApiError(res.status, err?.code ?? 'http_' + res.status, err?.message ?? res.statusText ?? 'error', err?.field);
    (e as ApiError & { retryAfter?: number | null }).retryAfter = retryAfterMs(res.headers.get('Retry-After'));
    e.data = data;
    throw e;
  }
  return data as T;
}

/**
 * Runs fn, retrying network failures, 429 and 5xx with backoff. Use only
 * for idempotent operations (voting replaces your previous vote).
 */
export async function withRetry<T>(
  fn: () => Promise<T>,
  opts: { attempts?: number; backoff?: BackoffOptions; sleep?: (ms: number) => Promise<void>; onRetry?: (attempt: number, err: ApiError) => void } = {},
): Promise<T> {
  const attempts = opts.attempts ?? 5;
  const sleep = opts.sleep ?? ((ms: number) => new Promise<void>((r) => setTimeout(r, ms)));
  let last: unknown;
  for (let i = 0; i < attempts; i++) {
    try {
      return await fn();
    } catch (e) {
      last = e;
      if (!(e instanceof ApiError) || !e.retryable || i === attempts - 1) throw e;
      opts.onRetry?.(i + 1, e);
      const ra = (e as ApiError & { retryAfter?: number | null }).retryAfter;
      await sleep(ra ?? backoffDelay(i, opts.backoff));
    }
  }
  throw last;
}

export const api = new Api();
