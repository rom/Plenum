// Thin fetch wrapper: JSON in/out, CSRF header for presenter calls,
// participant bearer token for audience calls, typed errors.

export class ApiError extends Error {
  status: number;
  code: string;
  constructor(status: number, message: string, code = '') {
    super(message);
    this.status = status;
    this.code = code;
  }
}

let csrf = '';
export function setCSRF(token: string) {
  csrf = token;
}

export interface RequestOpts {
  body?: unknown;
  token?: string; // participant token
  raw?: BodyInit; // raw body (FormData, text)
  contentType?: string;
  signal?: AbortSignal;
}

export async function request<T = any>(method: string, path: string, opts: RequestOpts = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' };
  let body: BodyInit | undefined;
  if (opts.raw !== undefined) {
    body = opts.raw;
    if (opts.contentType) headers['Content-Type'] = opts.contentType;
  } else if (opts.body !== undefined) {
    body = JSON.stringify(opts.body);
    headers['Content-Type'] = 'application/json';
  }
  if (method !== 'GET' && csrf) headers['X-CSRF-Token'] = csrf;
  if (opts.token) headers['Authorization'] = 'Bearer ' + opts.token;
  let res: Response;
  try {
    res = await fetch(path, { method, headers, body, credentials: 'same-origin', signal: opts.signal });
  } catch (e) {
    if ((e as Error).name === 'AbortError') throw e;
    throw new ApiError(0, 'network', 'network');
  }
  const ct = res.headers.get('Content-Type') || '';
  const data = ct.includes('application/json') ? await res.json().catch(() => ({})) : await res.text();
  if (!res.ok) {
    const msg = typeof data === 'object' && data && 'error' in data ? (data as any).error : res.statusText;
    const code = typeof data === 'object' && data && 'code' in data ? (data as any).code : '';
    throw new ApiError(res.status, msg, code);
  }
  return data as T;
}

export const api = {
  get: <T = any>(p: string, o?: RequestOpts) => request<T>('GET', p, o),
  post: <T = any>(p: string, body?: unknown, o?: RequestOpts) => request<T>('POST', p, { ...o, body: body ?? {} }),
  put: <T = any>(p: string, body?: unknown, o?: RequestOpts) => request<T>('PUT', p, { ...o, body: body ?? {} }),
  del: <T = any>(p: string, o?: RequestOpts) => request<T>('DELETE', p, o),
};

/** Retry a request with exponential backoff while the network is down. */
export async function withRetry<T>(fn: () => Promise<T>, onRetry?: (attempt: number) => void, max = 8): Promise<T> {
  let attempt = 0;
  for (;;) {
    try {
      return await fn();
    } catch (e) {
      const err = e as ApiError;
      const transient = err.status === 0 || err.status === 502 || err.status === 503 || err.status === 504 || err.status === 429;
      if (!transient || attempt >= max) throw e;
      attempt++;
      onRetry?.(attempt);
      const delay = Math.min(8000, 400 * 2 ** attempt) * (0.7 + Math.random() * 0.6);
      await new Promise((r) => setTimeout(r, delay));
    }
  }
}
