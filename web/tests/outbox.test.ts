import { describe, expect, it } from 'vitest';
import { ApiError } from '../src/lib/api';
import type { KV } from '../src/lib/storage';
import {
  ACTION_ID_RE,
  classify,
  IDBQueueStore,
  KVQueueStore,
  MemoryQueueStore,
  newActionId,
  openQueueStore,
  Outbox,
  retryAfterOf,
  sanitize,
  type OutboxOptions,
  type QueuedAction,
  type QueueStore,
} from '../src/lib/outbox';

// ---- helpers ----

function mapKV(): KV & { m: Map<string, string> } {
  const m = new Map<string, string>();
  return { m, getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k) };
}

/** Manual timers: nothing fires until run() is called. */
function manualTimers() {
  const pending = new Map<number, { fn: () => void; ms: number }>();
  let n = 0;
  return {
    pending,
    set: (fn: () => void, ms: number) => {
      pending.set(++n, { fn, ms });
      return n;
    },
    clear: (h: unknown) => void pending.delete(h as number),
    delays: () => [...pending.values()].map((p) => p.ms),
    runAll() {
      const all = [...pending.values()];
      pending.clear();
      for (const p of all) p.fn();
    },
  };
}

const tick = () => new Promise<void>((r) => setTimeout(r, 0));
async function settle(o: Outbox) {
  for (let i = 0; i < 5; i++) await tick();
  await o.persisted();
}

const err = (status: number, code: string, retryAfter: number | null = null) => {
  const e = new ApiError(status, code, code);
  (e as ApiError & { retryAfter?: number | null }).retryAfter = retryAfter;
  return e;
};

let idn = 0;
const ids = () => 'action-id-' + String(++idn).padStart(8, '0');

function makeOutbox(over: Partial<OutboxOptions> & { responses?: Array<unknown | Error> } = {}) {
  const sent: QueuedAction[] = [];
  const acked: string[] = [];
  const dropped: [string, string][] = [];
  const responses = over.responses ?? [];
  const timers = manualTimers();
  let now = 1_000_000;
  const o = new Outbox({
    store: new MemoryQueueStore(),
    key: '123456:p1',
    send: async (a) => {
      sent.push(a);
      const r = responses.length ? responses.shift() : { ok: true };
      if (r instanceof Error) throw r;
      return r;
    },
    onAck: (a) => acked.push(a.id),
    onDrop: (a, reason) => dropped.push([a.id, reason]),
    timers,
    rand: () => 0.5,
    newId: ids,
    now: () => now,
    ...over,
  });
  return { o, sent, acked, dropped, timers, advance: (ms: number) => (now += ms) };
}

// ---- fake IndexedDB (only what IDBQueueStore uses) ----

function fakeIDB(opts: { failOpen?: boolean; failTx?: boolean; throwOpen?: boolean } = {}) {
  const data = new Map<string, unknown>();
  const stores = new Set<string>();
  const db = {
    objectStoreNames: { contains: (n: string) => stores.has(n) },
    createObjectStore: (n: string) => void stores.add(n),
    transaction(_name: string, _mode: string) {
      if (opts.failTx) throw new Error('InvalidStateError');
      const t: any = { oncomplete: null, onerror: null, onabort: null, error: null };
      const req = (fn: () => unknown) => {
        const r: any = { result: undefined };
        queueMicrotask(() => {
          r.result = fn();
          queueMicrotask(() => t.oncomplete?.());
        });
        return r;
      };
      t.objectStore = () => ({
        get: (k: string) => req(() => structuredClone(data.get(k))),
        put: (v: unknown, k: string) => req(() => void data.set(k, structuredClone(v))),
        delete: (k: string) => req(() => void data.delete(k)),
      });
      return t;
    },
  };
  const factory = {
    open(_n: string, _v: number) {
      if (opts.throwOpen) throw new Error('SecurityError');
      const r: any = { result: db, error: new Error('denied') };
      queueMicrotask(() => {
        if (opts.failOpen) return r.onerror?.();
        if (!stores.size) r.onupgradeneeded?.();
        r.onsuccess?.();
      });
      return r;
    },
  };
  return { factory: factory as unknown as IDBFactory, data };
}

// ---- tests ----

describe('newActionId', () => {
  it('matches the server key format and is unique', () => {
    const seen = new Set<string>();
    for (let i = 0; i < 200; i++) {
      const id = newActionId();
      expect(id).toMatch(ACTION_ID_RE);
      seen.add(id);
    }
    expect(seen.size).toBe(200);
    expect(newActionId((b) => b.fill(0))).toBe('A'.repeat(24));
  });
  it('works without crypto', () => {
    const c = globalThis.crypto;
    Object.defineProperty(globalThis, 'crypto', { value: undefined, configurable: true });
    try {
      expect(newActionId()).toMatch(ACTION_ID_RE);
    } finally {
      Object.defineProperty(globalThis, 'crypto', { value: c, configurable: true });
    }
  });
  it('rejects keys outside the boundary', () => {
    expect(ACTION_ID_RE.test('a'.repeat(15))).toBe(false);
    expect(ACTION_ID_RE.test('a'.repeat(16))).toBe(true);
    expect(ACTION_ID_RE.test('a'.repeat(64))).toBe(true);
    expect(ACTION_ID_RE.test('a'.repeat(65))).toBe(false);
    expect(ACTION_ID_RE.test('a'.repeat(15) + '.')).toBe(false);
  });
});

describe('classify', () => {
  it('retries network, timeouts, 429 and 5xx; re-joins on 401; drops other 4xx', () => {
    expect(classify(err(0, 'network'))).toBe('retry');
    expect(classify(err(408, 'timeout'))).toBe('retry');
    expect(classify(err(429, 'rate_limited'))).toBe('retry');
    expect(classify(err(500, 'internal'))).toBe('retry');
    expect(classify(err(503, 'busy'))).toBe('retry');
    expect(classify(err(401, 'rejoin'))).toBe('auth');
    for (const [s, c] of [[400, 'invalid'], [404, 'not_found'], [409, 'not_current'], [409, 'locked'], [409, 'closed'], [413, 'too_large'], [422, 'rejected']] as const)
      expect(classify(err(s, c))).toBe('drop');
    expect(classify(new TypeError('boom'))).toBe('retry');
  });
  it('reads Retry-After', () => {
    expect(retryAfterOf(err(429, 'rate_limited', 4000))).toBe(4000);
    expect(retryAfterOf(err(429, 'rate_limited'))).toBeNull();
    expect(retryAfterOf(null)).toBeNull();
    expect(retryAfterOf({ retryAfter: -1 })).toBeNull();
  });
});

describe('sanitize', () => {
  it('keeps only well-formed, unique items', () => {
    const good = { id: 'x'.repeat(20), kind: 'respond', path: '/respond', body: { a: 1 }, createdAt: 1, attempts: 2, slot: 's', meta: { m: 1 } };
    expect(sanitize('nope')).toEqual([]);
    expect(
      sanitize([
        good,
        good,
        null,
        5,
        { ...good, id: 'short' },
        { ...good, id: 'y'.repeat(20), kind: 'react' },
        { ...good, id: 'z'.repeat(20), path: 'http://evil' },
        { ...good, id: 'w'.repeat(20), createdAt: 'x' },
        { ...good, id: 'v'.repeat(20), attempts: undefined, slot: 5, meta: 'x' },
      ]),
    ).toEqual([good, { ...good, id: 'v'.repeat(20), attempts: 0, slot: undefined, meta: undefined }]);
  });
});

describe('Outbox', () => {
  it('sends in order and acknowledges', async () => {
    const { o, sent, acked } = makeOutbox();
    const a = o.enqueue('respond', '/respond', { slide_id: 's1', answer: { choices: ['a'] } })!;
    const b = o.enqueue('ask', '/questions', { text: 'q' })!;
    const c = o.enqueue('vote', '/questions/q1/vote', { on: true })!;
    await settle(o);
    expect(sent.map((x) => x.id)).toEqual([a.id, b.id, c.id]);
    expect(acked).toEqual([a.id, b.id, c.id]);
    expect(o.size).toBe(0);
    expect(o.sending).toBeNull();
  });

  it('copies the body so later mutations do not leak in', async () => {
    const { o, sent } = makeOutbox({ responses: [err(0, 'network')] });
    const body = { answer: { choices: ['a'] } };
    o.enqueue('respond', '/respond', body, { meta: { slideId: 's' } });
    body.answer.choices.push('b');
    await settle(o);
    expect(sent[0].body).toEqual({ answer: { choices: ['a'] } });
    expect(o.items[0].meta).toEqual({ slideId: 's' });
  });

  it('replaces an unsent action in the same slot (dedupe) but keeps multi-entry actions', async () => {
    const { o, sent, timers } = makeOutbox({ responses: [err(0, 'network')] });
    o.enqueue('respond', '/respond', { v: 1 }, { slot: 'respond:s1' });
    await settle(o); // first send failed: v1 is queued, retry is scheduled
    o.enqueue('respond', '/respond', { v: 2 }, { slot: 'respond:s1' });
    o.enqueue('respond', '/respond', { w: 'a' });
    o.enqueue('respond', '/respond', { w: 'b' });
    await settle(o);
    expect(o.items.length).toBe(0);
    expect(sent.map((s) => s.body)).toEqual([{ v: 1 }, { v: 2 }, { w: 'a' }, { w: 'b' }]);
    expect(timers.pending.size).toBe(0);
  });

  it('never replaces the action that is in flight', async () => {
    let release!: () => void;
    const sent: unknown[] = [];
    const o = new Outbox({
      store: new MemoryQueueStore(),
      key: 'k',
      newId: ids,
      send: (a) => {
        sent.push(a.body);
        if (sent.length === 1) return new Promise((r) => (release = () => r({})));
        return Promise.resolve({});
      },
    });
    o.enqueue('respond', '/respond', { v: 1 }, { slot: 's' });
    await tick();
    expect(o.sending).not.toBeNull();
    o.enqueue('respond', '/respond', { v: 2 }, { slot: 's' });
    expect(o.items.length).toBe(2);
    release();
    await settle(o);
    expect(sent).toEqual([{ v: 1 }, { v: 2 }]);
  });

  it('backs off with jitter on network errors and keeps order', async () => {
    const { o, sent, acked, timers } = makeOutbox({ responses: [err(0, 'network'), err(503, 'busy'), {}, {}] });
    const a = o.enqueue('respond', '/respond', { n: 1 })!;
    const b = o.enqueue('respond', '/respond', { n: 2 })!;
    await settle(o);
    expect(sent.length).toBe(1);
    expect(timers.delays()).toEqual([500]); // base 1000 * 2^0 * 0.5
    expect(o.nextRetryMs).toBe(500);
    timers.runAll();
    await settle(o);
    expect(sent.length).toBe(2);
    expect(timers.delays()).toEqual([1000]); // 2000 * 0.5
    timers.runAll();
    await settle(o);
    expect(acked).toEqual([a.id, b.id]);
    expect(sent.map((s) => s.id)).toEqual([a.id, a.id, a.id, b.id]);
    expect(sent[2].attempts).toBe(3);
  });

  it('keeps an accepted but unsaved answer first in line and asks again until it is saved', async () => {
    const accepted: string[] = [];
    const pending = { durability: 'durable', saved: false };
    const { o, sent, acked, timers } = makeOutbox({
      responses: [pending, pending, { durability: 'durable', saved: true }, {}],
      settled: (_a, r) => (r as { saved?: boolean }).saved !== false,
      onAccept: (a) => accepted.push(a.id),
    });
    const a = o.enqueue('respond', '/respond', { v: 1 }, { slot: 'respond:s1' })!;
    const b = o.enqueue('respond', '/respond', { w: 'x' })!;
    await settle(o);
    // Accepted, not saved: still queued (marked), nothing after it sent yet.
    expect(sent.map((s) => s.id)).toEqual([a.id]);
    expect(o.items[0].accepted).toBe(true);
    expect(o.accepted.map((x) => x.id)).toEqual([a.id]);
    expect(accepted).toEqual([a.id]);
    expect(acked).toEqual([]);
    expect(timers.delays()).toEqual([500]); // confirm backoff: 1000 * 0.5
    // A newer answer in the same slot does not replace an accepted one.
    const c = o.enqueue('respond', '/respond', { v: 2 }, { slot: 'respond:s1' })!;
    await settle(o); // the enqueue flushes: asks again, still not saved
    expect(o.items.map((x) => x.id)).toEqual([a.id, b.id, c.id]);
    expect(accepted).toEqual([a.id]); // announced once
    expect(timers.delays()).toEqual([1000]); // 2000 * 0.5
    timers.runAll();
    await settle(o);
    expect(acked).toEqual([a.id, b.id, c.id]);
    expect(sent.map((s) => s.id)).toEqual([a.id, a.id, a.id, b.id, c.id]);
    expect(o.size).toBe(0);
  });

  it('remembers accepted answers across a reload', async () => {
    const kv = mapKV();
    const store = new KVQueueStore(kv);
    const timers = manualTimers();
    const o = new Outbox({ store, key: 'k', newId: ids, timers, rand: () => 0.5, send: async () => ({ saved: false }), settled: () => false });
    o.enqueue('respond', '/respond', { v: 1 });
    await settle(o);
    o.stop();
    const o2 = new Outbox({ store, key: 'k', send: async () => ({}) });
    await o2.load();
    expect(o2.items[0].accepted).toBe(true);
    expect(sanitize([{ ...o2.items[0], accepted: 'yes' }])[0].accepted).toBeUndefined();
  });

  it('respects Retry-After on 429', async () => {
    const { o, timers, sent } = makeOutbox({ responses: [err(429, 'rate_limited', 7000)] });
    o.enqueue('respond', '/respond', {});
    await settle(o);
    expect(timers.delays()).toEqual([7000]);
    // An online event (flush) cancels the wait and sends now.
    await o.flush();
    await settle(o);
    expect(sent.length).toBe(2);
    expect(timers.pending.size).toBe(0);
  });

  it('drops actions the server will never accept and continues', async () => {
    const { o, dropped, acked, timers } = makeOutbox({ responses: [err(409, 'not_current'), err(400, 'invalid'), {}] });
    const a = o.enqueue('respond', '/respond', {})!;
    const b = o.enqueue('respond', '/respond', {})!;
    const c = o.enqueue('respond', '/respond', {})!;
    await settle(o);
    expect(dropped).toEqual([
      [a.id, 'not_current'],
      [b.id, 'invalid'],
    ]);
    expect(acked).toEqual([c.id]);
    expect(timers.pending.size).toBe(0);
    // Non-API errors without a code are still retried, not dropped.
    const x = makeOutbox({ responses: [new TypeError('x')] });
    x.o.enqueue('respond', '/respond', {});
    await settle(x.o);
    expect(x.o.size).toBe(1);
  });

  it('labels drops without a server code', async () => {
    const { o, dropped } = makeOutbox({ responses: [Object.assign(new ApiError(418, '', 'teapot'), { code: undefined as unknown as string })] });
    o.enqueue('respond', '/respond', {});
    await settle(o);
    expect(dropped[0][1]).toBe('error');
  });

  it('re-joins once on 401 and then resends', async () => {
    let reauths = 0;
    const { o, acked, sent } = makeOutbox({ responses: [err(401, 'rejoin'), {}], reauth: async () => (++reauths, true) });
    const a = o.enqueue('respond', '/respond', {})!;
    await settle(o);
    expect(reauths).toBe(1);
    expect(acked).toEqual([a.id]);
    expect(sent.length).toBe(2);
  });

  it('backs off when re-joining fails or keeps failing', async () => {
    const r1 = makeOutbox({ responses: [err(401, 'rejoin')], reauth: async () => false });
    r1.o.enqueue('respond', '/respond', {});
    await settle(r1.o);
    expect(r1.timers.pending.size).toBe(1);
    const r2 = makeOutbox({ responses: [err(401, 'rejoin')], reauth: () => Promise.reject(new Error('x')) });
    r2.o.enqueue('respond', '/respond', {});
    await settle(r2.o);
    expect(r2.timers.pending.size).toBe(1);
    const r3 = makeOutbox({ responses: [err(401, 'rejoin'), err(401, 'rejoin')], reauth: async () => true });
    r3.o.enqueue('respond', '/respond', {});
    await settle(r3.o);
    expect(r3.sent.length).toBe(2);
    expect(r3.timers.pending.size).toBe(1);
    const r4 = makeOutbox({ responses: [err(401, 'rejoin')] });
    r4.o.enqueue('respond', '/respond', {});
    await settle(r4.o);
    expect(r4.o.size).toBe(1);
  });

  it('expires actions that are too old', async () => {
    const { o, dropped, advance, timers, sent } = makeOutbox({ responses: [err(0, 'network')], maxAgeMs: 60_000 });
    const a = o.enqueue('respond', '/respond', {})!;
    await settle(o);
    advance(61_000);
    timers.runAll();
    await settle(o);
    expect(dropped).toEqual([[a.id, 'expired']]);
    expect(sent.length).toBe(1);
    expect(o.size).toBe(0);
  });

  it('bounds the queue', () => {
    const { o } = makeOutbox({ maxItems: 2, send: () => new Promise(() => {}) });
    expect(o.enqueue('ask', '/questions', {})).not.toBeNull();
    expect(o.enqueue('ask', '/questions', {})).not.toBeNull();
    expect(o.enqueue('ask', '/questions', {})).toBeNull();
  });

  it('coalesces concurrent flushes and picks up actions queued meanwhile', async () => {
    const { o, sent } = makeOutbox();
    const p1 = o.flush();
    const p2 = o.flush();
    expect(p1).toBe(p2);
    o.enqueue('ask', '/questions', { t: 1 });
    await settle(o);
    expect(sent.length).toBe(1);
  });

  it('does nothing after stop', async () => {
    const { o, sent, timers } = makeOutbox({ responses: [err(0, 'network')] });
    o.enqueue('ask', '/questions', {});
    await settle(o);
    o.stop();
    expect(timers.pending.size).toBe(0);
    await o.flush();
    expect(sent.length).toBe(1);
  });

  it('uses real timers by default', async () => {
    const o = new Outbox({ store: new MemoryQueueStore(), key: 'k', send: () => Promise.reject(err(0, 'network')), backoff: { base: 2, max: 2 } });
    o.enqueue('ask', '/questions', {});
    await new Promise((r) => setTimeout(r, 20));
    expect(o.items[0].attempts).toBeGreaterThan(1);
    o.stop();
  });
});

describe('Outbox persistence', () => {
  it('survives a reload (localStorage adapter)', async () => {
    const kv = mapKV();
    const first = makeOutbox({ store: new KVQueueStore(kv), responses: [err(0, 'network')] });
    const a = first.o.enqueue('respond', '/respond', { slide_id: 's1' }, { slot: 'respond:s1', meta: { slideId: 's1', round: 0 } })!;
    const b = first.o.enqueue('ask', '/questions', { text: 'q' })!;
    await settle(first.o);
    first.o.stop(); // the tab is closed
    expect(JSON.parse(kv.m.get('plenum:outbox:123456:p1')!).length).toBe(2);

    const second = makeOutbox({ store: new KVQueueStore(kv) });
    await second.o.load();
    expect(second.o.items.map((x) => x.id)).toEqual([a.id, b.id]);
    expect(second.o.items[0].meta).toEqual({ slideId: 's1', round: 0 });
    await second.o.flush();
    await settle(second.o);
    expect(second.sent.map((x) => x.id)).toEqual([a.id, b.id]); // same keys: the server dedupes
    expect(kv.m.has('plenum:outbox:123456:p1')).toBe(false);
  });

  it('survives a reload (IndexedDB adapter)', async () => {
    const idb = fakeIDB();
    const s1 = await openQueueStore({ indexedDB: idb.factory });
    expect(s1).toBeInstanceOf(IDBQueueStore);
    const first = makeOutbox({ store: s1, responses: [err(0, 'network')] });
    const a = first.o.enqueue('respond', '/respond', { x: 1 })!;
    await settle(first.o);
    first.o.stop();
    const s2 = await openQueueStore({ indexedDB: idb.factory });
    const second = makeOutbox({ store: s2 });
    await second.o.load();
    expect(second.o.items.map((x) => x.id)).toEqual([a.id]);
    await second.o.flush();
    await settle(second.o);
    expect(idb.data.size).toBe(0);
  });

  it('merges queues stored under an older participant id and re-keys', async () => {
    const kv = mapKV();
    const store = new KVQueueStore(kv);
    const old: QueuedAction = { id: 'old-action-0000001', kind: 'respond', path: '/respond', body: {}, createdAt: 999_000, attempts: 1 };
    await store.save('123456:p0', [old]);
    await store.save('123456:p1', [{ ...old, id: 'new-action-0000001', createdAt: 999_500 }]);
    const { o } = makeOutbox({ store, send: () => new Promise(() => {}) });
    await o.load(['123456:p0', '', '123456:p1']);
    expect(o.items.map((x) => x.id)).toEqual(['old-action-0000001', 'new-action-0000001']);
    await o.persisted();
    expect(kv.m.has('plenum:outbox:123456:p0')).toBe(false);
    o.rekey('123456:p2');
    o.rekey('123456:p2');
    await o.persisted();
    expect(kv.m.has('plenum:outbox:123456:p1')).toBe(false);
    expect(JSON.parse(kv.m.get('plenum:outbox:123456:p2')!).length).toBe(2);
  });

  it('tolerates corrupt or unreadable storage', async () => {
    const kv = mapKV();
    kv.m.set('plenum:outbox:123456:p1', '{corrupt');
    const { o } = makeOutbox({ store: new KVQueueStore(kv) });
    await o.load();
    expect(o.size).toBe(0);
    const broken: QueueStore = { durable: true, load: () => Promise.reject(new Error('x')), save: async () => {} };
    const b = makeOutbox({ store: broken });
    await b.o.load();
    expect(b.o.size).toBe(0);
  });

  it('falls back to memory when storage fails (quota exceeded)', async () => {
    let changes = 0;
    const full: QueueStore = {
      durable: true,
      load: async () => [],
      save: () => Promise.reject(new DOMException('full', 'QuotaExceededError')),
    };
    const { o, acked } = makeOutbox({ store: full, onChange: () => changes++, responses: [err(0, 'network'), {}] });
    expect(o.durable).toBe(true);
    o.enqueue('respond', '/respond', {});
    await settle(o);
    expect(o.durable).toBe(false);
    expect(o.size).toBe(1); // still queued, in memory
    expect(changes).toBeGreaterThan(0);
    await o.flush();
    await settle(o);
    expect(acked.length).toBe(1);
  });

  it('memory store save failure is ignored', async () => {
    const mem = new MemoryQueueStore();
    mem.save = () => Promise.reject(new Error('x'));
    const { o } = makeOutbox({ store: mem, send: () => new Promise(() => {}) });
    o.enqueue('ask', '/questions', {});
    await o.persisted();
    expect(o.size).toBe(1);
  });
});

describe('openQueueStore', () => {
  it('falls back from IndexedDB to localStorage to memory', async () => {
    expect(await openQueueStore({ indexedDB: fakeIDB({ failOpen: true }).factory, localStorage: () => mapKV() })).toBeInstanceOf(KVQueueStore);
    expect(await openQueueStore({ indexedDB: fakeIDB({ throwOpen: true }).factory, localStorage: () => mapKV() })).toBeInstanceOf(KVQueueStore);
    const denied: KV = {
      getItem: () => null,
      setItem: () => {
        throw new Error('denied');
      },
      removeItem: () => {},
    };
    const m = await openQueueStore({ indexedDB: null, localStorage: () => denied });
    expect(m).toBeInstanceOf(MemoryQueueStore);
    expect(m.durable).toBe(false);
    expect(await openQueueStore()).toBeInstanceOf(MemoryQueueStore);
    expect(await openQueueStore({ localStorage: () => null })).toBeInstanceOf(MemoryQueueStore);
  });

  it('times out a hanging IndexedDB open', async () => {
    const hanging = { open: () => ({}) } as unknown as IDBFactory;
    await expect(IDBQueueStore.open(hanging, 'x', 5)).rejects.toThrow(/did not open/);
  });

  it('reports IndexedDB transaction failures so the queue can fall back', async () => {
    const s = await IDBQueueStore.open(fakeIDB({ failTx: true }).factory);
    await expect(s.load('k')).rejects.toThrow();
    await expect(s.save('k', [])).rejects.toThrow();
  });

  it('memory store round-trips', async () => {
    const m = new MemoryQueueStore();
    const a: QueuedAction = { id: 'x'.repeat(16), kind: 'ask', path: '/questions', body: 1, createdAt: 1, attempts: 0 };
    await m.save('k', [a]);
    expect(await m.load('k')).toEqual([a]);
    await m.save('k', []);
    expect(await m.load('k')).toEqual([]);
  });
});
