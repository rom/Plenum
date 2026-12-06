import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { art, loadArtLib, paletteAt, paletteFrom, reducedMotion, toHex } from '../src/lib/artimg';

// A minimal <img> and the browser APIs the action uses.
class FakeImg {
  attrs = new Map<string, string>();
  themed: unknown = null;
  setAttribute(k: string, v: string) {
    this.attrs.set(k, v);
  }
  removeAttribute(k: string) {
    this.attrs.delete(k);
  }
  getAttribute(k: string) {
    return this.attrs.get(k) ?? null;
  }
  closest() {
    return this.themed;
  }
}

let vars: Record<string, string>;
let observers: { cb: () => void; targets: unknown[]; disconnected: boolean }[];
const g = globalThis as Record<string, unknown>;

beforeEach(() => {
  vars = { '--primary': '#3B5BDB', '--accent': 'rgb(194, 65, 12)', '--text': '#123', '--muted': ' #5c6370 ', '--surface': '#fff', '--chart-3': '', '--chart-4': '#f59f00' };
  observers = [];
  g.getComputedStyle = () => ({ getPropertyValue: (n: string) => vars[n] ?? '' });
  g.document = { documentElement: { tag: 'html' } };
  g.MutationObserver = class {
    rec: { cb: () => void; targets: unknown[]; disconnected: boolean };
    constructor(cb: () => void) {
      this.rec = { cb, targets: [], disconnected: false };
      observers.push(this.rec);
    }
    observe(t: unknown) {
      this.rec.targets.push(t);
    }
    disconnect() {
      this.rec.disconnected = true;
    }
  };
});
afterEach(() => {
  delete g.getComputedStyle;
  delete g.MutationObserver;
  delete g.document;
});

const settle = async () => {
  await loadArtLib();
  for (let i = 0; i < 5; i++) await Promise.resolve();
};
const svgOf = (img: FakeImg) => decodeURIComponent((img.getAttribute('src') ?? '').split(',')[1] ?? '');

describe('theme colours', () => {
  it('converts computed colours', () => {
    expect(toHex('#ABCDEF')).toBe('#abcdef');
    expect(toHex(' #abc ')).toBe('#aabbcc');
    expect(toHex('rgb(255, 0, 16)')).toBe('#ff0010');
    expect(toHex('rgba(1 2 3 / 0.5)')).toBe('#010203');
    expect(toHex('rgb(300, 0, 0)')).toBe('#ff0000');
    expect(toHex('var(--x)')).toBe('');
    expect(toHex(undefined as never)).toBe('');
  });

  it('reads the palette and falls back where a token is missing', () => {
    const p = paletteFrom((n) => vars[n] ?? '');
    expect(p).toEqual({ primary: '#3b5bdb', accent: '#c2410c', text: '#112233', muted: '#5c6370', surface: '#ffffff', chart3: undefined, chart4: '#f59f00' });
    const empty = paletteFrom(() => '');
    expect(empty.primary).toBe('#3b5bdb');
    expect(empty.accent).toBe('#e8590c');
    expect(paletteFrom((n) => (n === '--primary' ? '#000000' : '')).accent).toBe('#000000');
    expect(paletteAt({} as Element).primary).toBe('#3b5bdb');
  });
});

describe('use:art', () => {
  it('passes uploads and URLs through unchanged', () => {
    const img = new FakeImg();
    const a = art(img as unknown as HTMLImageElement, '/media/abc');
    expect(img.getAttribute('src')).toBe('/media/abc');
    expect(img.getAttribute('data-art')).toBeNull();
    a.update('https://example.com/x.png');
    expect(img.getAttribute('src')).toBe('https://example.com/x.png');
    a.update(undefined);
    expect(img.getAttribute('src')).toBeNull();
    a.destroy();
    expect(observers).toHaveLength(0);
  });

  it('draws library references in the theme and follows theme changes', async () => {
    const img = new FakeImg();
    const stage = { tag: 'stage' };
    img.themed = stage;
    const a = art(img as unknown as HTMLImageElement, 'icon:rocket?color=accent');
    expect(img.getAttribute('data-art')).toBe('icon');
    await settle();
    expect(img.getAttribute('src')).toMatch(/^data:image\/svg\+xml/);
    expect(svgOf(img)).toContain('stroke="#c2410c"');
    expect(observers).toHaveLength(1);
    expect(observers[0].targets).toEqual([stage, g.document && (g.document as { documentElement: unknown }).documentElement]);

    // The presenter switches the accent colour: the picture is redrawn.
    vars['--accent'] = '#0a7c86';
    observers[0].cb();
    await settle();
    expect(svgOf(img)).toContain('stroke="#0a7c86"');
    // Unchanged colours keep the same picture.
    const before = img.getAttribute('src');
    observers[0].cb();
    await settle();
    expect(img.getAttribute('src')).toBe(before);

    a.update('clipart:sun?size=l');
    await settle();
    expect(img.getAttribute('data-art')).toBe('clipart');
    expect(svgOf(img)).toContain('viewBox="0 0 120 120"');
    expect(svgOf(img)).toContain('stroke="#f59f00"') // --art-4 is the theme's fourth chart colour;

    a.update('clipart:sun?size=l'); // same value: nothing to do
    a.update('/media/xyz');
    expect(img.getAttribute('data-art')).toBeNull();
    expect(img.getAttribute('src')).toBe('/media/xyz');
    expect(observers[0].disconnected).toBe(true);
    a.destroy();
  });

  it('plays animations, or shows their still picture when reduced motion is asked for', async () => {
    expect(reducedMotion()).toBe(false); // no matchMedia: motion allowed
    const img = new FakeImg();
    art(img as unknown as HTMLImageElement, 'anim:hourglass-flip');
    expect(img.getAttribute('data-art')).toBe('anim');
    await settle();
    expect(svgOf(img)).toContain('@keyframes');
    expect(svgOf(img)).toContain('prefers-reduced-motion');

    g.matchMedia = (q: string) => ({ matches: q === '(prefers-reduced-motion: reduce)' });
    try {
      expect(reducedMotion()).toBe(true);
      const still = new FakeImg();
      art(still as unknown as HTMLImageElement, 'anim:hourglass-flip');
      await settle();
      expect(svgOf(still)).toMatch(/^<svg/);
      expect(svgOf(still)).not.toContain('@keyframes');
    } finally {
      delete g.matchMedia;
    }

    const emo = new FakeImg();
    art(emo as unknown as HTMLImageElement, 'emoji:1f389?size=l');
    expect(emo.getAttribute('data-art')).toBe('emoji');
    await settle();
    expect(svgOf(emo)).toContain('>\u{1f389}</text>');
  });

  it('shows nothing for broken or unknown references', async () => {
    const img = new FakeImg();
    img.setAttribute('src', 'old');
    const a = art(img as unknown as HTMLImageElement, 'icon:Rocket');
    await settle();
    expect(img.getAttribute('src')).toBeNull();
    a.update('icon:no-such-icon');
    await settle();
    expect(img.getAttribute('src')).toBeNull();
    // A themed ancestor that is the document itself is observed once.
    img.themed = (g.document as { documentElement: unknown }).documentElement;
    const b = art(img as unknown as HTMLImageElement, 'icon:star');
    expect(observers.at(-1)!.targets).toHaveLength(1);
    b.destroy();
    a.destroy();
  });

  it('ignores a drawing that finishes after the picture changed', async () => {
    const img = new FakeImg();
    const a = art(img as unknown as HTMLImageElement, 'icon:star');
    a.destroy();
    await settle();
    expect(img.getAttribute('src')).toBeNull();
  });

  it('works without MutationObserver', async () => {
    delete g.MutationObserver;
    const img = new FakeImg();
    const a = art(img as unknown as HTMLImageElement, 'icon:star');
    await settle();
    expect(img.getAttribute('src')).toMatch(/^data:/);
    a.destroy();
  });

  it('loads the library once', async () => {
    const spy = vi.fn();
    const [a, b] = await Promise.all([loadArtLib(), loadArtLib()]);
    spy(a === b);
    expect(spy).toHaveBeenCalledWith(true);
  });
});
