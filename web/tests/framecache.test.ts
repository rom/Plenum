import { describe, expect, it } from 'vitest';
import { loadFrame, saveFrame, MAX_FRAME_AGE_MS, MAX_FRAME_BYTES } from '../src/lib/framecache';
import type { KV } from '../src/lib/storage';

function mem(): KV & { m: Map<string, string> } {
  const m = new Map<string, string>();
  return { m, getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k) };
}

const frame = { type: 'state', code: '123456', title: 'Deck', slide: { id: 'a', title: 'Q?' } };

describe('frame cache', () => {
  it('round-trips a frame per code', () => {
    const kv = mem();
    expect(saveFrame(kv, '123456', frame, 1000)).toBe(true);
    expect(loadFrame(kv, '123456', 2000)).toEqual(frame);
    expect(loadFrame(kv, '654321', 2000)).toBeNull();
  });
  it('refuses frames of other codes, types or too large', () => {
    const kv = mem();
    expect(saveFrame(kv, '123456', { ...frame, code: '999999' })).toBe(false);
    expect(saveFrame(kv, '123456', { ...frame, type: 'presenter' })).toBe(false);
    expect(saveFrame(kv, '', frame)).toBe(false);
    expect(saveFrame(kv, '123456', { ...frame, big: 'x'.repeat(MAX_FRAME_BYTES) } as typeof frame)).toBe(false);
    expect(saveFrame(kv, '123456', null as unknown as typeof frame)).toBe(false);
    expect(kv.m.size).toBe(0);
  });
  it('expires old frames and drops malformed ones', () => {
    const kv = mem();
    saveFrame(kv, '123456', frame, 0);
    expect(loadFrame(kv, '123456', MAX_FRAME_AGE_MS)).toEqual(frame);
    expect(loadFrame(kv, '123456', MAX_FRAME_AGE_MS + 1)).toBeNull();
    expect(kv.m.size).toBe(0);
    for (const raw of ['nope', '{}', '{"at":"x","frame":{}}', JSON.stringify({ at: 5, frame: { type: 'state', code: 'other' } }), JSON.stringify({ at: 10_000, frame })]) {
      kv.m.set('plenum:frame:123456', raw);
      expect(loadFrame(kv, '123456', 5000)).toBeNull();
      expect(kv.m.has('plenum:frame:123456')).toBe(false);
    }
  });
  it('survives storage that throws', () => {
    const bad: KV = {
      getItem: () => {
        throw new Error('denied');
      },
      setItem: () => {
        throw new Error('quota');
      },
      removeItem: () => {
        throw new Error('denied');
      },
    };
    expect(saveFrame(bad, '123456', frame)).toBe(false);
    expect(loadFrame(bad, '123456')).toBeNull();
    const half = { ...mem(), removeItem: bad.removeItem };
    half.setItem('plenum:frame:123456', 'junk');
    expect(loadFrame(half, '123456')).toBeNull();
  });
});
