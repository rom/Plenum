import { describe, expect, it, vi } from 'vitest';
import { LiveStream, type ESLike } from '../src/lib/sse';

class FakeES implements ESLike {
  static all: FakeES[] = [];
  onmessage: ((ev: { data: string }) => void) | null = null;
  onerror: ((ev: unknown) => void) | null = null;
  onopen: ((ev: unknown) => void) | null = null;
  closed = false;
  listeners: Record<string, (ev: { data: string }) => void> = {};
  constructor(public url: string) {
    FakeES.all.push(this);
  }
  addEventListener(type: string, fn: (ev: { data: string }) => void) {
    this.listeners[type] = fn;
  }
  close() {
    this.closed = true;
  }
}

function setup(extra: Partial<ConstructorParameters<typeof LiveStream>[0]> = {}) {
  FakeES.all = [];
  const frames: unknown[] = [];
  const states: string[] = [];
  const s = new LiveStream<{ type?: string; n?: number }>({
    url: '/s',
    open: (u: string) => new FakeES(u),
    onFrame: (f: unknown) => frames.push(f),
    onState: (x: string) => states.push(x),
    rand: () => 1,
    backoff: { base: 100, max: 1000 },
    ...extra,
  } as never);
  return { s, frames, states };
}

describe('LiveStream', () => {
  it('delivers frames, ignores pings and malformed data', () => {
    vi.useFakeTimers();
    const { s, frames, states } = setup();
    s.start();
    const es = FakeES.all[0];
    es.onopen?.({});
    es.onmessage?.({ data: '{"type":"state","n":1}' });
    es.onmessage?.({ data: '{"type":"ping"}' });
    es.onmessage?.({ data: 'not json' });
    es.onmessage?.({ data: '42' });
    es.onmessage?.({ data: 'null' });
    expect(frames).toEqual([{ type: 'state', n: 1 }]);
    expect(states).toEqual(['open']);
    expect(s.lastFrameAt).toBeGreaterThan(0);
    s.stop();
    expect(es.closed).toBe(true);
    expect(s.state).toBe('closed');
    vi.useRealTimers();
  });

  it('reconnects with backoff after errors and resets on success', () => {
    vi.useFakeTimers();
    const { s, states } = setup();
    s.start();
    FakeES.all[0].onerror?.({});
    expect(states).toContain('reconnecting');
    expect(s.failureCount).toBe(1);
    vi.advanceTimersByTime(100);
    expect(FakeES.all).toHaveLength(2);
    FakeES.all[1].onmessage?.({ data: '{"type":"state"}' });
    expect(s.failureCount).toBe(0);
    expect(s.state).toBe('open');
    s.stop();
    vi.useRealTimers();
  });

  it('falls back to polling after repeated failures, then recovers', async () => {
    vi.useFakeTimers();
    let polls = 0;
    const { s, frames, states } = setup({ poll: async () => ({ type: 'state', n: ++polls }), pollAfterFailures: 2, pollEveryMs: 1000 } as never);
    s.start();
    FakeES.all[0].onerror?.({});
    vi.advanceTimersByTime(100);
    FakeES.all[1].onerror?.({});
    expect(states).toContain('polling');
    await vi.advanceTimersByTimeAsync(0);
    expect(frames.length).toBe(1);
    await vi.advanceTimersByTimeAsync(1000);
    expect(frames.length).toBeGreaterThanOrEqual(2);
    // stream comes back
    await vi.advanceTimersByTimeAsync(1000);
    const last = FakeES.all[FakeES.all.length - 1];
    last.onopen?.({});
    expect(s.state).toBe('open');
    const before = polls;
    await vi.advanceTimersByTimeAsync(5000);
    expect(polls).toBe(before);
    s.stop();
    vi.useRealTimers();
  });

  it('keeps polling when the poll itself fails', async () => {
    vi.useFakeTimers();
    let polls = 0;
    const { s } = setup({ poll: async () => { polls++; throw new Error('down'); }, pollAfterFailures: 1, pollEveryMs: 500 } as never);
    s.start();
    FakeES.all[0].onerror?.({});
    await vi.advanceTimersByTimeAsync(1100);
    expect(polls).toBeGreaterThanOrEqual(2);
    s.stop();
    const n = polls;
    await vi.advanceTimersByTimeAsync(5000);
    expect(polls).toBe(n);
    vi.useRealTimers();
  });

  it('reconnects when the stream goes silent (watchdog)', () => {
    vi.useFakeTimers();
    const { s } = setup({ staleMs: 3000 } as never);
    s.start();
    FakeES.all[0].onopen?.({});
    vi.advanceTimersByTime(3000);
    expect(FakeES.all[0].closed).toBe(true);
    vi.advanceTimersByTime(200);
    expect(FakeES.all.length).toBe(2);
    s.stop();
    vi.useRealTimers();
  });

  it('handles the bye event and constructor failures', () => {
    vi.useFakeTimers();
    const onBye = vi.fn();
    const { s } = setup({ onBye } as never);
    s.start();
    FakeES.all[0].listeners.bye({ data: '{}' });
    expect(onBye).toHaveBeenCalled();
    s.stop();
    let n = 0;
    const s2 = new LiveStream({ url: '/x', open: () => { n++; throw new Error('no ES'); }, onFrame: () => {}, rand: () => 1, backoff: { base: 10, max: 10 } });
    s2.start();
    vi.advanceTimersByTime(20);
    expect(n).toBeGreaterThanOrEqual(2);
    s2.stop();
    // events after stop are ignored
    s2.handle('{"type":"x"}');
    vi.useRealTimers();
  });

  it('uses default timers and EventSource when not injected', () => {
    const created: string[] = [];
    class G {
      onmessage = null;
      onerror = null;
      onopen = null;
      constructor(u: string) {
        created.push(u);
      }
      close() {}
    }
    (globalThis as unknown as { EventSource: unknown }).EventSource = G;
    const s = new LiveStream({ url: '/default', onFrame: () => {} }).start();
    expect(created).toEqual(['/default']);
    s.stop();
  });

  it('tolerates a close() that throws', () => {
    const s = new LiveStream({ url: '/x', open: () => ({ onmessage: null, onerror: null, onopen: null, close() { throw new Error('x'); } }), onFrame: () => {} }).start();
    expect(() => s.stop()).not.toThrow();
  });
});
