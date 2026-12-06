// Picture tools: the transformed picture (FxPicture) on the stage, phones
// and start/pause/end screens, the tools dialog and its entry points.
import { beforeAll, describe, expect, it } from 'vitest';
import type { Component } from 'svelte';
import { render } from 'svelte/server';
import { BACKGROUNDS, bgInfoOf } from '../src/lib/bglib';

const g = globalThis as Record<string, unknown>;
g.location ??= { pathname: '/', origin: 'https://plenum.test', search: '', hash: '', host: 'plenum.test' };
g.document ??= { documentElement: { lang: 'en' }, title: '', head: { appendChild() {} }, createElement: () => ({}) };
g.localStorage ??= { getItem: () => null, setItem() {}, removeItem() {} };
g.window ??= g;
g.addEventListener ??= () => {};
g.removeEventListener ??= () => {};
g.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

const first = BACKGROUNDS[0];
const bg = 'bg:' + first.id;
const settings = { theme: 'midnight', font: 'inter', frame: 'none', layout: 'classic', pace: 'presenter' };

describe('picture tools', () => {
  let Fx: Component<any>;
  let Editor: Component<any>;
  let Field: Component<any>;
  let Stage: Component<any>;
  let Special: Component<any>;
  beforeAll(async () => {
    Fx = (await import('../src/components/FxPicture.svelte')).default;
    Editor = (await import('../src/components/PictureEditor.svelte')).default;
    Field = (await import('../src/components/BackgroundField.svelte')).default;
    Stage = (await import('../src/components/SlideStage.svelte')).default;
    Special = (await import('../src/components/SpecialScreen.svelte')).default;
    (await import('../src/state/i18n.svelte')).setLang('en');
  });

  it('knows the size and brightness of library backgrounds', () => {
    expect(bgInfoOf(bg)).toMatchObject({ w: first.bg!.w, h: first.bg!.h, lo: first.bg!.lo, hi: first.bg!.hi });
    expect(bgInfoOf('bg:no-such-picture')).toBeUndefined();
    expect(bgInfoOf('/media/abcdefgh')).toBeUndefined();
    expect(bgInfoOf(undefined)).toBeUndefined();
  });

  it('draws a transformed picture: decorative or with its text alternative, tinted', () => {
    const deco = render(Fx, { props: { src: bg, fx: { tint: '#336699', tint_opacity: 0.4 }, mode: 'cover' } }).body;
    expect(deco).toContain('data-fx="cover"');
    expect(deco).toContain('aria-hidden="true"');
    expect(deco).toMatch(/class="tint[^"]*" style="background: #336699; opacity: 0.4;"/);
    // Laid out only once its place has a size: hidden until then.
    expect(deco).toContain('visibility: hidden');
    const named = render(Fx, { props: { src: bg, fx: { flip_h: true }, alt: 'A lake', size: { w: 1920, h: 1080 }, class: 'img corner' } }).body;
    expect(named).toContain('role="img"');
    expect(named).toContain('aria-label="A lake"');
    expect(named).toContain('class="fxpic img corner');
    expect(named).toContain('aspect-ratio: 1.7778');
    expect(named).not.toContain('aria-hidden');
  });

  it('puts the background under an overlay on the stage, and transformed pictures in place', () => {
    const plain = render(Stage, { props: { slide: { id: 'a', type: 'content', title: 'Hello' }, settings } }).body;
    expect(plain).not.toContain('bg-layer');
    const auto = render(Stage, { props: { slide: { id: 'a', type: 'content', title: 'Hello' }, settings: { ...settings, background: bg, background_fx: { zoom: 2 } } } }).body;
    expect(auto).toContain('data-bg-layer');
    expect(auto).toContain('has-bg');
    expect(auto).toContain('--bg-veil:0.72');
    expect(auto).toContain('data-fx="cover"');
    const own = render(Stage, {
      props: {
        slide: { id: 'a', type: 'content', title: 'Hello', background: '/media/abcdefgh', background_fx: { overlay: 0.35 }, image: 'clipart:sauna', image_fx: { rotate: 10 }, image_alt: 'Sauna' },
        settings: { ...settings, background: bg },
      },
    }).body;
    expect(own).toContain('--bg-veil:0.35');
    expect(own).toMatch(/class="fxpic img [^"]*"[^>]*role="img"[^>]*aria-label="Sauna"/);
    // Projector mode: no picture.
    const proj = render(Stage, { props: { slide: { id: 'a', type: 'content', title: 'Hello', background: bg }, settings: { ...settings, background: bg, projector_mode: true } } }).body;
    expect(proj).not.toContain('bg-layer');
    // Without a transform the picture stays a plain image.
    const untouched = render(Stage, { props: { slide: { id: 'a', type: 'content', title: 'Hello', image: 'clipart:sauna', image_alt: 'Sauna' }, settings } }).body;
    expect(untouched).not.toContain('fxpic');
  });

  it('shows the transformed picture on start, pause and end screens', () => {
    const body = render(Special, { props: { view: { kind: 'start', overlay: false, title: 'Welcome', image: 'clipart:sauna', image_alt: 'Sauna', image_fx: { saturate: -100 } } } }).body;
    expect(body).toContain('class="fxpic pic');
  });

  it('opens the tools from the background field, and marks an edited picture', () => {
    const previewOf = () => ({ settings });
    const field = render(Field, { props: { label: 'Background image', value: bg, fx: { zoom: 2 }, onchange() {}, onfx() {}, previewOf } }).body;
    expect(field).toContain('Edit picture<span class="sr-only">: Background image</span>');
    expect(field).toContain('aria-haspopup="dialog"');
    expect(field).toContain('>edited<');
    // No tools without a picture, for "no picture", or without a way to store them.
    expect(render(Field, { props: { label: 'B', value: '', onchange() {}, onfx() {}, previewOf } }).body).not.toContain('Edit picture');
    expect(render(Field, { props: { label: 'B', value: 'none', allowNone: true, onchange() {}, onfx() {}, previewOf } }).body).not.toContain('Edit picture');
    expect(render(Field, { props: { label: 'B', value: bg, onchange() {} } }).body).not.toContain('Edit picture');
  });

  it('labels every tool, with numeric fields, the preview and the contrast', () => {
    const previewOf = (ref: string, fx?: object) => ({ slide: { id: 'a', type: 'content', title: 'Hello', background: ref, background_fx: fx }, settings, code: '123456', title: 'Deck' });
    const body = render(Editor, { props: { open: true, src: bg, fx: { flip_h: true, crop: { x: 0.1, y: 0.2, w: 0.5, h: 0.5, aspect: '1:1' }, overlay: 0.5 }, background: true, previewOf, onapply() {} } }).body;
    expect(body).toContain('Background picture tools');
    for (const legend of ['Turn and mirror', 'Zoom and position', 'Crop', 'Colours and blur', 'Readability']) expect(body).toMatch(new RegExp(`<legend[^>]*>${legend}</legend>`));
    for (const b of ['Rotate left 90°', 'Rotate right 90°']) expect(body).toContain(b);
    expect(body).toMatch(/aria-pressed="true"[^>]*>Mirror horizontally/);
    expect(body).toMatch(/aria-pressed="false"[^>]*>Mirror vertically/);
    // Every slider has a label and a numeric twin.
    const ranges = [...body.matchAll(/<input id="([^"]+)" type="range"/g)].map((m) => m[1]);
    expect(ranges.length).toBe(9);
    for (const id of ranges) expect(body).toContain(`for="${id}"`);
    for (const l of ['Fine rotation', 'Zoom', 'Horizontal position', 'Vertical position', 'Brightness', 'Contrast', 'Saturation', 'Blur', 'Overlay strength']) expect(body).toContain(`aria-label="${l} (number)"`);
    // The crop as numbers, in percent.
    for (const [l, v] of [['Left', '10'], ['Top', '20'], ['Width', '50'], ['Height', '50']]) expect(body).toMatch(new RegExp(`${l}<span class="numwrap[^"]*"><input[^>]*value="${v}"`));
    expect(body).toContain('<option value="1:1" selected="">');
    expect(body).toContain('Show the whole picture');
    // The overlay: automatic or chosen (here 50 %).
    expect(body).toMatch(/type="radio"[^>]*checked[^>]*\/?>Choose the strength/);
    // The preview: the slide on the big screen and a phone, with the picture's overlay.
    expect(body).toContain('Preview: the slide on the big screen and on a phone');
    expect((body.match(/data-bg-layer/g) ?? []).length).toBe(2);
    expect(body).toContain('--bg-veil:0.5');
    expect(body).toContain('role="status" data-contrast');
    expect(body).toContain('Undo all edits');
    expect(body).toContain('>Apply<');
    // A slide picture has no overlay.
    const pic = render(Editor, { props: { open: true, src: 'clipart:sauna', previewOf: () => ({ settings }), onapply() {} } }).body;
    expect(pic).toContain('Picture tools');
    expect(pic).not.toContain('Readability');
    expect(pic).not.toContain('data-contrast');
  });
});
