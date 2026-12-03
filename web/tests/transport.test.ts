import { describe, expect, it, vi } from 'vitest';
import { LiveStream, pickTransport, realtimeOptions, wsAsES, wsURL, type ESLike, type WSLike } from '../src/lib/sse';

class Fake implements ESLike {
  static all: Fake[] = [];
  onmessage: ((ev: { data: string }) => void) | null = null;
  onerror: ((ev: unknown) => void) | null = null;
  onopen: ((ev: unknown) => void) | null = null;
  closed = false;
  constructor(public kind: 'sse' | 'ws', public url: string) {
    Fake.all.push(this);
  }
  close() {
    this.closed = true;
  }
}

function setup(extra: Record<string, unknown> = {}) {
  Fake.all = [];
  const frames: unknown[] = [];
  const states: string[] = [];
  const s = new LiveStream<{ type?: string; n?: number }>({
    url: '/s',
    wsUrl: 'ws://h/w',
    open: (u: string) => new Fake('sse', u),
    openWS: (u: string) => new Fake('ws', u),
    onFrame: (f: unknown) => frames.push(f),
    onState: (x: string) => states.push(x),
    rand: () => 1,
    backoff: { base: 100, max: 1000 },
    ...extra,
  } as never);
  return { s, frames, states };
}

const last = () => Fake.all[Fake.all.length - 1];

describe('pickTransport', () => {
  it('uses SSE only when there is no WebSocket URL', () => {
    for (const f of [0, 1, 2, 5, 100]) expect(pickTransport(f, 'ws', false)).toBe('sse');
  });
  it('starts with the preferred transport and alternates every switchAfter failures', () => {
    expect([0, 1, 2, 3, 4, 5].map((f) => pickTransport(f, 'sse', true))).toEqual(['sse', 'sse', 'ws', 'ws', 'sse', 'sse']);
    expect([0, 1, 2, 3].map((f) => pickTransport(f, 'ws', true, 1))).toEqual(['ws', 'sse', 'ws', 'sse']);
  });
  it('tolerates odd inputs', () => {
    expect(pickTransport(-3, 'sse', true)).toBe('sse');
    expect(pickTransport(1, 'sse', true, 0)).toBe('ws');
  });
});

describe('wsURL', () => {
  it('maps the page protocol', () => {
    expect(wsURL('/api/x?t=1', { protocol: 'https:', host: 'a.example:8443' })).toBe('wss://a.example:8443/api/x?t=1');
    expect(wsURL('/api/x', { protocol: 'http:', host: 'localhost' })).toBe('ws://localhost/api/x');
  });
});

describe('wsAsES', () => {
  it('forwards open, text messages and reports close as an error', () => {
    const ws: WSLike & { closed?: boolean } = { onmessage: null, onerror: null, onopen: null, onclose: null, close() { this.closed = true; } };
    const es = wsAsES(ws);
    const got: string[] = [];
    es.onopen = () => got.push('open');
    es.onmessage = (ev) => got.push(ev.data);
    es.onerror = () => got.push('error');
    ws.onopen!({});
    ws.onmessage!({ data: '{"a":1}' });
    ws.onmessage!({ data: new ArrayBuffer(2) }); // binary frames are ignored
    ws.onerror!({});
    ws.onclose!({});
    expect(got).toEqual(['open', '{"a":1}', 'error', 'error']);
    es.close();
    expect(ws.closed).toBe(true);
    expect(ws.onmessage).toBeNull();
  });
  it('is safe without listeners', () => {
    const ws: WSLike = { onmessage: null, onerror: null, onopen: null, onclose: null, close() {} };
    wsAsES(ws);
    expect(() => {
      ws.onopen!({});
      ws.onmessage!({ data: 'x' });
      ws.onerror!({});
      ws.onclose!({});
    }).not.toThrow();
  });
});

describe('LiveStream transport fallback', () => {
  it('tries SSE first, falls back to WebSocket, then polls as a last resort', async () => {
    vi.useFakeTimers();
    const poll = vi.fn(async () => ({ type: 'state', n: 9 }));
    const { s, frames, states } = setup({ poll, pollEveryMs: 1000 });
    s.start();
    expect(last().kind).toBe('sse');
    last().onerror?.({});
    vi.advanceTimersByTime(1000);
    expect(last().kind).toBe('sse');
    last().onerror?.({});
    vi.advanceTimersByTime(1000);
    expect(last().kind).toBe('ws');
    expect(last().url).toBe('ws://h/w');
    expect(s.transport).toBe('ws');
    last().onerror?.({});
    vi.advanceTimersByTime(1000);
    expect(last().kind).toBe('ws');
    last().onerror?.({}); // 4 failures: both transports failed twice
    expect(states).toContain('polling');
    await vi.advanceTimersByTimeAsync(0);
    expect(frames).toEqual([{ type: 'state', n: 9 }]);
    s.stop();
    vi.useRealTimers();
  });

  it('sticks to the transport that worked', () => {
    vi.useFakeTimers();
    const { s, frames } = setup();
    s.start();
    last().onerror?.({});
    vi.advanceTimersByTime(1000);
    last().onerror?.({});
    vi.advanceTimersByTime(1000);
    const ws = last();
    expect(ws.kind).toBe('ws');
    ws.onmessage?.({ data: '{"type":"state","n":1}' });
    expect(frames).toEqual([{ type: 'state', n: 1 }]);
    expect(s.state).toBe('open');
    // A later drop reconnects over WebSocket, not SSE.
    ws.onerror?.({});
    vi.advanceTimersByTime(1000);
    expect(last().kind).toBe('ws');
    expect(ws.closed).toBe(true);
    s.stop();
    vi.useRealTimers();
  });

  it('honours a server preference for WebSocket', () => {
    vi.useFakeTimers();
    const { s } = setup({ prefer: 'ws' });
    s.start();
    expect(last().kind).toBe('ws');
    last().onopen?.({});
    expect(s.state).toBe('open');
    s.stop();
    vi.useRealTimers();
  });

  it('ignores a WebSocket preference without a WebSocket URL', () => {
    vi.useFakeTimers();
    const { s } = setup({ prefer: 'ws', wsUrl: undefined });
    s.start();
    expect(last().kind).toBe('sse');
    s.stop();
    vi.useRealTimers();
  });

  it('treats a bye frame as the end of the stream', () => {
    vi.useFakeTimers();
    const onBye = vi.fn();
    const { s, frames } = setup({ prefer: 'ws', onBye });
    s.start();
    const ws = last();
    ws.onmessage?.({ data: '{"type":"bye"}' });
    expect(onBye).toHaveBeenCalledOnce();
    expect(frames).toEqual([]);
    expect(ws.closed).toBe(true);
    expect(s.failureCount).toBe(1);
    s.stop();
    vi.useRealTimers();
  });

  it('falls back when opening a WebSocket throws', () => {
    vi.useFakeTimers();
    const { s } = setup({
      prefer: 'ws',
      openWS: () => {
        throw new Error('blocked');
      },
      switchAfterFailures: 1,
    });
    s.start();
    expect(s.failureCount).toBe(1);
    vi.advanceTimersByTime(1000);
    expect(last().kind).toBe('sse');
    s.stop();
    vi.useRealTimers();
  });
});

describe('realtimeOptions', () => {
  const loc = { protocol: 'https:', host: 'p.example' };
  it('follows the server advertisement', () => {
    expect(realtimeOptions({ websocket: true, prefer: 'websocket' }, '/w', loc, true)).toEqual({ wsUrl: 'wss://p.example/w', prefer: 'ws' });
    expect(realtimeOptions({ websocket: true, prefer: 'sse' }, '/w', loc, true)).toEqual({ wsUrl: 'wss://p.example/w', prefer: 'sse' });
    expect(realtimeOptions({ websocket: false, prefer: 'sse' }, '/w', loc, true)).toEqual({ prefer: 'sse' });
  });
  it('assumes a WebSocket fallback before info loads, never without browser support', () => {
    expect(realtimeOptions(undefined, '/w', loc, true)).toEqual({ wsUrl: 'wss://p.example/w', prefer: 'sse' });
    expect(realtimeOptions({ websocket: true, prefer: 'websocket' }, '/w', loc, false)).toEqual({ prefer: 'sse' });
  });
});
