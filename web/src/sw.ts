// Plenum service worker: offline app shell for participants. Built to
// /sw.js by the plenum-sw plugin in vite.config.ts; the policy lives in
// lib/swpolicy.ts (unit tested).

import { cacheName, cacheable, classify, OFFLINE_URL, SHELL_URL, staleCaches } from './lib/swpolicy';

declare const __PLENUM_SW_VERSION__: string;
declare const __PLENUM_PRECACHE__: string[];

// Minimal worker typings (the project compiles against the DOM library).
interface SWEvent extends Event {
  waitUntil(p: Promise<unknown>): void;
}
interface SWFetchEvent extends SWEvent {
  readonly request: Request;
  respondWith(r: Promise<Response>): void;
}
interface SWScope {
  readonly location: Location;
  readonly clients: { claim(): Promise<void> };
  skipWaiting(): Promise<void>;
  addEventListener(type: 'install' | 'activate', fn: (e: SWEvent) => void): void;
  addEventListener(type: 'fetch', fn: (e: SWFetchEvent) => void): void;
}

const sw = self as unknown as SWScope;
const CACHE = cacheName(__PLENUM_SW_VERSION__);

sw.addEventListener('install', (e) => {
  e.waitUntil(
    (async () => {
      const c = await caches.open(CACHE);
      // cache: 'reload' bypasses the HTTP cache so the shell matches this build.
      await c.addAll(__PLENUM_PRECACHE__.map((u) => new Request(u, { cache: 'reload' })));
      await sw.skipWaiting();
    })(),
  );
});

sw.addEventListener('activate', (e) => {
  e.waitUntil(
    (async () => {
      for (const n of staleCaches(await caches.keys(), CACHE)) await caches.delete(n);
      await sw.clients.claim();
    })(),
  );
});

async function store(req: Request | string, res: Response) {
  if (!cacheable(res)) return;
  try {
    const c = await caches.open(CACHE);
    await c.put(req, res);
  } catch {
    /* quota: the shell still works from the network */
  }
}

async function participantPage(req: Request): Promise<Response> {
  try {
    const res = await fetch(req);
    // Every participant URL serves the same index.html: keep it as the shell.
    if (res.ok && (res.headers.get('Content-Type') ?? '').includes('text/html')) void store(SHELL_URL, res.clone());
    return res;
  } catch {
    const c = await caches.open(CACHE);
    return (await c.match(SHELL_URL)) ?? (await c.match(OFFLINE_URL)) ?? Response.error();
  }
}

async function asset(req: Request): Promise<Response> {
  const hit = await caches.match(req, { cacheName: CACHE });
  if (hit) return hit;
  const res = await fetch(req);
  void store(req, res.clone());
  return res;
}

async function staticFile(req: Request): Promise<Response> {
  try {
    const res = await fetch(req);
    void store(req, res.clone());
    return res;
  } catch {
    return (await caches.match(req, { cacheName: CACHE })) ?? Response.error();
  }
}

sw.addEventListener('fetch', (e) => {
  const req = e.request;
  const kind = classify(req.method, req.mode, new URL(req.url), sw.location.origin);
  if (kind === 'participant') e.respondWith(participantPage(req));
  else if (kind === 'asset') e.respondWith(asset(req));
  else if (kind === 'static') e.respondWith(staticFile(req));
  // 'bypass': the browser handles it (API, streams, operator pages).
});
