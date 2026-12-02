// Live stream with automatic reconnect and a polling fallback for networks
// (conference wifi, strict proxies) that break Server-Sent Events.

export type ConnState = 'connecting' | 'live' | 'reconnecting' | 'polling' | 'offline';

export interface StreamOpts<T> {
  url: string;            // SSE endpoint
  pollUrl?: string;       // JSON endpoint returning the same snapshot
  onSnapshot: (s: T) => void;
  onState?: (s: ConnState) => void;
  onGone?: () => void;    // 404/410: session ended or not found
}

export function openStream<T>(o: StreamOpts<T>): () => void {
  let es: EventSource | null = null;
  let closed = false;
  let failures = 0;
  let pollTimer: number | undefined;
  let retryTimer: number | undefined;
  let lastVersion = -1;

  const deliver = (raw: string) => {
    try {
      const s = JSON.parse(raw);
      lastVersion = s.version ?? lastVersion;
      o.onSnapshot(s);
    } catch {
      /* ignore malformed frames */
    }
  };

  const poll = async () => {
    if (closed || !o.pollUrl) return;
    try {
      const res = await fetch(o.pollUrl, { credentials: 'same-origin', headers: { Accept: 'application/json' } });
      if (res.status === 404 || res.status === 410) {
        o.onGone?.();
        return;
      }
      if (res.ok) {
        deliver(await res.text());
        o.onState?.('polling');
      } else o.onState?.('offline');
    } catch {
      o.onState?.('offline');
    }
    pollTimer = window.setTimeout(poll, document.hidden ? 8000 : 2500);
  };

  const connect = () => {
    if (closed) return;
    o.onState?.(failures === 0 ? 'connecting' : 'reconnecting');
    es = new EventSource(o.url, { withCredentials: true });
    es.addEventListener('snapshot', (e) => {
      failures = 0;
      o.onState?.('live');
      deliver((e as MessageEvent).data);
    });
    es.onerror = () => {
      es?.close();
      es = null;
      failures++;
      if (closed) return;
      // After repeated failures, probe once: maybe the session is gone.
      if (failures >= 3 && o.pollUrl) {
        o.onState?.('polling');
        poll();
        // Keep trying SSE in the background every 30 s.
        retryTimer = window.setTimeout(() => {
          window.clearTimeout(pollTimer);
          failures = 1;
          connect();
        }, 30000);
        return;
      }
      o.onState?.('reconnecting');
      const delay = Math.min(10000, 500 * 2 ** failures) * (0.6 + Math.random() * 0.8);
      retryTimer = window.setTimeout(connect, delay);
    };
  };

  const onOnline = () => {
    if (!es && !closed) {
      window.clearTimeout(retryTimer);
      failures = Math.min(failures, 1);
      connect();
    }
  };
  window.addEventListener('online', onOnline);
  connect();

  return () => {
    closed = true;
    es?.close();
    window.clearTimeout(pollTimer);
    window.clearTimeout(retryTimer);
    window.removeEventListener('online', onOnline);
  };
}
