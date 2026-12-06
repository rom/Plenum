// The presenter console's running totals and the reaction set editors,
// rendered on the server: text counts with names, no colour-only cues.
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

let Totals: Component<any>;
let SetEditor: Component<any>;
let SlideEditor: Component<any>;

beforeAll(async () => {
  Totals = (await import('../src/components/ReactionTotals.svelte')).default;
  SetEditor = (await import('../src/components/ReactionSetEditor.svelte')).default;
  SlideEditor = (await import('../src/components/SlideReactionsEditor.svelte')).default;
  (await import('../src/state/i18n.svelte')).setLang('en');
});

describe('reaction totals', () => {
  it('shows every emoji sent on the slide with its count and name', () => {
    const { body } = render(Totals, { props: { slide: 's1', set: ['1f44d', '1f44f'], totals: { '1f44f': 12, '2764-fe0f': 3 } } });
    expect(body).toContain('Reactions on this slide');
    expect(body).toMatch(/<li[^>]*>.*👏.*Applause:.*<b[^>]*>12<\/b>/s);
    expect(body).toMatch(/Love:.*<b[^>]*>3<\/b>/s);
    expect(body.indexOf('👏')).toBeLessThan(body.indexOf('❤️'));
    expect(body).not.toContain('👍');
    expect(body).toContain('role="status"');
  });

  it('says when there are none yet', () => {
    const { body } = render(Totals, { props: { slide: 's1', set: ['1f44d'] } });
    expect(body).toContain('No reactions on this slide yet.');
    expect(body).not.toContain('<ul');
  });
});

describe('reaction set editors', () => {
  it('lists the set with named move and remove buttons', () => {
    const { body } = render(SetEditor, { props: { set: ['1f44d', '1f44f'], legend: 'Reactions', onchange: () => {}, reset: () => {} } });
    expect(body).toMatch(/<legend[^>]*>Reactions<\/legend>/);
    expect(body).toContain('aria-label="Remove Thumbs up"');
    expect(body).toContain('aria-label="Move Applause later"');
    expect(body).toContain('2 of at most 8 emoji');
    expect(body).toContain('Use the standard set');
    // The first cannot move earlier, the last not later.
    expect(body).toMatch(/disabled[^>]*aria-label="Move Thumbs up earlier"|aria-label="Move Thumbs up earlier"[^>]*disabled/);
  });

  it('disables adding when the set is full and removing the last one', () => {
    const full = render(SetEditor, { props: { set: ['1f600', '1f603', '1f604', '1f601', '1f606', '1f605', '1f923', '1f602'], legend: 'R', onchange: () => {} } }).body;
    expect(full).toMatch(/<button[^>]*disabled[^>]*>.*Add emoji/s);
    const one = render(SetEditor, { props: { set: ['1f44d'], legend: 'R', onchange: () => {} } }).body;
    expect(one).toMatch(/disabled[^>]*aria-label="Remove Thumbs up"|aria-label="Remove Thumbs up"[^>]*disabled/);
    expect(one).not.toContain('Use the standard set');
  });

  it('offers inherit, own set and off on a slide', () => {
    const settings = { reactions: true, reaction_set: ['1f389'] };
    const inherit = render(SlideEditor, { props: { slide: { id: 's', type: 'content', title: '' }, settings, changed: () => {} } }).body;
    expect(inherit).toContain('Uses the presentation setting: 🎉');
    expect(inherit).toContain('Override for this slide');
    expect(inherit).not.toContain('Add emoji');
    const deck = [{ id: 'a', type: 'content', title: '', reaction_mode: 'off' }, { id: 'b', type: 'content', title: '' }];
    const custom = render(SlideEditor, { props: { slide: { id: 's', type: 'content', title: '', reaction_mode: 'custom', reaction_set: ['1f44f'] }, settings, changed: () => {}, slides: deck } }).body;
    expect(custom).toContain('Add emoji');
    expect(custom).toContain("This slide's emoji");
    expect(custom).toContain('Own emoji for this slide');
    expect(custom).toContain('No reactions on this slide');
    expect(custom).toContain('Use presentation setting');
    expect(custom).toContain('Overridden on 1 slide<');
  });
});
