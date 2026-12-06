// Background pictures: references, the manifest and its search, which
// background a slide shows, and the picker's Backgrounds tab.
import { beforeAll, describe, expect, it } from 'vitest';
import type { Component } from 'svelte';
import { render } from 'svelte/server';
import { bgURL, formatArtRef, parseArtRef } from '../src/lib/artref';
import { BG_CATEGORIES, categoriesOf, lookupArt, searchArt } from '../src/lib/artlib';
import { BACKGROUNDS, BG_GROUPS, backgroundsOf } from '../src/lib/bglib';
import { BG_NONE, backgroundURL, effectiveBackground } from '../src/lib/background';
import { isOverridden, overriddenCount } from '../src/lib/scope';
import { supported } from '../src/lib/i18n';
import type { Slide } from '../src/lib/types';
import manifest from '../../internal/art/backgrounds.json';

const g = globalThis as Record<string, unknown>;
g.location ??= { pathname: '/', origin: 'https://plenum.test', search: '', hash: '', host: 'plenum.test' };
g.document ??= { documentElement: { lang: 'en' }, title: '', head: { appendChild() {} }, createElement: () => ({}) };
g.localStorage ??= { getItem: () => null, setItem() {}, removeItem() {} };
g.window ??= g;
g.addEventListener ??= () => {};
g.removeEventListener ??= () => {};
g.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

const first = BACKGROUNDS[0];
const longest = BACKGROUNDS.reduce((a, b) => (b.id.length > a.id.length ? b : a));

describe('background references', () => {
  it('parse like the server: long ids, no size or colour', () => {
    expect(longest.id.length).toBeGreaterThan(40);
    expect(parseArtRef('bg:' + longest.id)).toEqual({ kind: 'bg', id: longest.id, size: 'm' });
    for (const bad of ['bg:' + first.id + '?size=l', 'bg:' + first.id + '?color=accent', 'bg:' + 'a'.repeat(61), 'icon:' + 'a'.repeat(41), 'bg:Alpine', 'bg:'])
      expect(parseArtRef(bad), bad).toBeNull();
    expect(formatArtRef({ kind: 'bg', id: first.id, size: 'l', color: 'accent' })).toBe('bg:' + first.id);
  });

  it('point at the files the server serves', () => {
    expect(bgURL('alpine-lake-at-rose-dawn')).toBe('/art/bg/alpine-lake-at-rose-dawn.webp');
    expect(bgURL('alpine-lake-at-rose-dawn', true)).toBe('/art/bg/thumb/alpine-lake-at-rose-dawn.webp');
    expect(bgURL('a/b')).toBe('/art/bg/a%2Fb.webp');
    expect(backgroundURL('bg:' + first.id)).toBe(bgURL(first.id));
    expect(backgroundURL('/media/abcdefgh')).toBe('/media/abcdefgh');
    expect(backgroundURL('https://cdn.example/a.jpg')).toBe('https://cdn.example/a.jpg');
    for (const none of ['', undefined, null, BG_NONE, 'bg:Bad id']) expect(backgroundURL(none), String(none)).toBe('');
  });
});

describe('which background a slide shows', () => {
  const deck = { background: 'bg:' + first.id };
  it('is its own, the presentation one, or none', () => {
    expect(effectiveBackground(deck, undefined)).toBe(deck.background);
    expect(effectiveBackground(deck, {})).toBe(deck.background);
    expect(effectiveBackground(deck, { background: '/media/abcdefgh' })).toBe('/media/abcdefgh');
    expect(effectiveBackground(deck, { background: BG_NONE })).toBe('');
    expect(effectiveBackground(null, { background: '' })).toBe('');
    expect(effectiveBackground({}, null)).toBe('');
    // Projector mode drops every picture, a slide's own too (lib/projector.ts).
    expect(effectiveBackground({ ...deck, projector_mode: true }, { background: '/media/abcdefgh' })).toBe('');
    expect(effectiveBackground({ projector_mode: true }, { background: deck.background })).toBe('');
  });

  it('counts as an override of the presentation setting', () => {
    const slides = [{ background: 'bg:x' }, { background: BG_NONE }, {}, null] as (Slide | null)[];
    expect(isOverridden(slides[0], 'background')).toBe(true);
    expect(isOverridden(slides[1], 'background')).toBe(true);
    expect(isOverridden(slides[2], 'background')).toBe(false);
    expect(overriddenCount(slides, 'background')).toBe(2);
  });
});

describe('the background library', () => {
  it('holds every picture of the manifest, named and described in every language', () => {
    expect(BACKGROUNDS.length).toBe(manifest.length);
    expect(BACKGROUNDS.length).toBeGreaterThanOrEqual(200);
    for (const it of BACKGROUNDS) {
      expect(it.kind).toBe('bg');
      expect((BG_CATEGORIES as readonly string[]).includes(it.cat), it.id).toBe(true);
      expect(it.bg?.group === 'abstract', it.id).toBe(it.cat.startsWith('abstract-'));
      expect(it.bg?.color).toMatch(/^#[0-9a-f]{6}$/);
      expect(['light', 'dark']).toContain(it.bg?.tone);
      expect(it.bg!.lo).toBeLessThanOrEqual(it.bg!.hi);
      for (const l of supported) {
        expect(it.names[l].trim(), `${it.id} ${l}`).not.toBe('');
        expect(it.keywords[l].trim(), `${it.id} ${l}`).not.toBe('');
      }
      expect(lookupArt('bg', it.id)).toBe(it);
    }
    expect(categoriesOf('bg')).toEqual([...BG_CATEGORIES]);
    for (const c of BG_CATEGORIES) expect(BACKGROUNDS.some((it) => it.cat === c), c).toBe(true);
    expect(BG_GROUPS).toEqual(['abstract', 'photo']);
    expect(backgroundsOf('abstract').length + backgroundsOf('photo').length).toBe(BACKGROUNDS.length);
    expect(backgroundsOf()).toBe(BACKGROUNDS);
  });

  it('is searchable in every language, accents and case ignored, within a category', () => {
    const ids = (q: string, l: (typeof supported)[number], cat = '') => searchArt(BACKGROUNDS, q, l, cat).map((it) => it.id);
    expect(ids('moose', 'en')).toContain('moose-at-a-misty-nordic-lake');
    expect(ids('älg', 'sv')).toContain('moose-at-a-misty-nordic-lake');
    expect(ids('ALG', 'sv')).toContain('moose-at-a-misty-nordic-lake');
    expect(ids('hirvi', 'fi')).toContain('moose-at-a-misty-nordic-lake');
    expect(ids('elg', 'da')[0]).toBe('moose-at-a-misty-nordic-lake');
    expect(ids('kanelbullar', 'sv')[0]).toBe('golden-swedish-cinnamon-buns');
    expect(ids('korvapuustit', 'fi')).toContain('golden-swedish-cinnamon-buns');
    // Every word must match; a category narrows the result.
    expect(ids('coffee window', 'en').every((id) => /coffee|cappuccino/.test(id))).toBe(true);
    expect(ids('coffee', 'en', 'space')).toEqual([]);
    expect(ids('', 'en', 'animals').length).toBe(BACKGROUNDS.filter((it) => it.cat === 'animals').length);
    expect(ids('zzzz', 'nb')).toEqual([]);
  });
});

describe('the Backgrounds tab of the picture library', () => {
  let Picker: Component<any>;
  let Field: Component<any>;
  let SlideBg: Component<any>;
  beforeAll(async () => {
    Picker = (await import('../src/components/ArtPicker.svelte')).default;
    Field = (await import('../src/components/BackgroundField.svelte')).default;
    SlideBg = (await import('../src/components/SlideBackgroundEditor.svelte')).default;
    (await import('../src/state/i18n.svelte')).setLang('en');
  });

  it('is the only tab for a background, with grouped categories, loaded on demand', () => {
    const body = render(Picker, { props: { open: true, place: 'background', withAlt: false, title: 'Background pictures', insertLabel: 'Use as background', onpick() {} } }).body;
    expect([...body.matchAll(/role="tab"[^>]*>([^<]+)</g)].map((m) => m[1])).toEqual(['Backgrounds']);
    expect(body).toContain('Background pictures');
    expect(body).toContain('<optgroup label="Abstract">');
    expect(body).toContain('<optgroup label="Photos">');
    expect(body).toContain('value="group:photo"');
    expect(body).toContain('>Lakes and sea<');
    expect(body).toContain('Loading…');
    expect(body).toMatch(/<button class="btn primary"[^>]*disabled[^>]*>Use as background</);
    expect(body).not.toContain('Alt text');
  });

  it('offers the presentation background with library, upload and remove', () => {
    const empty = render(Field, { props: { label: 'Background image', onchange() {} } }).body;
    expect(empty).toContain('role="group" aria-label="Background image"');
    expect(empty).toContain('Choose a background<span class="sr-only">: Background image</span>');
    expect(empty).toContain('aria-label="Upload image: Background image"');
    expect(empty).toContain('No background picture');
    expect(empty).not.toContain('Remove');
    const set = render(Field, { props: { label: 'Background image', value: 'bg:' + first.id, onchange() {} } }).body;
    expect(set).toContain(`src="/art/bg/thumb/${first.id}.webp"`);
    expect(set).toContain('Remove<span class="sr-only">: Background image</span>');
    const up = render(Field, { props: { label: 'Background', value: '/media/abcdefgh', onchange() {} } }).body;
    expect(up).toContain('Uploaded picture');
  });

  it('lets a slide follow the presentation background or override it', () => {
    const settings = { theme: 'light', font: 'inter', frame: 'none', layout: 'classic', pace: 'presenter', background: 'bg:' + first.id } as never;
    const slides = [{ id: 'a', type: 'content', title: 'A', background: BG_NONE }, { id: 'b', type: 'content', title: 'B' }];
    const inherit = render(SlideBg, { props: { slide: slides[1], settings, slides, changed() {} } }).body;
    expect(inherit).toContain('Uses the presentation setting: a background picture');
    expect(inherit).toContain('Override for this slide');
    expect(inherit).toContain('Overridden on 1 slide');
    const own = render(SlideBg, { props: { slide: slides[0], settings, slides, changed() {} } }).body;
    expect(own).toContain('No picture: the plain theme');
    expect(own).toContain('This slide shows the plain theme');
    expect(own).toContain('Use presentation setting');
    expect(own).not.toContain('No picture on this slide');
  });
});
