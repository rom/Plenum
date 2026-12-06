// Participant avatars on the leaderboard and in the picker, rendered on the
// server.
import { beforeAll, describe, expect, it } from 'vitest';
import type { Component } from 'svelte';
import { render } from 'svelte/server';

const g = globalThis as Record<string, unknown>;
g.location ??= { pathname: '/', origin: 'https://plenum.test', search: '', hash: '', host: 'plenum.test' };
g.document ??= { documentElement: { lang: 'en' }, title: '', head: { appendChild() {} }, createElement: () => ({}) };
g.localStorage ??= { getItem: () => null, setItem() {}, removeItem() {} };
g.window ??= g;
g.addEventListener ??= () => {};
g.removeEventListener ??= () => {};
g.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

let Board: Component<any>;
let Picker: Component<any>;

beforeAll(async () => {
  Board = (await import('../src/components/Leaderboard.svelte')).default;
  Picker = (await import('../src/components/AvatarPicker.svelte')).default;
  (await import('../src/state/i18n.svelte')).setLang('en');
});

describe('avatars', () => {
  it('shows avatars next to names on the podium and the rest of the board', () => {
    const entries = [1, 2, 3, 4].map((r) => ({ rank: r, nickname: 'P' + r, score: 100 - r, avatar: r === 2 ? undefined : 'person-hijab' }));
    const { body } = render(Board, { props: { entries } });
    expect((body.match(/class="av/g) ?? []).length).toBe(3);
    expect(body).toMatch(/<img[^>]*class="av[^"]*"[^>]*alt=""|<img[^>]*alt=""[^>]*class="av/);
    expect(body).toContain('P2');
  });

  it('no avatars without the setting', () => {
    const { body } = render(Board, { props: { entries: [{ rank: 1, nickname: 'A', score: 1 }] } });
    expect(body).not.toContain('class="av');
  });

  it('the picker is labelled and says it is loading', () => {
    const { body } = render(Picker, { props: { label: 'Your avatar' } });
    expect(body).toContain('Your avatar');
    expect(body).toContain('Loading avatars');
  });

  it('the outbox accepts avatar actions', async () => {
    const src = (await import('node:fs')).readFileSync(new URL('../src/lib/outbox.ts', import.meta.url), 'utf8');
    expect(src).toMatch(/const kinds: readonly string\[\] = \[[^\]]*'avatar'/);
  });
});
