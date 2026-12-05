import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import type { Component } from 'svelte';
import { render } from 'svelte/server';
import sv from '../src/i18n/sv.json';
import { LIBRARY } from '../src/lib/soundlib/index';
import { filterOrgSounds, loadOrgSounds, shareOrgSound, unshareOrgSound, type OrgSound } from '../src/lib/orgsounds';

const g = globalThis as Record<string, unknown>;
g.location ??= { pathname: '/', origin: 'https://plenum.test', search: '', hash: '', host: 'plenum.test' };
g.document ??= { documentElement: { lang: 'en' }, title: '', head: { appendChild() {} }, createElement: () => ({}) };
g.localStorage ??= { getItem: () => null, setItem() {}, removeItem() {} };
g.window ??= g;
g.addEventListener ??= () => {};
g.removeEventListener ??= () => {};
g.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

const shared = (over: Partial<OrgSound>): OrgSound => ({
  id: 'abcdefgh',
  title: 'School bell',
  kind: 'effect',
  added_by: 'u1',
  added_by_name: 'Ann',
  created_at: 1,
  mime: 'audio/ogg',
  size: 1000,
  mine: false,
  can_remove: false,
  ...over,
});

describe('organisation sounds (client)', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('filters by kind and words in the title or the sharer', () => {
    const list = [shared({}), shared({ id: 'b', title: 'Theme', kind: 'music', added_by_name: 'Björn' })];
    expect(filterOrgSounds(list, '', '').length).toBe(2);
    expect(filterOrgSounds(list, 'music', '').map((s) => s.id)).toEqual(['b']);
    expect(filterOrgSounds(list, '', 'bjorn').map((s) => s.id)).toEqual(['b']);
    expect(filterOrgSounds(list, 'effect', 'bell school').map((s) => s.id)).toEqual(['abcdefgh']);
  });

  it('loads once, shares and unshares through the API, and survives a refusal', async () => {
    const calls: [string, string, unknown][] = [];
    let refuse = false;
    vi.stubGlobal('fetch', async (url: string, init: RequestInit) => {
      calls.push([init.method ?? 'GET', url, init.body ? JSON.parse(init.body as string) : null]);
      if (refuse) return new Response(JSON.stringify({ error: 'forbidden', message: 'no' }), { status: 403, headers: { 'Content-Type': 'application/json' } });
      if (init.method === 'DELETE') return new Response(null, { status: 204 });
      if (init.method === 'POST') return new Response(JSON.stringify(shared({ mine: true })), { status: 201, headers: { 'Content-Type': 'application/json' } });
      return new Response(JSON.stringify({ sounds: [shared({})], can_share: true }), { status: 200, headers: { 'Content-Type': 'application/json' } });
    });
    const a = await loadOrgSounds(true);
    const b = await loadOrgSounds();
    expect(a).toBe(b);
    expect(a.can_share).toBe(true);
    expect(calls).toHaveLength(1);
    const s = await shareOrgSound('/media/abcdefgh', 'School bell', 'effect');
    expect(s.mine).toBe(true);
    expect(calls[1]).toEqual(['POST', '/api/v1/sounds/org', { id: 'abcdefgh', title: 'School bell', kind: 'effect' }]);
    await unshareOrgSound('abcdefgh');
    expect(calls[2].slice(0, 2)).toEqual(['DELETE', '/api/v1/sounds/org/abcdefgh']);
    refuse = true;
    expect(await loadOrgSounds()).toEqual({ sounds: [], can_share: false });
  });
});

describe('SoundLibrary browser', () => {
  let Lib: Component<any>;
  let i18n: typeof import('../src/state/i18n.svelte');

  beforeAll(async () => {
    i18n = await import('../src/state/i18n.svelte');
    Object.assign(i18n.dicts, { sv });
    i18n.setLang('en');
    Lib = (await import('../src/components/SoundLibrary.svelte')).default;
  });

  const html = (props: Record<string, unknown>) => render(Lib, { props: { onpick: () => {}, ...props } as never }).body;

  it('opens on effects for a cue, with category, search, length and per-item preview and Use buttons', () => {
    const out = html({ kind: 'cue' });
    const effects = LIBRARY.filter((x) => x.kind === 'effect');
    // Tabs like the picture library: Sound effects selected, one tab stop.
    expect(out).toContain('role="tablist"');
    expect(out).toMatch(/role="tab"[^>]*aria-selected="true"[^>]*tabindex="0"[^>]*>Sound effects</);
    expect(out).toMatch(/role="tab"[^>]*aria-selected="false"[^>]*tabindex="-1"[^>]*>Music</);
    expect(out.match(/role="tab"/g)?.length).toBe(3);
    expect(out).toContain('role="tabpanel"');
    expect(out).toContain('<option value="break"');
    // Nothing is playing: every preview button is off.
    expect(out).not.toContain('aria-pressed="true"');
    expect(out.match(/>Use</g)?.length).toBe(effects.length);
    expect(out.match(/aria-label="Preview /g)?.length).toBe(effects.length);
    expect(out).toContain('aria-label="Preview Applause"');
    expect(out).toContain('Drum roll');
    expect(out).toContain('3.6 s');
    expect(out).toContain('type="search"');
    expect(out).toContain('<option value="nature"');
    // The Use buttons name their sound for screen readers.
    expect(out).toMatch(/aria-describedby="[^"]+-l-applause"/);
    expect(out).toContain('Organisation');
    expect(out).toContain('role="status"');
    expect(out).toContain(`${effects.length} sounds`);
  });

  it('opens on music for a soundtrack, and marks loops', () => {
    const out = html({ kind: 'track', org: false });
    expect(out.match(/>Use</g)?.length).toBe(LIBRARY.filter((x) => x.kind === 'music').length);
    expect(out).toContain('Thinking time');
    expect(out).toContain('loops');
    expect(out).not.toContain('Organisation');
    expect(out).toMatch(/role="tab"[^>]*aria-selected="true"[^>]*>Music</);
    expect(out.match(/role="tab"/g)?.length).toBe(2);
    expect(out).toContain('Coffee break');
  });

  it('speaks the interface language', () => {
    i18n.setLang('sv');
    const out = html({ kind: 'cue' });
    i18n.setLang('en');
    expect(out).toContain('Applåder');
    expect(out).toContain('Använd');
    expect(out).toContain('Förhandslyssna på Applåder');
  });
});

describe('event sounds', () => {
  it('can be chosen from the sound library, including the new break sounds', async () => {
    const i18n = await import('../src/state/i18n.svelte');
    i18n.setLang('en');
    const { SOUND_EVENTS, DEFAULT_EVENTS } = await import('../src/lib/sound');
    const Editor = (await import('../src/components/SoundSettingsEditor.svelte')).default as Component<any>;
    const out = render(Editor, { props: { settings: { sound: { events: { ...DEFAULT_EVENTS } } }, changed() {} } }).body;
    // One library button per event, closed until pressed.
    expect(out.match(/aria-label="Choose from the sound library: /g)?.length).toBe(SOUND_EVENTS.length);
    expect(out).toMatch(/aria-expanded="false"[^>]*aria-controls="[^"]+-evlib"/);
    expect(out).not.toContain('role="tablist"');
    // The quick list offers the library's effects by category, breaks included.
    expect(out).toContain('<optgroup label="Breaks"');
    expect(out).toContain('value="library:breakchime"');
    expect(out).not.toContain('value="library:coffeebreak"');
  });
});
