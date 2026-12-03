// Safe localStorage wrapper: private browsing, disabled storage and quota
// errors must never break voting.

export interface KV {
  getItem(k: string): string | null;
  setItem(k: string, v: string): void;
  removeItem(k: string): void;
}

class MemoryKV implements KV {
  private m = new Map<string, string>();
  getItem(k: string) {
    return this.m.has(k) ? (this.m.get(k) as string) : null;
  }
  setItem(k: string, v: string) {
    this.m.set(k, v);
  }
  removeItem(k: string) {
    this.m.delete(k);
  }
}

export function pickStorage(candidate?: () => KV | undefined): KV {
  try {
    const s = candidate?.();
    if (s) {
      const probe = '__plenum_probe__';
      s.setItem(probe, '1');
      s.removeItem(probe);
      return s;
    }
  } catch {
    /* fall through */
  }
  return new MemoryKV();
}

export class Store {
  constructor(private kv: KV, private prefix = 'plenum:') {}

  get(key: string): string | null {
    try {
      return this.kv.getItem(this.prefix + key);
    } catch {
      return null;
    }
  }
  set(key: string, value: string): void {
    try {
      this.kv.setItem(this.prefix + key, value);
    } catch {
      /* quota or disabled: ignore */
    }
  }
  remove(key: string): void {
    try {
      this.kv.removeItem(this.prefix + key);
    } catch {
      /* ignore */
    }
  }
  getJSON<T>(key: string, fallback: T): T {
    const raw = this.get(key);
    if (raw == null) return fallback;
    try {
      const v = JSON.parse(raw);
      return v === null || v === undefined ? fallback : (v as T);
    } catch {
      return fallback;
    }
  }
  setJSON(key: string, value: unknown): void {
    try {
      this.set(key, JSON.stringify(value));
    } catch {
      /* cyclic etc. */
    }
  }

  token(code: string): string | null {
    return this.get('token:' + code);
  }
  setToken(code: string, token: string): void {
    this.set('token:' + code, token);
  }
  clearToken(code: string): void {
    this.remove('token:' + code);
  }
  /** Answered slides are tracked per slide id and round so a reset re-opens voting. */
  answered(code: string): Record<string, number> {
    const v = this.getJSON<Record<string, number>>('answered:' + code, {});
    return typeof v === 'object' && !Array.isArray(v) ? v : {};
  }
  markAnswered(code: string, slideID: string, round: number): void {
    this.mark('answered:' + code, slideID, round);
  }
  /** Slides whose answer the server confirmed as stored (durable receipts), by round. */
  savedAnswers(code: string): Record<string, number> {
    const v = this.getJSON<Record<string, number>>('saved:' + code, {});
    return typeof v === 'object' && v !== null && !Array.isArray(v) ? v : {};
  }
  markSaved(code: string, slideID: string, round: number): void {
    this.mark('saved:' + code, slideID, round);
  }
  private mark(key: string, slideID: string, round: number): void {
    const a = this.getJSON<Record<string, number>>(key, {});
    const m = typeof a === 'object' && a !== null && !Array.isArray(a) ? a : {};
    m[slideID] = round;
    const keys = Object.keys(m);
    if (keys.length > 300) delete m[keys[0]];
    this.setJSON(key, m);
  }
}

const browser = typeof window !== 'undefined' ? () => window.localStorage : undefined;
export const store = new Store(pickStorage(browser));
