// Enlarged join QR codes: presenters and administrators can click a join QR
// code to show it full window; participants' views keep a plain image.
import { beforeAll, describe, expect, it } from 'vitest';
import type { Component } from 'svelte';
import { render } from 'svelte/server';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { FOCUSABLE, opensZoom, trapTab, zoomTexts } from '../src/lib/qrzoom';

describe('QR zoom helpers', () => {
  it('opens on Enter and Space only', () => {
    expect(opensZoom('Enter')).toBe(true);
    expect(opensZoom(' ')).toBe(true);
    expect(opensZoom('Spacebar')).toBe(true);
    for (const k of ['Escape', 'Tab', 'ArrowRight', 'PageDown', 'n', 'j']) expect(opensZoom(k)).toBe(false);
  });

  it('keeps Tab inside the overlay', () => {
    const a = { focus() {} };
    const b = { focus() {} };
    const c = { focus() {} };
    const items = [a, b, c];
    expect(trapTab(items, c, false)).toBe(a);
    expect(trapTab(items, a, true)).toBe(c);
    expect(trapTab(items, a, false)).toBeNull();
    expect(trapTab(items, b, true)).toBeNull();
    // Focus outside the overlay comes back in at the start (or end).
    expect(trapTab(items, null, false)).toBe(a);
    expect(trapTab(items, {}, true)).toBe(c);
    // A single control keeps the focus.
    expect(trapTab([a], a, false)).toBe(a);
    expect(trapTab([a], a, true)).toBe(a);
    expect(trapTab([], a, false)).toBeNull();
  });

  it('finds the controls Tab can reach', () => {
    expect(FOCUSABLE).toContain('button:not([disabled])');
    expect(FOCUSABLE).toContain('[tabindex]:not([tabindex="-1"])');
  });

  it('writes the code and where to type it, or the link', () => {
    expect(zoomTexts('https://plenum.example.org/j/123456', '123456')).toEqual({ qrOnly: false, link: 'plenum.example.org/j/123456', host: 'plenum.example.org', code: '123 456' });
    expect(zoomTexts('https://plenum.example.org/q#abcdefghijkmnpqr')).toEqual({ qrOnly: true, link: 'plenum.example.org/q#abcdefghijkmnpqr', host: 'plenum.example.org', code: '' });
    expect(zoomTexts('https://plenum.example.org/j/ABCD', '')).toMatchObject({ qrOnly: true });
  });
});

// ---- Rendering: who gets the clickable QR code. ----

const g = globalThis as Record<string, unknown>;
g.location ??= { pathname: '/', origin: 'https://plenum.test', search: '', hash: '', host: 'plenum.test' };
g.document ??= { documentElement: { lang: 'en' }, title: '', head: { appendChild() {} }, createElement: () => ({}) };
g.localStorage ??= { getItem: () => null, setItem() {}, removeItem() {} };
g.window ??= g;
g.addEventListener ??= () => {};
g.removeEventListener ??= () => {};
g.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

describe('clickable join QR codes', () => {
  let JoinQRImage: Component<any>;
  let JoinBar: Component<any>;
  let SlideStage: Component<any>;
  let WithQRZoom: Component<any>;

  beforeAll(async () => {
    const i18n = await import('../src/state/i18n.svelte');
    i18n.setLang('en');
    JoinQRImage = (await import('../src/components/JoinQRImage.svelte')).default;
    JoinBar = (await import('../src/components/JoinBar.svelte')).default;
    SlideStage = (await import('../src/components/SlideStage.svelte')).default;
    WithQRZoom = (await import('./fixtures/WithQRZoom.svelte')).default;
  });

  const presenter = (component: Component<any>, props: Record<string, unknown>) => render(WithQRZoom, { props: { component, props } as never }).body;
  const plain = (component: Component<any>, props: Record<string, unknown>) => render(component, { props: props as never }).body;
  const settings = { theme: 'light', font: 'inter', frame: 'none', layout: 'classic', pace: 'presenter', language: 'en', show_join_bar: true };

  it('are buttons named "show larger" in presenter views', () => {
    const html = presenter(JoinQRImage, { url: 'https://plenum.test/j/123456', code: '123456', src: '/api/v1/qr/123456' });
    expect(html).toMatch(/<button[^>]*class="qz-open[^"]*"/);
    expect(html).toContain('aria-label="Show the join QR code larger"');
    expect(html).toContain('aria-haspopup="dialog"');
    expect(html).toContain('src="/api/v1/qr/123456"');
    // The overlay is only created when it is opened.
    expect(html).not.toContain('<dialog');
  });

  it('stay plain images for participants and embeds', () => {
    const html = plain(JoinQRImage, { url: 'https://plenum.test/j/123456', src: '/api/v1/qr/123456' });
    expect(html).not.toContain('<button');
    expect(html).toContain('alt="QR code to join: plenum.test/j/123456"');
    // The big screen's join bar, with no presenter view around it (an embed).
    const bar = plain(JoinBar, { code: '123456', publicURL: 'https://plenum.test' });
    expect(bar).not.toContain('qz-open');
    expect(bar).toContain('src="/api/v1/qr/123456"');
  });

  it('cover the join bar, the QR-only hero and the shown QR overlay on the stage', () => {
    expect(presenter(JoinBar, { code: '123456', publicURL: 'https://plenum.test' })).toContain('qz-open');
    expect(presenter(JoinBar, { code: '', publicURL: 'https://plenum.test', join: { qr_only: true, url: 'https://plenum.test/q#abcdefghijkmnpqr' } })).toContain('qz-open');
    const shown = presenter(SlideStage, { slide: undefined, settings, active: true, code: '123456', publicURL: 'https://plenum.test', showQR: true });
    // The join bar's QR code and the shown overlay's.
    expect(shown.match(/class="qz-open/g)?.length).toBe(2);
    const hero = presenter(SlideStage, { slide: undefined, settings, active: false, title: 'Meeting', code: '', publicURL: 'https://plenum.test', join: { qr_only: true, url: 'https://plenum.test/q#abcdefghijkmnpqr' } });
    // QR-only before the start: the big QR code in the middle (no code, so no join bar).
    expect(hero.match(/class="qz-open/g)?.length).toBe(1);
  });

  it('are offered in every presenter and administrator view that shows a join QR code', () => {
    const src = join(__dirname, '../src');
    for (const f of ['views/Present.svelte', 'views/Screen.svelte', 'views/Editor.svelte', 'views/Remote.svelte', 'components/JoinCodeDialog.svelte', 'components/UseInDialog.svelte'])
      expect(readFileSync(join(src, f), 'utf8'), f).toMatch(/\bprovideQRZoom\(\)/);
    // Never in the participants' views.
    for (const f of ['views/Participant.svelte', 'views/Embed.svelte', 'views/SharedResults.svelte', 'views/QRJoin.svelte'])
      expect(readFileSync(join(src, f), 'utf8'), f).not.toMatch(/provideQRZoom/);
  });
});
