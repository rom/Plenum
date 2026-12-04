import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { Bubbles, MAX_ON_SCREEN, MAX_PER_BURST, REACTION_EMOJI } from '../src/lib/reactions';

describe('reaction bubbles', () => {
  it('starts one burst per frame and never repeats it for the same counts', () => {
    const p = new Bubbles();
    const counts = { like: 3 };
    expect(p.add(counts)).toHaveLength(3);
    // The component re-running with the same frame (for example after
    // removing finished bubbles) must not add the burst again.
    for (const b of [...p.list]) p.remove(b.id);
    expect(p.list).toHaveLength(0);
    expect(p.add(counts)).toHaveLength(0);
    expect(p.add(undefined)).toHaveLength(0);
  });

  it('adds a new burst for each new frame', () => {
    const p = new Bubbles();
    p.add({ clap: 2 });
    p.add({ clap: 2 });
    expect(p.list).toHaveLength(4);
    expect(new Set(p.list.map((b) => b.id)).size).toBe(4);
  });

  it('caps a burst across kinds and shares it in proportion', () => {
    const p = new Bubbles();
    p.add({ like: 100, love: 100, laugh: 100, wow: 100, clap: 100 });
    expect(p.list.length).toBeLessThanOrEqual(MAX_PER_BURST);
    for (const e of Object.values(REACTION_EMOJI)) expect(p.list.some((b) => b.e === e)).toBe(true);
    const q = new Bubbles();
    q.add({ like: 30, wow: 1 });
    expect(q.list.filter((b) => b.e === REACTION_EMOJI.wow)).toHaveLength(1);
    expect(q.list.filter((b) => b.e === REACTION_EMOJI.like).length).toBeGreaterThan(5);
  });

  it('keeps at most MAX_ON_SCREEN bubbles, dropping the oldest', () => {
    const p = new Bubbles();
    for (let i = 0; i < 10; i++) p.add({ like: 12 });
    expect(p.list).toHaveLength(MAX_ON_SCREEN);
    expect(p.list[p.list.length - 1].id).toBe(120);
  });

  it('ignores unknown kinds and nonsense counts', () => {
    const p = new Bubbles();
    expect(p.add({ boom: 5, like: -1, love: Number.NaN, wow: 0 } as Record<string, number>)).toHaveLength(0);
  });

  it('staggers the start of a burst and keeps bubbles on the right side', () => {
    const p = new Bubbles();
    p.add({ like: 12 });
    const delays = p.list.map((b) => b.delay);
    expect(delays[0]).toBe(0);
    expect(new Set(delays).size).toBeGreaterThan(5);
    for (const b of p.list) {
      expect(b.x).toBeGreaterThanOrEqual(62);
      expect(b.x).toBeLessThan(96);
    }
  });

  it('removeAll leaves other bubbles alone', () => {
    const p = new Bubbles();
    p.add({ like: 2 });
    const first = new Set(p.list.map((b) => b.id));
    p.add({ love: 2 });
    p.removeAll(first);
    expect(p.list.map((b) => b.e)).toEqual([REACTION_EMOJI.love, REACTION_EMOJI.love]);
  });

  it('the component only reacts to the counts, not to its own bubble list', () => {
    // Regression: the effect used to read the bubble list it writes, so every
    // removal re-ran it and re-added the last burst, looping forever.
    const src = readFileSync(new URL('../src/components/Reactions.svelte', import.meta.url), 'utf8');
    const effect = src.slice(src.indexOf('$effect('), src.indexOf('onDestroy('));
    expect(effect).toContain('untrack(');
    expect(effect.slice(0, effect.indexOf('untrack('))).not.toContain('bubbles');
  });
});
