// Durable offline queue for participant actions.
//
// Every state-changing participant action (an answer, a Q&A question, an
// upvote, a nickname) is written to a per-session queue before it is sent,
// with a client-generated idempotency key. The queue survives reloads, tab
// kills and phones going to sleep (IndexedDB, else localStorage, else
// memory), and is flushed strictly in order. The server applies a key at
// most once, so resending after a lost response never double-counts.
//
// The queue is payload-agnostic: it stores a path and a JSON body and never
// looks inside, so new answer types need no changes here.
//
// Durable receipts: an action leaves the queue only once the server has
// settled it. When the server accepted an answer but could not yet confirm
// that it is stored in its database (settled() says false), the action
// stays at the head of the queue marked `accepted` and is sent again with
// the same key after a short backoff; the server then answers with the
// outcome of the original write instead of applying it twice.

import { ApiError } from './api';
import { backoffDelay, type BackoffOptions } from './backoff';
import type { KV } from './storage';

export type ActionKind = 'respond' | 'ask' | 'vote' | 'nickname' | 'avatar';
const kinds: readonly string[] = ['respond', 'ask', 'vote', 'nickname', 'avatar'];

export interface QueuedAction {
  /** Idempotency key, sent as the Idempotency-Key header. */
  id: string;
  kind: ActionKind;
  /** Path relative to the session, e.g. "/respond". */
  path: string;
  body: unknown;
  /** A newer action with the same slot replaces an older unsent one. */
  slot?: string;
  /** Opaque data for the UI (slide id, round…), kept across reloads. */
  meta?: Record<string, unknown>;
  createdAt: number;
  attempts: number;
  /** The server applied it but has not confirmed it is stored yet. */
  accepted?: boolean;
}

/** Server-side format: 16–64 characters of A–Z, a–z, 0–9, - and _. */
export const ACTION_ID_RE = /^[A-Za-z0-9_-]{16,64}$/;

const b64url = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_';

/** Returns a random 24 character key (144 bits). */
export function newActionId(fill?: (b: Uint8Array) => void): string {
  const b = new Uint8Array(24); // 6 bits used per byte: 144 bits
  if (fill) fill(b);
  else if (typeof crypto !== 'undefined' && crypto.getRandomValues) crypto.getRandomValues(b);
  else for (let i = 0; i < b.length; i++) b[i] = Math.floor(Math.random() * 256);
  let out = '';
  for (const x of b) out += b64url[x & 63];
  return out;
}

// ---- storage adapters ----

export interface QueueStore {
  /** False when the queue only lives as long as the page. */
  readonly durable: boolean;
  load(key: string): Promise<unknown>;
  /** Saves the queue; an empty list removes it. May reject (quota). */
  save(key: string, items: QueuedAction[]): Promise<void>;
}

export class MemoryQueueStore implements QueueStore {
  readonly durable = false;
  private m = new Map<string, QueuedAction[]>();
  async load(key: string) {
    return this.m.get(key) ?? [];
  }
  async save(key: string, items: QueuedAction[]) {
    if (items.length) this.m.set(key, items);
    else this.m.delete(key);
  }
}

export class KVQueueStore implements QueueStore {
  readonly durable = true;
  constructor(
    private kv: KV,
    private prefix = 'plenum:outbox:',
  ) {}
  async load(key: string) {
    const raw = this.kv.getItem(this.prefix + key);
    if (!raw) return [];
    try {
      return JSON.parse(raw) as unknown;
    } catch {
      return [];
    }
  }
  async save(key: string, items: QueuedAction[]) {
    if (items.length) this.kv.setItem(this.prefix + key, JSON.stringify(items));
    else this.kv.removeItem(this.prefix + key);
  }
}

export class IDBQueueStore implements QueueStore {
  readonly durable = true;
  static readonly storeName = 'outbox';
  constructor(private db: IDBDatabase) {}

  static open(factory: IDBFactory, name = 'plenum', timeoutMs = 3000): Promise<IDBQueueStore> {
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error('indexedDB did not open')), timeoutMs);
      const done = (fn: () => void) => {
        clearTimeout(timer);
        fn();
      };
      let req: IDBOpenDBRequest;
      try {
        req = factory.open(name, 1);
      } catch (e) {
        done(() => reject(e));
        return;
      }
      req.onupgradeneeded = () => {
        const db = req.result;
        if (!db.objectStoreNames.contains(IDBQueueStore.storeName)) db.createObjectStore(IDBQueueStore.storeName);
      };
      req.onsuccess = () => done(() => resolve(new IDBQueueStore(req.result)));
      req.onerror = () => done(() => reject(req.error ?? new Error('indexedDB failed')));
    });
  }

  private tx<T>(mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
    return new Promise((resolve, reject) => {
      try {
        const t = this.db.transaction(IDBQueueStore.storeName, mode);
        const r = fn(t.objectStore(IDBQueueStore.storeName));
        t.oncomplete = () => resolve(r.result);
        t.onerror = t.onabort = () => reject(t.error ?? new Error('indexedDB transaction failed'));
      } catch (e) {
        reject(e);
      }
    });
  }

  load(key: string): Promise<unknown> {
    return this.tx('readonly', (s) => s.get(key));
  }
  async save(key: string, items: QueuedAction[]) {
    await this.tx<unknown>('readwrite', (s) => (items.length ? s.put(items, key) : s.delete(key)) as IDBRequest<unknown>);
  }
}

/** Picks IndexedDB, then localStorage, then memory. Never rejects. */
export async function openQueueStore(env: { indexedDB?: IDBFactory | null; localStorage?: () => KV | null | undefined } = {}): Promise<QueueStore> {
  if (env.indexedDB) {
    try {
      return await IDBQueueStore.open(env.indexedDB);
    } catch {
      /* private mode, disabled or broken: fall through */
    }
  }
  try {
    const kv = env.localStorage?.();
    if (kv) {
      const probe = 'plenum:outbox-probe';
      kv.setItem(probe, '1');
      kv.removeItem(probe);
      return new KVQueueStore(kv);
    }
  } catch {
    /* fall through */
  }
  return new MemoryQueueStore();
}

/** Keeps only well-formed queue items from untrusted storage. */
export function sanitize(v: unknown): QueuedAction[] {
  if (!Array.isArray(v)) return [];
  const out: QueuedAction[] = [];
  const seen = new Set<string>();
  for (const x of v) {
    if (!x || typeof x !== 'object') continue;
    const a = x as Partial<QueuedAction>;
    if (typeof a.id !== 'string' || !ACTION_ID_RE.test(a.id) || seen.has(a.id)) continue;
    if (typeof a.kind !== 'string' || !kinds.includes(a.kind)) continue;
    if (typeof a.path !== 'string' || !a.path.startsWith('/') || typeof a.createdAt !== 'number') continue;
    seen.add(a.id);
    out.push({
      id: a.id,
      kind: a.kind,
      path: a.path,
      body: a.body,
      slot: typeof a.slot === 'string' ? a.slot : undefined,
      meta: a.meta && typeof a.meta === 'object' ? a.meta : undefined,
      createdAt: a.createdAt,
      attempts: typeof a.attempts === 'number' ? a.attempts : 0,
      accepted: a.accepted === true ? true : undefined,
    });
  }
  return out;
}

// ---- error classification ----

export type Outcome = 'retry' | 'auth' | 'drop';

/**
 * Decides what to do with a failed send. Network errors, timeouts, 429 and
 * 5xx are retried; 401 asks for a re-join; every other 4xx (not current,
 * closed, locked, validation…) will never succeed and is dropped.
 */
export function classify(e: unknown): Outcome {
  if (!(e instanceof ApiError)) return 'retry';
  if (e.status === 401) return 'auth';
  if (e.status === 0 || e.status === 408 || e.status === 429 || e.status >= 500) return 'retry';
  return 'drop';
}

/** Retry-After of a failed request, in ms, if the server sent one. */
export function retryAfterOf(e: unknown): number | null {
  const ra = (e as { retryAfter?: number | null } | null)?.retryAfter;
  return typeof ra === 'number' && Number.isFinite(ra) && ra >= 0 ? ra : null;
}

// ---- the queue ----

export interface Timers {
  set: (fn: () => void, ms: number) => unknown;
  clear: (h: unknown) => void;
}

export interface OutboxOptions {
  store: QueueStore;
  /** Storage key, normally "<code>:<participant>". */
  key: string;
  /** Sends one action. Must send a.id as the idempotency key. */
  send: (a: QueuedAction) => Promise<unknown>;
  /** Called on 401; resolve true once the participant has joined again. */
  reauth?: () => Promise<boolean>;
  onAck?: (a: QueuedAction, result: unknown) => void;
  /**
   * Whether a successful result settles the action. False keeps it queued
   * as accepted (see onAccept) and asks again later. Default: always.
   */
  settled?: (a: QueuedAction, result: unknown) => boolean;
  /** Called when the server accepted an action it has not settled yet. */
  onAccept?: (a: QueuedAction, result: unknown) => void;
  /** Delays between asks for an accepted action (default 1 s → 15 s). */
  confirmBackoff?: BackoffOptions;
  /** reason is the server error code, or "expired" / "full". */
  onDrop?: (a: QueuedAction, reason: string, err?: unknown) => void;
  onChange?: () => void;
  backoff?: BackoffOptions;
  rand?: () => number;
  now?: () => number;
  timers?: Timers;
  newId?: () => string;
  /** Actions older than this are dropped instead of sent (default 12 h). */
  maxAgeMs?: number;
  /** Most queued actions per session (default 200). */
  maxItems?: number;
}

export const queueBackoff: BackoffOptions = { base: 1000, max: 30000 };
export const confirmBackoff: BackoffOptions = { base: 1000, max: 15000 };

export class Outbox {
  items: QueuedAction[] = [];
  /** Delay of the next scheduled retry, or null. */
  nextRetryMs: number | null = null;
  private store: QueueStore;
  private key: string;
  private flushing: Promise<void> | null = null;
  private again = false;
  private inflight: string | null = null;
  private retryTimer: unknown = null;
  private failures = 0;
  private confirms = 0;
  private stopped = false;
  private saving: Promise<void> = Promise.resolve();

  constructor(private o: OutboxOptions) {
    this.store = o.store;
    this.key = o.key;
  }

  get durable(): boolean {
    return this.store.durable;
  }
  get size(): number {
    return this.items.length;
  }
  get sending(): string | null {
    return this.inflight;
  }
  /** Actions the server accepted but has not confirmed as stored. */
  get accepted(): QueuedAction[] {
    return this.items.filter((a) => a.accepted);
  }

  private get now() {
    return this.o.now ?? Date.now;
  }
  private get timers(): Timers {
    return this.o.timers ?? { set: (fn, ms) => setTimeout(fn, ms), clear: (h) => clearTimeout(h as number) };
  }

  /**
   * Loads the persisted queue. Queues stored under older keys (the same
   * person on this phone under a previous participant id) are merged in and
   * removed.
   */
  async load(oldKeys: string[] = []): Promise<void> {
    const merged = new Map<string, QueuedAction>();
    for (const a of this.items) merged.set(a.id, a);
    for (const k of [this.key, ...oldKeys.filter((k) => k && k !== this.key)]) {
      let loaded: QueuedAction[] = [];
      try {
        loaded = sanitize(await this.store.load(k));
      } catch {
        /* unreadable: start empty */
      }
      for (const a of loaded) if (!merged.has(a.id)) merged.set(a.id, a);
      if (k !== this.key) this.persistKey(k, []);
    }
    this.items = [...merged.values()].sort((a, b) => a.createdAt - b.createdAt);
    this.expire();
    this.persist();
    this.changed();
  }

  /** Moves the queue to a new key (the participant id changed). */
  rekey(key: string): void {
    if (key === this.key) return;
    const old = this.key;
    this.key = key;
    this.persistKey(old, []);
    this.persist();
  }

  /**
   * Queues an action and starts sending. Returns null when the queue is
   * full. The body is copied, so later changes by the caller do not leak in.
   */
  enqueue(kind: ActionKind, path: string, body: unknown, opts: { slot?: string; meta?: Record<string, unknown> } = {}): QueuedAction | null {
    // An accepted action was applied by the server already: keep it until
    // it is confirmed, the newer one follows it.
    if (opts.slot) this.items = this.items.filter((a) => a.slot !== opts.slot || a.id === this.inflight || a.accepted);
    if (this.items.length >= (this.o.maxItems ?? 200)) return null;
    const a: QueuedAction = {
      id: (this.o.newId ?? newActionId)(),
      kind,
      path,
      body: body === undefined ? undefined : JSON.parse(JSON.stringify(body)),
      slot: opts.slot,
      meta: opts.meta ? JSON.parse(JSON.stringify(opts.meta)) : undefined,
      createdAt: this.now(),
      attempts: 0,
    };
    this.items.push(a);
    this.persist();
    this.changed();
    void this.flush();
    return a;
  }

  /** Sends queued actions in order until the queue is empty or a send fails. */
  flush(): Promise<void> {
    if (this.stopped) return Promise.resolve();
    if (this.flushing) {
      this.again = true;
      return this.flushing;
    }
    this.clearRetry();
    this.flushing = this.run().finally(() => {
      this.flushing = null;
      if (this.again && !this.stopped && this.items.length) {
        this.again = false;
        void this.flush();
      }
      this.again = false;
    });
    return this.flushing;
  }

  private async run(): Promise<void> {
    let reauthed = false;
    while (!this.stopped) {
      this.expire();
      const a = this.items[0];
      if (!a) {
        this.failures = 0;
        return;
      }
      this.inflight = a.id;
      a.attempts++;
      this.changed();
      let result: unknown;
      try {
        result = await this.o.send(a);
      } catch (e) {
        this.inflight = null;
        const outcome = classify(e);
        if (outcome === 'drop') {
          this.remove(a.id);
          this.o.onDrop?.(a, (e instanceof ApiError && e.code) || 'error', e);
          continue;
        }
        if (outcome === 'auth' && this.o.reauth && !reauthed) {
          reauthed = true;
          let ok = false;
          try {
            ok = await this.o.reauth();
          } catch {
            ok = false;
          }
          if (ok) continue;
        }
        this.again = false;
        this.schedule(retryAfterOf(e) ?? backoffDelay(this.failures, this.o.backoff ?? queueBackoff, this.o.rand));
        this.failures++;
        this.persist();
        this.changed();
        return;
      }
      this.inflight = null;
      this.failures = 0;
      if (this.o.settled && !this.o.settled(a, result)) {
        // Accepted, not stored yet: keep it first in line and ask again.
        const first = !a.accepted;
        a.accepted = true;
        this.persist();
        if (first) this.o.onAccept?.(a, result);
        this.changed();
        this.again = false;
        this.schedule(backoffDelay(this.confirms, this.o.confirmBackoff ?? confirmBackoff, this.o.rand));
        this.confirms++;
        return;
      }
      this.confirms = 0;
      this.remove(a.id);
      this.o.onAck?.(a, result);
    }
  }

  private schedule(ms: number) {
    this.clearRetry();
    this.nextRetryMs = ms;
    this.retryTimer = this.timers.set(() => {
      this.retryTimer = null;
      void this.flush();
    }, ms);
  }

  private clearRetry() {
    if (this.retryTimer) this.timers.clear(this.retryTimer);
    this.retryTimer = null;
    this.nextRetryMs = null;
  }

  /** Drops actions that are too old to apply. */
  private expire() {
    const maxAge = this.o.maxAgeMs ?? 12 * 3600_000;
    const now = this.now();
    for (const a of [...this.items]) {
      if (a.id !== this.inflight && now - a.createdAt > maxAge) {
        this.remove(a.id);
        this.o.onDrop?.(a, 'expired');
      }
    }
  }

  private remove(id: string) {
    const n = this.items.length;
    this.items = this.items.filter((a) => a.id !== id);
    if (this.items.length !== n) {
      this.persist();
      this.changed();
    }
  }

  private changed() {
    this.o.onChange?.();
  }

  private persist() {
    this.persistKey(this.key, this.items.slice());
  }

  /** Serialises writes; on a storage failure, falls back to memory. */
  private persistKey(key: string, items: QueuedAction[]) {
    this.saving = this.saving.then(async () => {
      try {
        await this.store.save(key, items);
      } catch {
        if (!this.store.durable) return;
        this.store = new MemoryQueueStore();
        await this.store.save(this.key, this.items.slice());
        this.changed();
      }
    });
  }

  /** Resolves when every queued write has reached storage. */
  persisted(): Promise<void> {
    return this.saving;
  }

  stop() {
    this.stopped = true;
    this.clearRetry();
  }
}
