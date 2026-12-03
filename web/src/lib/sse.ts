// Realtime stream client. Wraps EventSource with:
//  - exponential backoff + jitter on errors (instead of the browser's fixed retry),
//  - a watchdog: if nothing (not even a ping) arrives for `staleMs`, reconnect,
//  - an optional WebSocket transport carrying the same frames: SSE first (or
//    WebSocket first when the server prefers it), switching transport after
//    repeated failures, and sticking to whichever one last worked,
//  - fallback polling of a REST snapshot after repeated failures,
//  - stop() for cleanup.
// Every frame is a full snapshot, so a reconnect needs no replay.

import { backoffDelay, type BackoffOptions } from './backoff';

export interface ESLike {
  onmessage: ((ev: { data: string }) => void) | null;
  onerror: ((ev: unknown) => void) | null;
  onopen: ((ev: unknown) => void) | null;
  addEventListener?(type: string, fn: (ev: { data: string }) => void): void;
  close(): void;
}

export type ConnState = 'connecting' | 'open' | 'reconnecting' | 'polling' | 'closed';

export type Transport = 'sse' | 'ws';

/**
 * Picks the transport for the next attempt after `failures` consecutive
 * failures: the preferred one first, then alternating every `switchAfter`
 * failures, so a network that blocks one transport ends up on the other.
 * Without a WebSocket URL it is always SSE.
 */
export function pickTransport(failures: number, preferred: Transport, hasWS: boolean, switchAfter = 2): Transport {
  if (!hasWS) return 'sse';
  const other: Transport = preferred === 'sse' ? 'ws' : 'sse';
  return Math.floor(Math.max(0, failures) / Math.max(1, switchAfter)) % 2 === 0 ? preferred : other;
}

/** Absolute ws(s):// URL for a same-origin path. */
export function wsURL(path: string, loc: { protocol: string; host: string }): string {
  return (loc.protocol === 'https:' ? 'wss://' : 'ws://') + loc.host + path;
}

export interface WSLike {
  onmessage: ((ev: { data: unknown }) => void) | null;
  onerror: ((ev: unknown) => void) | null;
  onopen: ((ev: unknown) => void) | null;
  onclose: ((ev: unknown) => void) | null;
  close(): void;
}

/** Adapts a WebSocket to the EventSource-like interface LiveStream uses. A
 *  close is reported as an error so the stream reconnects. */
export function wsAsES(ws: WSLike): ESLike {
  const es: ESLike = {
    onmessage: null,
    onerror: null,
    onopen: null,
    close: () => {
      ws.onmessage = ws.onerror = ws.onopen = ws.onclose = null;
      ws.close();
    },
  };
  ws.onopen = (ev) => es.onopen?.(ev);
  ws.onmessage = (ev) => {
    if (typeof ev.data === 'string') es.onmessage?.({ data: ev.data });
  };
  ws.onerror = (ev) => es.onerror?.(ev);
  ws.onclose = (ev) => es.onerror?.(ev);
  return es;
}

export interface StreamOptions<T> {
  url: string;
  open?: (url: string) => ESLike;
  /** Absolute ws(s):// URL of the WebSocket variant of the stream. */
  wsUrl?: string;
  openWS?: (url: string) => ESLike;
  prefer?: Transport;
  switchAfterFailures?: number;
  poll?: () => Promise<T>;
  onFrame: (f: T) => void;
  onState?: (s: ConnState) => void;
  onBye?: () => void;
  backoff?: BackoffOptions;
  staleMs?: number;
  pollAfterFailures?: number;
  pollEveryMs?: number;
  timers?: { set: (fn: () => void, ms: number) => unknown; clear: (h: unknown) => void };
  rand?: () => number;
}

export class LiveStream<T extends { type?: string }> {
  private es: ESLike | null = null;
  private failures = 0;
  private stopped = false;
  private reconnectTimer: unknown = null;
  private staleTimer: unknown = null;
  private pollTimer: unknown = null;
  state: ConnState = 'connecting';
  lastFrameAt = 0;
  transport: Transport = 'sse';
  private preferred: Transport;

  constructor(private o: StreamOptions<T>) {
    this.preferred = o.wsUrl && o.prefer === 'ws' ? 'ws' : 'sse';
  }

  private get timers() {
    return this.o.timers ?? { set: (fn: () => void, ms: number) => setTimeout(fn, ms), clear: (h: unknown) => clearTimeout(h as number) };
  }

  private setState(s: ConnState) {
    if (this.state !== s) {
      this.state = s;
      this.o.onState?.(s);
    }
  }

  start(): this {
    this.stopped = false;
    this.connect();
    return this;
  }

  private connect() {
    if (this.stopped) return;
    this.closeES();
    this.setState(this.failures === 0 ? 'connecting' : 'reconnecting');
    const tr = pickTransport(this.failures, this.preferred, !!this.o.wsUrl, this.o.switchAfterFailures);
    this.transport = tr;
    let es: ESLike;
    try {
      if (tr === 'ws') {
        const openWS = this.o.openWS ?? ((u: string) => wsAsES(new WebSocket(u) as unknown as WSLike));
        es = openWS(this.o.wsUrl!);
      } else {
        const open = this.o.open ?? ((u: string) => new EventSource(u) as unknown as ESLike);
        es = open(this.o.url);
      }
    } catch {
      this.fail();
      return;
    }
    this.es = es;
    es.onopen = () => {
      this.opened();
      this.armWatchdog();
    };
    es.onmessage = (ev) => this.handle(ev.data);
    es.onerror = () => this.fail();
    es.addEventListener?.('bye', () => {
      this.o.onBye?.();
      this.fail();
    });
    this.armWatchdog();
  }

  /** Parses and dispatches one frame; malformed frames are ignored. */
  handle(data: string) {
    let f: T;
    try {
      f = JSON.parse(data) as T;
    } catch {
      return;
    }
    if (!f || typeof f !== 'object') return;
    this.lastFrameAt = Date.now();
    this.armWatchdog();
    if (this.state !== 'open') this.opened();
    if (f.type === 'ping') return;
    if (f.type === 'bye') {
      // The WebSocket form of the SSE "bye" event.
      this.o.onBye?.();
      this.fail();
      return;
    }
    this.o.onFrame(f);
  }

  /** A transport works: reset failures and stick to it for reconnects. */
  private opened() {
    this.failures = 0;
    this.preferred = this.transport;
    this.stopPolling();
    this.setState('open');
  }

  private armWatchdog() {
    const t = this.timers;
    if (this.staleTimer) t.clear(this.staleTimer);
    this.staleTimer = t.set(() => this.fail(), this.o.staleMs ?? 45000);
  }

  private fail() {
    if (this.stopped) return;
    this.closeES();
    this.failures++;
    const t = this.timers;
    const pollAfter = this.o.pollAfterFailures ?? (this.o.wsUrl ? 2 * (this.o.switchAfterFailures ?? 2) : 3);
    if (this.failures >= pollAfter && this.o.poll) this.startPolling();
    else this.setState('reconnecting');
    if (this.reconnectTimer) t.clear(this.reconnectTimer);
    this.reconnectTimer = t.set(() => this.connect(), backoffDelay(this.failures - 1, this.o.backoff, this.o.rand));
  }

  private startPolling() {
    if (this.pollTimer || !this.o.poll) return;
    this.setState('polling');
    const tick = async () => {
      if (this.stopped || this.isOpen()) {
        this.pollTimer = null;
        return;
      }
      try {
        const f = await this.o.poll!();
        if (!this.stopped && !this.isOpen()) this.o.onFrame(f);
      } catch {
        /* keep polling */
      }
      if (!this.stopped && !this.isOpen()) this.pollTimer = this.timers.set(tick, this.o.pollEveryMs ?? 3000);
      else this.pollTimer = null;
    };
    this.pollTimer = this.timers.set(tick, 0);
  }

  private isOpen(): boolean {
    return this.state === 'open';
  }

  private stopPolling() {
    if (this.pollTimer) this.timers.clear(this.pollTimer);
    this.pollTimer = null;
  }

  private closeES() {
    if (this.es) {
      this.es.onmessage = this.es.onerror = this.es.onopen = null;
      try {
        this.es.close();
      } catch {
        /* ignore */
      }
      this.es = null;
    }
  }

  get failureCount() {
    return this.failures;
  }

  stop() {
    this.stopped = true;
    const t = this.timers;
    for (const h of [this.reconnectTimer, this.staleTimer, this.pollTimer]) if (h) t.clear(h);
    this.reconnectTimer = this.staleTimer = this.pollTimer = null;
    this.closeES();
    this.setState('closed');
  }
}

export interface RealtimeInfo {
  websocket: boolean;
  prefer: 'sse' | 'websocket';
}

/**
 * Stream options for a stream path given what the server advertises in
 * /api/v1/info. Before the info has loaded, WebSocket is assumed available
 * as a fallback (a disabled server answers 404 and the stream stays on SSE).
 */
export function realtimeOptions(
  info: RealtimeInfo | undefined,
  path: string,
  loc: { protocol: string; host: string },
  hasWebSocket: boolean,
): { wsUrl?: string; prefer: Transport } {
  if (!hasWebSocket || (info && !info.websocket)) return { prefer: 'sse' };
  return { wsUrl: wsURL(path, loc), prefer: info?.prefer === 'websocket' ? 'ws' : 'sse' };
}
