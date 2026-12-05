import { describe, expect, it, vi } from 'vitest';
import { ApiError, type Api } from '../src/lib/api';
import {
  MAX_DEPTH,
  canFollow,
  followAllowed,
  followLink,
  followPath,
  goBack,
  isBroken,
  linkLabel,
  linkRefs,
  popStack,
  problemKey,
  pushStack,
  refKey,
  resolveLinks,
  targetText,
  type LinkFrame,
  type LinkInfo,
  type SlideLink,
} from '../src/lib/links';

const info = (status: LinkInfo['status'], extra: Partial<LinkInfo> = {}): LinkInfo => ({ presentation: 'p2', status, slide_index: -1, ...extra });
const tr = (k: string, p?: Record<string, string | number>) => k + (p ? ' ' + JSON.stringify(p) : '');

describe('link targets', () => {
  it('collects every distinct target once', () => {
    const slides = [
      { links: [{ id: 'a', presentation: 'p2', slide: 's1' }, { id: 'b', presentation: 'p2' }] },
      {},
      { links: [{ id: 'c', presentation: 'p2', slide: 's1' }, { id: 'd', presentation: 'p3', slide: '' }] },
    ];
    expect(linkRefs(slides)).toEqual([{ presentation: 'p2', slide: 's1' }, { presentation: 'p2' }, { presentation: 'p3' }]);
    expect(refKey({ presentation: 'p2' })).toBe('p2/');
  });
  it('resolves through one request and keys the answers', async () => {
    const api = { post: vi.fn(async () => ({ links: [info('ok', { slide: 's1', title: 'Deep' }), info('unavailable', { presentation: 'p3' })] })) } as unknown as Api;
    const m = await resolveLinks(api, [{ presentation: 'p2', slide: 's1' }, { presentation: 'p3' }]);
    expect(api.post).toHaveBeenCalledWith('/api/v1/links/resolve', { refs: [{ presentation: 'p2', slide: 's1' }, { presentation: 'p3' }] });
    expect(m.get('p2/s1')?.title).toBe('Deep');
    expect(m.get('p3/')?.status).toBe('unavailable');
    const none = { post: vi.fn() } as unknown as Api;
    expect((await resolveLinks(none, [])).size).toBe(0);
    expect(none.post).not.toHaveBeenCalled();
  });
  it('tells usable, read-only and broken links apart', () => {
    expect(canFollow(info('ok'))).toBe(true);
    expect(canFollow(info('read_only'))).toBe(false);
    expect(canFollow(undefined)).toBe(false);
    expect(isBroken(info('read_only'))).toBe(false);
    for (const s of ['archived', 'slide_missing', 'unavailable'] as const) expect(isBroken(info(s))).toBe(true);
    expect(isBroken(undefined)).toBe(false);
    expect(problemKey(info('ok'))).toBe('');
    expect(problemKey(undefined)).toBe('');
    expect(problemKey(info('slide_missing'))).toBe('links.status.slide_missing');
  });
  it('labels a link by its text, the current title or the remembered one', () => {
    const l: SlideLink = { id: 'a', presentation: 'p2', title: 'Old name' };
    expect(linkLabel({ ...l, label: ' Go deeper ' }, info('ok', { title: 'New' }))).toBe('Go deeper');
    expect(linkLabel(l, info('ok', { title: 'New name' }))).toBe('New name');
    expect(linkLabel(l, info('unavailable'))).toBe('Old name');
    expect(linkLabel({ id: 'x', presentation: 'p' })).toBe('');
  });
  it('describes where a link goes', () => {
    const l: SlideLink = { id: 'a', presentation: 'p2', slide: 's1', title: 'Deep', slide_title: 'Old slide' };
    expect(targetText({ ...l, slide: '' }, info('ok', { title: 'Deep dive' }), tr)).toBe('links.toStart {"title":"Deep dive"}');
    expect(targetText(l, info('ok', { title: 'Deep dive', slide_title: 'Which part?', slide_index: 2 }), tr)).toBe('links.toSlide {"title":"Deep dive","n":3,"slide":"Which part?"}');
    expect(targetText(l, info('slide_missing', { title: 'Deep dive' }), tr)).toBe('links.toSlideNoIndex {"title":"Deep dive","slide":"Old slide"}');
    expect(targetText({ id: 'b', presentation: 'p9', slide: 'x' }, undefined, tr)).toBe('links.toSlideNoIndex {"title":"links.unknown","slide":"?"}');
  });
});

describe('the way back', () => {
  it('pushes and pops like a call stack, bounded', () => {
    let st: LinkFrame[] = [];
    for (let i = 0; i < MAX_DEPTH + 3; i++) st = pushStack(st, { id: 'p' + i, slide: 's', title: 'T' + i }, 'link');
    expect(st).toHaveLength(MAX_DEPTH);
    expect(st[0].id).toBe('p3');
    const p = popStack(st)!;
    expect(p.to.id).toBe('p' + (MAX_DEPTH + 2));
    expect(p.rest).toHaveLength(MAX_DEPTH - 1);
    expect(popStack([])).toBeNull();
    expect(popStack(undefined)).toBeNull();
    expect(pushStack(undefined, { id: 'a', title: 'A' }, 'chain')).toEqual([{ id: 'a', slide: undefined, title: 'A', via: 'chain' }]);
  });
  it('follows a link: enter the target first, then hand over', async () => {
    const calls: [string, unknown][] = [];
    const api = { post: vi.fn(async (p: string, b: unknown) => { calls.push([p, b]); return p.endsWith('/enter') ? { slide_found: false } : {}; }) } as unknown as Api;
    const r = await followLink(api, { from: { id: 'a', slide: 'a1', title: 'Intro' }, stack: [{ id: 'z', title: 'Z', via: 'link' }], to: 'b', slide: 'b2', via: 'link' });
    expect(r.slideFound).toBe(false);
    expect(calls).toEqual([
      ['/api/v1/presentations/b/live/enter', { slide: 'b2', via: 'link', stack: [{ id: 'z', slide: '', via: 'link' }, { id: 'a', slide: 'a1', via: 'link' }] }],
      ['/api/v1/presentations/a/live/leave', { to: 'b', via: 'link' }],
    ]);
  });
  it('retries a hand-over that failed on the network, not one that was refused', async () => {
    vi.useFakeTimers();
    let leaves = 0;
    const api = { post: vi.fn(async (p: string) => { if (p.endsWith('/leave') && ++leaves < 3) throw new ApiError(0, 'network', 'offline'); return { slide_found: true }; }) } as unknown as Api;
    const done = followLink(api, { from: { id: 'a', title: 'A' }, to: 'b', via: 'link' });
    await vi.runAllTimersAsync();
    expect((await done).slideFound).toBe(true);
    expect(leaves).toBe(3);
    vi.useRealTimers();
    const refused = { post: vi.fn(async (p: string) => { if (p.endsWith('/leave')) throw new ApiError(404, 'not_found', 'not found'); return { slide_found: true }; }) } as unknown as Api;
    await expect(followLink(refused, { from: { id: 'a', title: 'A' }, to: 'b', via: 'link' })).rejects.toThrow('not found');
    expect(refused.post).toHaveBeenCalledTimes(2);
  });
  it('goes back to where the presenter came from', async () => {
    const calls: [string, unknown][] = [];
    const api = { post: vi.fn(async (p: string, b: unknown) => { calls.push([p, b]); return {}; }) } as unknown as Api;
    expect(await goBack(api, 'c', [])).toBeNull();
    const to = await goBack(api, 'c', [{ id: 'a', slide: 'a1', title: 'A', via: 'link' }, { id: 'b', slide: 'b2', title: 'B' }]);
    expect(to?.id).toBe('b');
    expect(calls).toEqual([
      ['/api/v1/presentations/b/live/enter', { slide: 'b2', via: 'back', stack: [{ id: 'a', slide: 'a1', via: 'link' }] }],
      ['/api/v1/presentations/c/live/leave', { to: 'b', via: 'back' }],
    ]);
  });
});

describe('phones following a session', () => {
  it('stays on the participant page it came from', () => {
    expect(followPath('123 456', '/j/111111')).toBe('/j/123%20456');
    expect(followPath('222222', '/embed/j/111111')).toBe('/embed/j/222222');
  });
  it('limits automatic moves', () => {
    const m = new Map<string, string>();
    const kv = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
    for (let i = 0; i < 8; i++) expect(followAllowed(kv, 1000 + i)).toBe(true);
    expect(followAllowed(kv, 2000)).toBe(false);
    // A minute later the budget is back.
    expect(followAllowed(kv, 62_000)).toBe(true);
    m.set('plenum-follow-hops', 'not json');
    expect(followAllowed(kv, 70_000)).toBe(true);
    const broken = { getItem: () => null, setItem: () => { throw new Error('quota'); } };
    expect(followAllowed(broken, 1)).toBe(true);
  });
});

describe('link picker', () => {
  const items = [
    { id: 'me', title: 'This one', slides: 3 },
    { id: 'b', title: 'Bråvalla history', slides: 4, access: 'viewer' },
    { id: 'a', title: 'Ancient history', slides: 2 },
    { id: 'old', title: 'History archive', slides: 1, archived: true },
    { id: 'a', title: 'Ancient history', slides: 2, access: 'editor' },
    { id: 'c', title: 'Cooking', slides: 9, access: 'co-owner' },
  ];
  it('lists other presentations matching every word, own first', async () => {
    const { pickable } = await import('../src/lib/links');
    expect(pickable(items, '', 'me').map((p) => p.id)).toEqual(['a', 'b', 'c']);
    expect(pickable(items, 'HISTORY', 'me').map((p) => p.id)).toEqual(['a', 'b']);
    expect(pickable(items, 'bravalla hist', 'me').map((p) => p.id)).toEqual(['b']);
    expect(pickable(items, 'nothing', 'me')).toEqual([]);
  });
  it('knows which ones the user may present', async () => {
    const { mayPresent } = await import('../src/lib/links');
    expect(mayPresent(items[0])).toBe(true);
    expect(mayPresent(items[1])).toBe(false);
    expect(mayPresent(items[4])).toBe(true);
    expect(mayPresent(items[5])).toBe(true);
  });
});

describe('next presentation', () => {
  it('keeps the countdown in range', async () => {
    const { clampDelay, DEFAULT_DELAY, MIN_DELAY, MAX_DELAY } = await import('../src/lib/links');
    expect(clampDelay(1)).toBe(MIN_DELAY);
    expect(clampDelay(9999)).toBe(MAX_DELAY);
    expect(clampDelay(12.4)).toBe(12);
    expect(clampDelay(NaN)).toBe(DEFAULT_DELAY);
  });
  it('starts by itself only so many times in a row', async () => {
    const { autoAllowed, autoHops, MAX_AUTO_HOPS } = await import('../src/lib/links');
    const autos = (n: number): LinkFrame[] => Array.from({ length: n }, (_, i) => ({ id: 'p' + i, title: 'P', via: 'auto' as const }));
    expect(autoHops(undefined)).toBe(0);
    expect(autoHops([{ id: 'a', title: 'A', via: 'link' }, ...autos(3)])).toBe(3);
    expect(autoHops([...autos(3), { id: 'a', title: 'A', via: 'chain' }])).toBe(0);
    const next = { presentation: 'b', start: 'auto' as const };
    expect(autoAllowed(next, autos(MAX_AUTO_HOPS - 1))).toBe(true);
    expect(autoAllowed(next, autos(MAX_AUTO_HOPS))).toBe(false);
    expect(autoAllowed({ presentation: 'b' }, [])).toBe(false);
    expect(autoAllowed(undefined, [])).toBe(false);
  });
  it('asks the server whether a chain loops', async () => {
    const { checkChain } = await import('../src/lib/links');
    const api = { post: vi.fn(async () => ({ loop: true, path: ['B', 'A'] })) } as unknown as Api;
    expect(await checkChain(api, 'a', 'b')).toEqual({ loop: true, path: ['B', 'A'] });
    expect(api.post).toHaveBeenCalledWith('/api/v1/links/chain', { from: 'a', to: 'b' });
  });
});
