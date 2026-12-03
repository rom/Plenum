import { describe, expect, it } from 'vitest';
import { pickStorage, Store, type KV } from '../src/lib/storage';

const broken: KV = {
  getItem() {
    throw new Error('denied');
  },
  setItem() {
    throw new Error('quota');
  },
  removeItem() {
    throw new Error('denied');
  },
};

describe('storage', () => {
  it('falls back to memory when storage is unavailable', () => {
    const kv = pickStorage(() => broken);
    kv.setItem('a', '1');
    expect(kv.getItem('a')).toBe('1');
    kv.removeItem('a');
    expect(kv.getItem('a')).toBeNull();
    expect(pickStorage(undefined).getItem('x')).toBeNull();
    expect(pickStorage(() => undefined).getItem('x')).toBeNull();
  });
  it('uses a working storage', () => {
    const m = new Map<string, string>();
    const kv: KV = { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k) };
    expect(pickStorage(() => kv)).toBe(kv);
  });
  it('never throws even when the backend does', () => {
    const s = new Store(broken);
    s.set('x', 'y');
    s.remove('x');
    expect(s.get('x')).toBeNull();
    expect(s.getJSON('x', 5)).toBe(5);
  });
  it('round-trips JSON and tolerates corrupt values', () => {
    const s = new Store(pickStorage());
    s.setJSON('j', { a: 1 });
    expect(s.getJSON('j', {})).toEqual({ a: 1 });
    s.set('j', '{not json');
    expect(s.getJSON('j', 'fb')).toBe('fb');
    s.set('j', 'null');
    expect(s.getJSON('j', 'fb')).toBe('fb');
    const cyc: Record<string, unknown> = {};
    cyc.self = cyc;
    s.setJSON('c', cyc); // must not throw
    expect(s.get('c')).toBeNull();
  });
  it('tracks tokens and answered slides per code', () => {
    const s = new Store(pickStorage());
    expect(s.token('123456')).toBeNull();
    s.setToken('123456', 'tok');
    expect(s.token('123456')).toBe('tok');
    s.clearToken('123456');
    expect(s.token('123456')).toBeNull();
    s.markAnswered('123456', 's1', 0);
    s.markAnswered('123456', 's1', 2);
    expect(s.answered('123456')).toEqual({ s1: 2 });
    s.set('answered:999', '[1,2]');
    expect(s.answered('999')).toEqual({});
  });
  it('remembers answers confirmed as saved, per round, separately', () => {
    const s = new Store(pickStorage());
    expect(s.savedAnswers('123456')).toEqual({});
    s.markSaved('123456', 's1', 1);
    s.markAnswered('123456', 's2', 0);
    expect(s.savedAnswers('123456')).toEqual({ s1: 1 });
    s.set('saved:999', 'null');
    expect(s.savedAnswers('999')).toEqual({});
    s.set('saved:998', '[1]');
    s.markSaved('998', 's1', 0);
    expect(s.savedAnswers('998')).toEqual({ s1: 0 });
    for (let i = 0; i < 400; i++) s.markSaved('c', 's' + i, 0);
    expect(Object.keys(s.savedAnswers('c')).length).toBeLessThanOrEqual(301);
  });
  it('bounds the answered map (size/resource)', () => {
    const s = new Store(pickStorage());
    for (let i = 0; i < 400; i++) s.markAnswered('c', 's' + i, 0);
    expect(Object.keys(s.answered('c')).length).toBeLessThanOrEqual(301);
  });
});
