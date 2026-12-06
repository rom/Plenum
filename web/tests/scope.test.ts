// Presentation-wide and slide-level settings: which slides override a
// presentation setting, and the editor's override control.
import { beforeAll, describe, expect, it } from 'vitest';
import type { Component } from 'svelte';
import { render } from 'svelte/server';
import { isOverridden, overriddenCount, overriddenSlides, scopeSlideTitle, SLIDE_OVERRIDES } from '../src/lib/scope';
import type { Slide } from '../src/lib/types';

const g = globalThis as Record<string, unknown>;
g.location ??= { pathname: '/', origin: 'https://plenum.test', search: '', hash: '', host: 'plenum.test' };
g.document ??= { documentElement: { lang: 'en' }, title: '', head: { appendChild() {} }, createElement: () => ({}) };
g.localStorage ??= { getItem: () => null, setItem() {}, removeItem() {} };
g.window ??= g;
g.addEventListener ??= () => {};
g.removeEventListener ??= () => {};
g.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

const sl = (o: Partial<Slide> = {}): Slide => ({ id: Math.random().toString(36).slice(2), type: 'content', title: '', ...o });

describe('overridden on N slides', () => {
  const deck = [
    sl(),
    sl({ reaction_mode: 'custom', reaction_set: ['1f44f'] }),
    sl({ reaction_mode: 'off' }),
    sl({ sound: { silence: true } }),
    sl({ sound: { open: { src: 'builtin:chime' } } }),
    sl({ sound: {} }),
  ];

  it('counts slides with their own reactions or none', () => {
    expect(overriddenCount(deck, 'reactions')).toBe(2);
    expect(overriddenSlides(deck, 'reactions')).toEqual([2, 3]);
  });

  it('counts slides with their own sound or silence, not an empty sound', () => {
    expect(overriddenCount(deck, 'sound')).toBe(2);
    expect(overriddenSlides(deck, 'sound')).toEqual([4, 5]);
    expect(isOverridden(sl({ sound: { track: { src: '/media/x' } } }), 'sound')).toBe(true);
  });

  it('is zero for no slides, missing slides and inherited values', () => {
    expect(overriddenCount([], 'reactions')).toBe(0);
    expect(overriddenCount(null, 'sound')).toBe(0);
    expect(overriddenCount(undefined, 'reactions')).toBe(0);
    expect(overriddenCount([null, undefined, sl()], 'reactions')).toBe(0);
    expect(overriddenSlides(null, 'sound')).toEqual([]);
    expect(isOverridden(null, 'sound')).toBe(false);
    expect(isOverridden(sl({ reaction_mode: undefined }), 'reactions')).toBe(false);
  });

  it('has a test for every override key', () => {
    for (const f of Object.values(SLIDE_OVERRIDES)) expect(f(sl())).toBe(false);
  });
});

describe('slide title in the heading', () => {
  it('uses the title, squashes white space and cuts long ones', () => {
    expect(scopeSlideTitle('  Hello\n  world ', 'Untitled')).toBe('Hello world');
    expect(scopeSlideTitle('', 'Untitled')).toBe('Untitled');
    expect(scopeSlideTitle(undefined, 'Untitled')).toBe('Untitled');
    const long = scopeSlideTitle('x'.repeat(60), 'Untitled');
    expect([...long]).toHaveLength(40);
    expect(long.endsWith('…')).toBe(true);
    expect(scopeSlideTitle('😀'.repeat(12), 'U', 10)).toBe('😀'.repeat(9) + '…');
  });
});

describe('editor sections and override controls', () => {
  let Section: Component<any>;
  let Override: Component<any>;
  let Sound: Component<any>;
  beforeAll(async () => {
    Section = (await import('../src/components/ScopeSection.svelte')).default;
    Override = (await import('../src/components/ScopeOverride.svelte')).default;
    Sound = (await import('../src/components/SlideSoundEditor.svelte')).default;
    (await import('../src/state/i18n.svelte')).setLang('en');
  });

  it('labels each section with a heading, an icon and an explanation', () => {
    const { body } = render(Section, { props: { scope: 'slide', id: 'sc-slide', title: 'This slide (slide 2: Intro)', intro: 'Only this slide.', children: (() => {}) as never } });
    expect(body).toMatch(/<section[^>]*aria-labelledby="sc-slide-h"[^>]*aria-describedby="sc-slide-i"/);
    expect(body).toMatch(/<h2[^>]*id="sc-slide-h"[^>]*>.*<svg.*This slide \(slide 2: Intro\)<\/span><\/h2>/s);
    expect(body).toContain('Only this slide.');
  });

  it('shows the inherited value and an override button, or the own value and a way back', () => {
    const inh = render(Override, { props: { label: 'Sound', overridden: false, inherited: 'no soundtrack', override() {}, reset() {}, count: 3, children: (() => {}) as never } }).body;
    expect(inh).toContain('Uses the presentation setting: no soundtrack');
    expect(inh).toMatch(/Override for this slide<span class="sr-only">: Sound<\/span>/);
    expect(inh).toContain('Overridden on 3 slides');
    expect(inh).toMatch(/role="group"/);
    const own = render(Override, { props: { label: 'Sound', overridden: true, inherited: 'x', override() {}, reset() {}, count: 1, children: (() => {}) as never } }).body;
    expect(own).toContain('Overridden for this slide');
    expect(own).toContain('Use presentation setting');
    expect(own).toContain('Overridden on 1 slide<');
    expect(own).not.toContain('Uses the presentation setting');
    const none = render(Override, { props: { label: 'Sound', overridden: false, inherited: 'x', override() {}, reset() {}, children: (() => {}) as never } }).body;
    expect(none).not.toContain('Overridden on');
  });

  it('shows the slide sound as inherited until it is overridden', () => {
    const settings = { theme: 'x', sound: { background: { src: 'library:calm' } } };
    const inh = render(Sound, { props: { slide: sl(), settings, changed() {}, slides: [sl({ sound: { silence: true } })] } }).body;
    expect(inh).toContain('Uses the presentation setting: background track');
    expect(inh).toContain('Overridden on 1 slide<');
    const own = render(Sound, { props: { slide: sl({ sound: { silence: true } }), settings: { theme: 'x' }, changed() {} } }).body;
    expect(own).toContain('Use presentation setting');
  });
});
