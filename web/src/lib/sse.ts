// Realtime stream client. Wraps EventSource with:
//  - exponential backoff + jitter on errors (instead of the browser's fixed retry),
//  - a watchdog: if nothing (not even a ping) arrives for `staleMs`, reconnect,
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

export interface StreamOptions<T> {
  url: string;
  open?: (url: string) => ESLike;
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

  constructor(private o: StreamOptions<T>) {}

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
    const open = this.o.open ?? ((u: string) => new EventSource(u) as unknown as ESLike);
    let es: ESLike;
    try {
      es = open(this.o.url);
    } catch {
      this.fail();
      return;
    }
    this.es = es;
    es.onopen = () => {
      this.failures = 0;
      this.stopPolling();
      this.setState('open');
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
    if (this.state !== 'open') {
      this.failures = 0;
      this.stopPolling();
      this.setState('open');
    }
    if (f.type === 'ping') return;
    this.o.onFrame(f);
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
    if (this.failures >= (this.o.pollAfterFailures ?? 3) && this.o.poll) this.startPolling();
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
