// The `use:art` action shows any picture reference in an <img>: uploads and
// URLs as they are, library references ("icon:rocket") as SVG drawn in the
// colours of the surrounding theme (the --primary, --accent, … custom
// properties where the image sits). The library data is loaded the first
// time a reference is shown, and the picture is redrawn when the theme of
// its container changes (theme or branding switched in the editor).
// Animations play a few seconds and rest; when the viewer asks for reduced
// motion they are drawn as their still picture. Background pictures
// ("bg:…") are WebP files the server serves under /art/bg/.

import { bgURL, isArtRef, parseArtRef } from './artref';
import type { ArtPalette } from './artlib';

type Lib = typeof import('./artlib');
let libPromise: Promise<Lib> | null = null;

/** Loads the library data once. */
export function loadArtLib(): Promise<Lib> {
  libPromise ??= import('./artlib');
  return libPromise;
}

/** Converts a computed colour (#rgb, #rrggbb, rgb()/rgba()) to #rrggbb, or ''. */
export function toHex(v: string): string {
  const s = (v ?? '').trim().toLowerCase();
  if (/^#[0-9a-f]{6}$/.test(s)) return s;
  if (/^#[0-9a-f]{3}$/.test(s)) return '#' + [...s.slice(1)].map((c) => c + c).join('');
  const m = /^rgba?\(\s*(\d+(?:\.\d+)?)[\s,]+(\d+(?:\.\d+)?)[\s,]+(\d+(?:\.\d+)?)/.exec(s);
  if (!m) return '';
  return '#' + m.slice(1, 4).map((x) => Math.min(255, Math.round(Number(x))).toString(16).padStart(2, '0')).join('');
}

/** Reads the theme palette from the custom properties visible at an element. */
export function paletteFrom(get: (name: string) => string): ArtPalette {
  const c = (n: string) => toHex(get(n));
  return {
    primary: c('--primary') || '#3b5bdb',
    accent: c('--accent') || c('--primary') || '#e8590c',
    text: c('--text') || '#1f2330',
    muted: c('--muted') || '#5c6370',
    surface: c('--surface') || '#ffffff',
    chart3: c('--chart-3') || undefined,
    chart4: c('--chart-4') || undefined,
  };
}

/** The palette of the theme an element is shown in. */
export function paletteAt(el: Element): ArtPalette {
  const cs = getComputedStyle(el);
  return paletteFrom((n) => cs.getPropertyValue(n));
}

/** Whether the viewer asks for reduced motion. */
export function reducedMotion(): boolean {
  return typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
}

const THEME_ATTRS = ['data-theme', 'style', 'class'];

/** Svelte action: `<img use:art={src} alt=…>`. */
export function art(node: HTMLImageElement, src: string | undefined | null) {
  let current = src;
  let observer: MutationObserver | null = null;
  let token = 0;
  let lastURL = '';

  function unobserve() {
    observer?.disconnect();
    observer = null;
  }

  async function draw() {
    const mine = ++token;
    const ref = parseArtRef(current);
    if (!ref) {
      node.removeAttribute('src');
      return;
    }
    const lib = await loadArtLib();
    if (mine !== token) return;
    const url = lib.artDataURL(ref, paletteAt(node), { still: reducedMotion() });
    if (!url) {
      node.removeAttribute('src');
    } else if (url !== lastURL) {
      lastURL = url;
      node.setAttribute('src', url);
    }
  }

  function apply() {
    token++;
    lastURL = '';
    if (!isArtRef(current)) {
      unobserve();
      node.removeAttribute('data-art');
      if (current) node.setAttribute('src', current);
      else node.removeAttribute('src');
      return;
    }
    node.setAttribute('data-art', current.slice(0, current.indexOf(':')));
    const ref = parseArtRef(current);
    if (ref?.kind === 'bg') {
      // A background picture is a file of its own, the same in every theme.
      unobserve();
      lastURL = bgURL(ref.id);
      node.setAttribute('src', lastURL);
      return;
    }
    if (!observer && typeof MutationObserver !== 'undefined') {
      observer = new MutationObserver(() => void draw());
      const themed = node.closest('[data-theme]');
      if (themed) observer.observe(themed, { attributes: true, attributeFilter: THEME_ATTRS });
      if (themed !== document.documentElement) observer.observe(document.documentElement, { attributes: true, attributeFilter: THEME_ATTRS });
    }
    void draw();
  }

  apply();
  return {
    update(next: string | undefined | null) {
      if (next === current) return;
      current = next;
      apply();
    },
    destroy() {
      token++;
      unobserve();
    },
  };
}
