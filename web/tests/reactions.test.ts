import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { Bubbles, DEFAULT_REACTIONS as DEFAULT_REACTIONS_SYNC, MAX_ON_SCREEN, MAX_PER_BURST, REACTION_EMOJI } from '../src/lib/reactions';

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

describe('reaction sets', () => {
  it('maps keys of the first version and emoji references to emoji ids', async () => {
    const { reactionKey, reactionChar } = await import('../src/lib/reactions');
    expect(reactionKey('clap')).toBe('1f44f');
    expect(reactionKey(' LOVE ')).toBe('2764-fe0f');
    expect(reactionKey('emoji:1f389')).toBe('1f389');
    expect(reactionKey('1f389')).toBe('1f389');
    for (const bad of ['', null, undefined, 'boom', 'emoji:zz', '1f389-zz']) expect(reactionKey(bad)).toBe('');
    expect(reactionChar('1f389')).toBe('🎉');
    expect(reactionChar('clap')).toBe('👏');
    expect(reactionChar('nope')).toBe('');
  });

  it('the bubbles accept emoji ids', () => {
    const p = new Bubbles();
    p.add({ '1f389': 2, '1f44f': 1 });
    expect(p.list.map((b) => b.e).sort()).toEqual(['🎉', '🎉', '👏'].sort());
  });

  it('chooses the set of a slide like the server', async () => {
    const { reactionSetFor, DEFAULT_REACTIONS } = await import('../src/lib/reactions');
    expect(reactionSetFor({ reactions: false })).toEqual([]);
    expect(reactionSetFor({ reactions: true })).toEqual(DEFAULT_REACTIONS);
    expect(reactionSetFor({ reactions: true, reaction_set: ['1f389'] }, {})).toEqual(['1f389']);
    expect(reactionSetFor({ reactions: true, reaction_set: ['1f389'] }, { reaction_mode: 'custom', reaction_set: ['1f525'] })).toEqual(['1f525']);
    expect(reactionSetFor({ reactions: true, reaction_set: ['1f389'] }, { reaction_mode: 'custom' })).toEqual(['1f389']);
    expect(reactionSetFor({ reactions: true }, { reaction_mode: 'off' })).toEqual([]);
  });

  it('adds, moves and caps a set', async () => {
    const { addReaction, moveReaction, MAX_REACTIONS } = await import('../src/lib/reactions');
    let s = addReaction([], 'emoji:1f389');
    s = addReaction(s, 'clap');
    expect(s).toEqual(['1f389', '1f44f']);
    expect(addReaction(s, '1f389')).toEqual(s);
    expect(addReaction(s, 'nope')).toEqual(s);
    expect(moveReaction(s, 1, -1)).toEqual(['1f44f', '1f389']);
    expect(moveReaction(s, 0, -1)).toEqual(s);
    expect(moveReaction(s, 1, 1)).toEqual(s);
    const full = ['1f600', '1f603', '1f604', '1f601', '1f606', '1f605', '1f923', '1f602'];
    expect(full).toHaveLength(MAX_REACTIONS);
    expect(addReaction(full, '1f389')).toEqual(full);
  });

  it('lists running totals in the order of the set, then the rest by count', async () => {
    const { totalsList, totalOf } = await import('../src/lib/reactions');
    expect(totalsList(['1f44f'], undefined)).toEqual([]);
    const list = totalsList(['1f44f', '1f389'], { '1f389': 2, '1f525': 1, '1f44f': 5, clap: 1, '1f680': 4, '1f44d': 0, zz: 3 });
    expect(list).toEqual([['1f44f', 6], ['1f389', 2], ['1f680', 4], ['1f525', 1]]);
    expect(totalOf(list)).toBe(13);
  });

  it('names reactions: standard ones by their own text, others by the library', async () => {
    const { reactionName, needsLibrary, DEFAULT_REACTIONS } = await import('../src/lib/reactions');
    const t = (k: string) => `[${k}]`;
    expect(reactionName('1f44f', t)).toBe('[reaction.clap]');
    expect(reactionName('clap', t)).toBe('[reaction.clap]');
    expect(reactionName('1f389', t)).toBe('[reaction.emoji]');
    expect(reactionName('1f389', t, (id) => (id === '1f389' ? 'Party popper' : undefined))).toBe('Party popper');
    expect(needsLibrary(DEFAULT_REACTIONS)).toBe(false);
    expect(needsLibrary(undefined)).toBe(false);
    expect(needsLibrary(['1f44f', '1f389'])).toBe(true);
  });

  it('announces new reactions at most once per gap', async () => {
    const { shouldAnnounce } = await import('../src/lib/reactions');
    expect(shouldAnnounce(0, 0, 0, 100000)).toBe(false);
    expect(shouldAnnounce(0, 3, 0, 100000)).toBe(true);
    expect(shouldAnnounce(3, 5, 90000, 100000)).toBe(false);
    expect(shouldAnnounce(3, 5, 60000, 100000, 30000)).toBe(true);
  });

  it('the standard set matches the server', () => {
    const src = readFileSync(new URL('../../internal/model/reactions.go', import.meta.url), 'utf8');
    const m = src.match(/DefaultReactions = \[\]string\{([^}]*)\}/);
    expect(m).not.toBeNull();
    expect(JSON.parse('[' + m![1] + ']')).toEqual(DEFAULT_REACTIONS_SYNC);
  });
});
