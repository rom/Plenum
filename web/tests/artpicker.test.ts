// The picture library picker and the components that show library pictures,
// rendered on the server (no browser): structure, labels and state.
import { beforeAll, describe, expect, it } from 'vitest';
import type { Component } from 'svelte';
import { render } from 'svelte/server';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { ANIMS, AVATARS, CLIPART, ICONS } from '../src/lib/artlib';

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
    expect(count(body, /role="tab"/g)).toBe(6);
    expect(body).toMatch(/role="tab"[^>]*aria-selected="true"[^>]*>Icons</);
    for (const tab of ['Clipart', 'Animations', 'Avatars', 'Emoji', 'Backgrounds']) expect(body).toMatch(new RegExp(`role="tab"[^>]*aria-selected="false"[^>]*>${tab}<`));
    expect(count(body, /role="tab"[^>]*tabindex="0"/g)).toBe(1);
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

  it('keeps size, colour and alt text next to the live preview of the slide', () => {
    setArtContext({ theme: 'light', language: 'en' });
    const settings = { theme: 'light', font: 'inter', frame: 'none', layout: 'classic', pace: 'presenter' };
    const previewOf = (ref: string) => ({ slide: { id: 'a', type: 'content', title: 'Hello', image: ref }, settings });
    const { body } = render(Picker, { props: { open: true, value: 'icon:moose?color=muted', alt: 'A moose', allowDecorative: true, previewOf, onpick() {} } });
    expect(body).toContain('data-art-stage');
    expect(body).not.toContain('data-art-preview');
    expect(body).toMatch(/name="art\w+-size"/);
    expect(body).toMatch(/value="muted"[^>]*checked/);
    expect(body).toContain('value="A moose"');
    expect(body).toContain('Decorative picture (no alt text)');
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

  it('offers only the kinds a place takes', () => {
    const tabs = (place: string) => [...render(Picker, { props: { open: true, place, onpick() {} } }).body.matchAll(/role="tab"[^>]*>([^<]+)</g)].map((m) => m[1]);
    expect(tabs('slide')).toEqual(['Icons', 'Clipart', 'Animations', 'Avatars', 'Emoji', 'Backgrounds']);
    expect(tabs('board')).toEqual(['Icons', 'Clipart', 'Avatars', 'Emoji', 'Backgrounds']);
    expect(tabs('option')).toEqual(['Icons', 'Clipart', 'Avatars', 'Emoji', 'Backgrounds']);
    expect(tabs('logo')).toEqual(['Icons', 'Clipart', 'Avatars']);
    expect(tabs('background')).toEqual(['Backgrounds']);
    // A current picture the place does not take starts on the icons, unselected.
    const logo = render(Picker, { props: { open: true, place: 'logo', value: 'anim:hourglass-flip', onpick() {} } }).body;
    expect(logo).toMatch(/role="tab"[^>]*aria-selected="true"[^>]*>Icons</);
    expect(logo).not.toMatch(/role="option"[^>]*aria-selected="true"/);
  });

  it('shows animations still in the grid and playing in the preview, with replay', () => {
    const { body } = render(Picker, { props: { open: true, value: 'anim:hourglass-flip', alt: 'Hourglass', onpick() {} } });
    expect(body).toMatch(/role="tab"[^>]*aria-selected="true"[^>]*>Animations</);
    expect(count(body, /role="option"/g)).toBe(ANIMS.length);
    expect(body).toContain('>Waiting and breaks<');
    expect(body).toContain('Animations play for a few seconds and then rest');
    const preview = /data-art-preview[^]*?<img src="([^"]+)"/.exec(body)![1];
    expect(decodeURIComponent(preview)).toContain('@keyframes');
    // Grid thumbnails stand still.
    const thumbs = [...body.matchAll(/role="option"[^]*?<img src="([^"]+)"/g)].map((m) => decodeURIComponent(m[1]));
    expect(thumbs.length).toBeGreaterThan(0);
    for (const th of thumbs) expect(th).not.toContain('@keyframes');
    expect(body).toMatch(/<button class="btn" type="button">Play again</);
    expect(body).not.toMatch(/name="art\w+-color"/);
  });

  it('shows the still animation when reduced motion is asked for', async () => {
    const before = g.matchMedia;
    g.matchMedia = (q: string) => ({ matches: q.includes('reduce'), addEventListener() {}, removeEventListener() {} });
    try {
      const { body } = render(Picker, { props: { open: true, value: 'anim:hourglass-flip', alt: 'Hourglass', onpick() {} } });
      expect(body).toContain('Your device asks for reduced motion');
      expect(body).not.toContain('Play again');
      const preview = /data-art-preview[^]*?<img src="([^"]+)"/.exec(body)![1];
      expect(decodeURIComponent(preview)).not.toContain('@keyframes');
    } finally {
      g.matchMedia = before;
    }
  });

  it('lists avatars, and loads emoji when their tab opens', () => {
    const av = render(Picker, { props: { open: true, value: 'avatar:person-short-hair', alt: 'Person', onpick() {} } }).body;
    expect(av).toMatch(/role="tab"[^>]*aria-selected="true"[^>]*>Avatars</);
    expect(count(av, /role="option"/g)).toBe(AVATARS.length);
    expect(av).toContain('>Patterns and shapes<');
    expect(av).toMatch(/value="m"[^>]*checked/);
    const emo = render(Picker, { props: { open: true, value: 'emoji:1f389', onpick() {} } }).body;
    expect(emo).toMatch(/role="tab"[^>]*aria-selected="true"[^>]*>Emoji</);
    expect(emo).toContain('Loading…');
    expect(emo).toContain('>Smileys and feelings<');
    expect(emo).toContain('drawn by each viewer');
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
    // Options take no animations.
    expect(readFileSync(join(__dirname, '../src/components/ImageField.svelte'), 'utf8')).toContain('place="option"');
    expect(readFileSync(join(__dirname, '../src/components/ImageOptionsEditor.svelte'), 'utf8')).toContain('place="option"');
    expect(readFileSync(join(__dirname, '../src/views/Editor.svelte'), 'utf8')).toMatch(/place=\{artFor === 'logo' \? 'logo' : pinBoard\(/);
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
    // The big screen draws every slide picture through one snippet: as it
    // is, or with its transform (FxPicture), with the alt text either way.
    const stage = readFileSync(join(src, 'components/SlideStage.svelte'), 'utf8');
    expect(stage).toContain("use:art={s.image} alt={s.image_alt ?? ''}");
    expect(stage).toContain("fx={s.image_fx} alt={s.image_alt ?? ''}");
    expect(stage).not.toMatch(/use:art=\{slide\.image\}/);
    expect((stage.match(/\{@render picture\(slide, /g) ?? []).length).toBe(4);
    const phone = readFileSync(join(src, 'views/Participant.svelte'), 'utf8');
    expect(phone).toContain("use:art={slide.image} alt={slide.image_alt ?? ''}");
    expect(phone).toContain("fx={slide.image_fx} alt={slide.image_alt ?? ''}");
  });
});
