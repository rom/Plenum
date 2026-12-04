// The picture library picker and the components that show library pictures,
// rendered on the server (no browser): structure, labels and state.
import { beforeAll, describe, expect, it } from 'vitest';
import type { Component } from 'svelte';
import { render } from 'svelte/server';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { CLIPART, ICONS } from '../src/lib/artlib';

const g = globalThis as Record<string, unknown>;
g.location ??= { pathname: '/', origin: 'https://plenum.test', search: '', hash: '', host: 'plenum.test' };
g.document ??= { documentElement: { lang: 'en' }, title: '', head: { appendChild() {} }, createElement: () => ({}) };
g.localStorage ??= { getItem: () => null, setItem() {}, removeItem() {} };
g.window ??= g;
g.addEventListener ??= () => {};
g.removeEventListener ??= () => {};
g.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

let Picker: Component<any>;
let Field: Component<any>;
let setArtContext: (c: Record<string, string>) => void;

beforeAll(async () => {
  Picker = (await import('../src/components/ArtPicker.svelte')).default;
  Field = (await import('../src/components/ImageField.svelte')).default;
  setArtContext = (await import('../src/state/artctx.svelte')).setArtContext;
  (await import('../src/state/i18n.svelte')).setLang('en');
});

const count = (html: string, re: RegExp) => (html.match(re) ?? []).length;

describe('picture library picker', () => {
  it('shows the icons as a labelled listbox with tabs, search and categories', () => {
    setArtContext({ theme: 'midnight', primary_color: '#AA3377', language: 'sv' });
    const { body } = render(Picker, { props: { open: true, onpick() {} } });
    expect(body).toContain('role="tablist"');
    expect(count(body, /role="tab"/g)).toBe(2);
    expect(body).toMatch(/role="tab"[^>]*aria-selected="true"[^>]*>Icons</);
    expect(body).toContain('role="listbox"');
    expect(count(body, /role="option"/g)).toBe(ICONS.length);
    // One option is reachable with Tab (roving tabindex).
    expect(count(body, /role="option"[^>]*tabindex="0"/g)).toBe(1);
    expect(body).toContain('type="search"');
    expect(body).toContain('>All categories<');
    expect(body).toContain('>Nordic and seasons<');
    expect(body).toContain(`${ICONS.length} pictures`);
    // Previews in the presentation's theme and branding.
    expect(body).toContain('data-theme="midnight"');
    expect(body).toContain('--primary:#AA3377');
    expect(body).toContain('data:image/svg+xml');
    // Nothing selected yet: the insert button waits.
    expect(body).toMatch(/<button class="btn primary"[^>]*disabled[^>]*>Insert picture</);
    expect(body).toContain('Choose a picture to set its size');
  });

  it('starts from the current picture with its options and alt text', () => {
    setArtContext({ theme: 'light', language: 'en' });
    const { body } = render(Picker, { props: { open: true, value: 'icon:moose?color=0a7c86&size=l', alt: 'A moose', allowDecorative: true, onpick() {} } });
    expect(body).toMatch(/role="option"[^>]*aria-selected="true"[^>]*tabindex="0"/);
    expect(body).toMatch(/id="art\w+-opt-moose"/);
    expect(body).toContain('value="A moose"');
    expect(body).toMatch(/value="l"[^>]*checked/);
    expect(body).toMatch(/value="custom"[^>]*checked/);
    expect(body).toContain('type="color"');
    expect(body).toContain('Decorative picture (no alt text)');
    for (const c of ['Main colour', 'Accent colour', 'Text colour', 'Subdued', 'Custom']) expect(body).toContain(c);
    expect(body).not.toMatch(/<button class="btn primary"[^>]*disabled/);
  });

  it('shows clipart without colour choice, and warns about low contrast', () => {
    const clip = render(Picker, { props: { open: true, value: 'clipart:sun', onpick() {} } }).body;
    expect(count(clip, /role="option"/g)).toBe(CLIPART.length);
    expect(clip).toMatch(/role="tab"[^>]*aria-selected="true"[^>]*>Clipart</);
    expect(clip).not.toMatch(/name="art\w+-color"/);
    expect(clip).toMatch(/name="art\w+-size"/);
    expect(clip).not.toContain('Main colour');
    // No alt text yet and decorative is not allowed here: insert waits.
    expect(clip).toMatch(/aria-invalid="true"/);
    // A pale custom colour on the white default background.
    const pale = render(Picker, { props: { open: true, value: 'icon:star?color=eeeeee', alt: 'Star', onpick() {} } }).body;
    expect(pale).toMatch(/Low contrast against the slide background \(1\.\d:1\)/);
    const fine = render(Picker, { props: { open: true, value: 'icon:star?color=text', alt: 'Star', onpick() {} } }).body;
    expect(fine).not.toContain('Low contrast');
  });

  it('can leave out the alt text (logo)', () => {
    const { body } = render(Picker, { props: { open: true, value: 'icon:star', withAlt: false, onpick() {} } });
    expect(body).not.toContain('Alt text');
    expect(body).not.toMatch(/<button class="btn primary"[^>]*disabled/);
  });

  it('is offered wherever a picture field is', () => {
    const { body } = render(Field, { props: { name: 'Item 1', id: 'x', image: 'icon:rocket', alt: 'Rocket', onchange() {} } });
    expect(body).toContain('From library<span class="sr-only">: Item 1</span>');
    // Library pictures are drawn by the action in the browser, not as a URL.
    expect(body).not.toContain('src="icon:');
  });
});

describe('library pictures are shown through use:art', () => {
  const src = join(__dirname, '../src');
  it('no component puts a picture reference into src directly', () => {
    const files = ['components/SlideStage.svelte', 'views/Participant.svelte', 'components/ImageChoiceInput.svelte', 'components/ImageChoiceResults.svelte', 'components/PinInput.svelte', 'components/ImageOptionsEditor.svelte', 'views/Editor.svelte'];
    for (const f of files) {
      const code = readFileSync(join(src, f), 'utf8');
      expect(code, f).toContain('use:art=');
      expect(code, f).not.toMatch(/<img[^>]*src=\{(slide\.image|o\.image|settings\??\.logo|curAudience\.image)\}/);
    }
  });
  it('slide pictures carry their alt text on the big screen and phones', () => {
    expect(readFileSync(join(src, 'components/SlideStage.svelte'), 'utf8')).toContain("use:art={slide.image} alt={slide.image_alt ?? ''}");
    expect(readFileSync(join(src, 'views/Participant.svelte'), 'utf8')).toContain("use:art={slide.image} alt={slide.image_alt ?? ''}");
  });
});
