// Loads rendered library sounds: in a worker where the browser has one
// (rendering a music loop takes a few hundred milliseconds), otherwise in
// the page. Results are kept for the most recently used sounds, so a
// background track that comes back, or an effect that repeats, plays at
// once.

import type { RenderReply, RenderRequest } from './render';

export interface Rendered {
  data: Float32Array;
  rate: number;
  loop: boolean;
}

/** Rendered sounds kept in memory (a music loop is about 3 MB). */
export const CACHE_SIZE = 10;

const cache = new Map<string, Promise<Rendered | null>>();
let worker: Worker | null | undefined;
let seq = 0;
const waiting = new Map<number, { id: string; resolve: (r: Rendered | null) => void }>();

function inPage(id: string): Promise<Rendered | null> {
  return import('./render').then((m) => {
    const r = m.handleRender({ n: 0, id });
    return r.data ? { data: r.data, rate: r.rate, loop: r.loop } : null;
  });
}

function startWorker(): Worker | null {
  if (worker !== undefined) return worker;
  try {
    worker = typeof Worker === 'undefined' ? null : new Worker(new URL('./worker.ts', import.meta.url), { type: 'module' });
  } catch {
    worker = null;
  }
  worker?.addEventListener('message', (e: MessageEvent<RenderReply>) => {
    const w = waiting.get(e.data.n);
    if (!w) return;
    waiting.delete(e.data.n);
    w.resolve(e.data.data ? { data: e.data.data, rate: e.data.rate, loop: e.data.loop } : null);
  });
  worker?.addEventListener('error', () => {
    // A worker that cannot start (a strict policy, an old browser): render in the page.
    worker?.terminate();
    worker = null;
    for (const [n, w] of waiting) {
      waiting.delete(n);
      void inPage(w.id).then(w.resolve);
    }
  });
  return worker;
}

function render(id: string): Promise<Rendered | null> {
  const w = startWorker();
  if (!w) return inPage(id);
  return new Promise((resolve) => {
    const n = ++seq;
    waiting.set(n, { id, resolve });
    w.postMessage({ n, id } satisfies RenderRequest);
  });
}

/** The rendered samples of a library sound (null for an unknown id). */
export function loadLibrary(id: string): Promise<Rendered | null> {
  let p = cache.get(id);
  if (p) {
    cache.delete(id);
    cache.set(id, p);
    return p;
  }
  p = render(id).catch(() => null);
  cache.set(id, p);
  while (cache.size > CACHE_SIZE) cache.delete(cache.keys().next().value as string);
  return p;
}

/** Forgets the worker and the cache (tests). */
export function resetLoader(): void {
  worker?.terminate();
  worker = undefined;
  cache.clear();
  waiting.clear();
}
