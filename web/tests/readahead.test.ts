import { describe, expect, it } from 'vitest';
import { aheadPath, loadAhead, mergeAhead, nextOnPath, pathTotal, saveAhead, MAX_AHEAD_AGE_MS, MAX_AHEAD_BYTES, type AheadView } from '../src/lib/readahead';
import { END_SURVEY } from '../src/lib/branching';
import type { KV } from '../src/lib/storage';
import type { Answer, Slide } from '../src/lib/types';

function mem(): KV & { m: Map<string, string> } {
  const m = new Map<string, string>();
  return { m, getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k) };
}

const q = (id: string, extra: Partial<Slide> = {}): Slide =>
  ({ id, type: 'multiple_choice', title: 'Question ' + id, options: [{ id: 'x', label: 'X' }, { id: 'y', label: 'Y' }], round: 0, ...extra }) as Slide;

// a: x → d; d: y → end. The phone has a, b, c, d, e (the server's read-ahead).
const order = ['a', 'b', 'c', 'd', 'e', 'f', 'g'];
const window: AheadView = {
  deck: 'r1',
  order,
  path: order,
  branching: true,
  slides: [q('a', { branching: { rules: [{ option: 'x', goto: 'd' }] } }), q('b'), q('c'), q('d', { branching: { rules: [{ option: 'y', goto: END_SURVEY }] } }), q('e')],
};
const answers = (m: Record<string, string>) => (id: string): Answer | undefined => (m[id] ? { choices: [m[id]] } : undefined);

describe('self-paced read-ahead', () => {
  it('walks the path as far as the phone has the questions', () => {
    const p = aheadPath(window, answers({}));
    expect(p).toEqual({ path: ['a', 'b', 'c', 'd', 'e'], stop: 'f' });
    expect(nextOnPath(p, 'b')).toBe('c');
    expect(nextOnPath(p, 'e')).toBe('f');
    expect(nextOnPath(p, 'zz')).toBe(END_SURVEY);
  });

  it('follows skip logic offline within the window', () => {
    const jump = aheadPath(window, answers({ a: 'x' }));
    expect(jump).toEqual({ path: ['a', 'd', 'e'], stop: 'f' });
    const end = aheadPath(window, answers({ a: 'x', d: 'y' }));
    expect(end).toEqual({ path: ['a', 'd'], stop: null });
    expect(nextOnPath(end, 'd')).toBe(END_SURVEY);
    // Backward or unknown targets fall back to the next question.
    const odd = { ...window, slides: [q('a', { branching: { rules: [{ option: 'x', goto: 'a' }], otherwise: 'nope' } }), q('b')] };
    expect(aheadPath(odd, answers({ a: 'x' })).path).toEqual(['a', 'b']);
    expect(aheadPath(null, answers({}))).toEqual({ path: [], stop: null });
  });

  it('estimates the total from the server path past the stop', () => {
    expect(pathTotal(aheadPath(window, answers({})), order)).toBe(7);
    expect(pathTotal(aheadPath(window, answers({ a: 'x' })), ['a', 'd', 'e', 'f', 'g'])).toBe(5);
    expect(pathTotal(aheadPath(window, answers({ a: 'x' })), [])).toBe(4);
    expect(pathTotal(aheadPath(window, answers({ a: 'x', d: 'y' })), order)).toBe(2);
  });

  it('merges a fresh window into the one on the phone', () => {
    const fresh: AheadView = { ...window, deck: 'r2', slides: [q('a', { title: 'Edited', round: 1 }), q('f')] };
    const m = mergeAhead(window, fresh);
    expect(m.deck).toBe('r2');
    expect(m.slides.map((s) => s.id)).toEqual(['a', 'b', 'c', 'd', 'e', 'f']);
    expect(m.slides[0].title).toBe('Edited');
    // A question that left the order (deleted or hidden) is dropped.
    const gone = mergeAhead(window, { ...fresh, order: ['a', 'c', 'f'] });
    expect(gone.slides.map((s) => s.id)).toEqual(['a', 'c', 'f']);
    expect(mergeAhead(null, fresh)).toBe(fresh);
  });

  it('keeps the window on the phone for an offline reload', () => {
    const kv = mem();
    expect(saveAhead(kv, '123456', window, 1000)).toBe(true);
    expect(loadAhead(kv, '123456', 2000)).toEqual(window);
    expect(loadAhead(kv, '654321', 2000)).toBeNull();
    expect(loadAhead(kv, '123456', 1000 + MAX_AHEAD_AGE_MS + 1)).toBeNull();
    expect(kv.m.size).toBe(0);
    expect(saveAhead(kv, '', window)).toBe(false);
    expect(saveAhead(kv, '123456', { ...window, slides: [q('a', { body: 'x'.repeat(MAX_AHEAD_BYTES) })] })).toBe(false);
    expect(saveAhead(kv, '123456', null as unknown as AheadView)).toBe(false);
    kv.setItem('plenum:ahead:123456', '{"at":1,"view":{"order":"x"}}');
    expect(loadAhead(kv, '123456', 2)).toBeNull();
    kv.setItem('plenum:ahead:123456', 'not json');
    expect(loadAhead(kv, '123456', 2)).toBeNull();
    const broken: KV = { getItem: () => { throw new Error('denied'); }, setItem: () => { throw new Error('full'); }, removeItem: () => {} };
    expect(loadAhead(broken, '123456')).toBeNull();
    expect(saveAhead(broken, '123456', window)).toBe(false);
  });
});
