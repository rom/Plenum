import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { supported, type Lang } from '../src/lib/i18n';
import {
  ANIMS, ART_CATEGORIES, ART_SCALE, AVATARS, CLIPART, ICONS, artDataURL, artName, artSVG, artVars, categoriesOf, fold, iconColor, lookupArt, mixHex, refFor, searchArt,
  type ArtItem, type ArtPalette,
} from '../src/lib/artlib';
import { formatArtRef, isArtRef, parseArtRef } from '../src/lib/artref';
import { gridColumns, gridMove } from '../src/lib/gridnav';
import en from '../src/i18n/en.json';

const ALL = [...ICONS, ...CLIPART];
const light: ArtPalette = { primary: '#3B5BDB', accent: '#C2410C', text: '#1F2330', muted: '#5C6370', surface: '#ffffff', chart3: '#2f9e44', chart4: '#f59f00' };

// ---- A small XML reader: enough to check the library's SVG strictly. ----
type El = { name: string; attrs: Record<string, string>; children: El[] };
function parseXML(src: string): El {
  const re = /<(\/?)([a-zA-Z][\w:-]*)((?:\s+[\w:-]+="[^"<>]*")*)\s*(\/?)>|([^<]+)|(<)/g;
  const root: El = { name: '#root', attrs: {}, children: [] };
  const stack: El[] = [root];
  let m: RegExpExecArray | null;
  while ((m = re.exec(src))) {
    if (m[6]) throw new Error(`stray "<" at ${m.index}`);
    if (m[5] !== undefined) {
      if (m[5].trim()) throw new Error(`text content ${JSON.stringify(m[5].trim().slice(0, 20))}`);
      continue;
    }
    const [, close, name, attrSrc, selfClose] = m;
    if (close) {
      const top = stack.pop();
      if (!top || top.name !== name) throw new Error(`unbalanced </${name}>`);
      continue;
    }
    const attrs: Record<string, string> = {};
    for (const a of attrSrc.matchAll(/([\w:-]+)="([^"]*)"/g)) {
      if (a[1] in attrs) throw new Error(`duplicate attribute ${a[1]}`);
      attrs[a[1]] = a[2];
    }
    const el: El = { name, attrs, children: [] };
    stack[stack.length - 1].children.push(el);
    if (!selfClose) stack.push(el);
  }
  if (stack.length !== 1) throw new Error('unclosed element');
  if (root.children.length !== 1) throw new Error('one root element expected');
  return root.children[0];
}
function walk(el: El, f: (e: El) => void) {
  f(el);
  el.children.forEach((c) => walk(c, f));
}

const GEOMETRY: Record<string, string[]> = {
  svg: ['xmlns', 'viewBox'],
  g: [],
  path: ['d'],
  circle: ['cx', 'cy', 'r'],
  ellipse: ['cx', 'cy', 'rx', 'ry'],
  rect: ['x', 'y', 'width', 'height', 'rx', 'ry'],
  line: ['x1', 'y1', 'x2', 'y2'],
  polyline: ['points'],
  polygon: ['points'],
};
const PAINT = ['fill', 'stroke', 'stroke-width', 'opacity', 'stroke-linecap', 'stroke-linejoin'];
const pathChars = /^[MmLlHhVvCcSsQqTtAaZz0-9.,\s-]+$/;

describe('picture library contents', () => {
  it('has enough icons and clipart in every category', () => {
    expect(ICONS.length).toBeGreaterThanOrEqual(350);
    expect(CLIPART.length).toBeGreaterThanOrEqual(100);
    expect(categoriesOf('icon')).toEqual([...ART_CATEGORIES]);
    expect(ART_CATEGORIES).toHaveLength(22);
    for (const c of ART_CATEGORIES) expect(ICONS.filter((it) => it.cat === c).length, c).toBeGreaterThanOrEqual(10);
    expect(categoriesOf('clipart').length).toBeGreaterThanOrEqual(20);
    // Breaks have their own pictures in both kinds.
    expect(ICONS.filter((it) => it.cat === 'break').length).toBeGreaterThanOrEqual(10);
    expect(CLIPART.filter((it) => it.cat === 'break').length).toBeGreaterThanOrEqual(6);
    for (const it of CLIPART) expect(ART_CATEGORIES as readonly string[]).toContain(it.cat);
  });

  it('has unique, well-formed ids that the reference grammar accepts', () => {
    for (const items of [ICONS, CLIPART]) {
      const ids = items.map((it) => it.id);
      expect(new Set(ids).size).toBe(ids.length);
    }
    for (const it of ALL) {
      expect(it.id).toMatch(/^[a-z0-9]+(?:-[a-z0-9]+)*$/);
      expect(parseArtRef(`${it.kind}:${it.id}`)).toEqual(expect.objectContaining({ kind: it.kind, id: it.id }));
      expect(lookupArt(it.kind, it.id)).toBe(it);
    }
  });

  it('names every item in all five languages, with keywords', () => {
    for (const it of ALL)
      for (const l of supported) {
        expect(it.names[l]?.trim(), `${it.id} ${l}`).toBeTruthy();
        expect(it.keywords[l]?.trim(), `${it.id} ${l} keywords`).toBeTruthy();
        expect(it.names[l]).not.toMatch(/[<>"]/);
      }
    // Translated, not copied: few names equal the English one.
    for (const l of ['sv', 'nb', 'da', 'fi'] as Lang[]) {
      const same = ALL.filter((it) => it.names[l] === it.names.en).length;
      expect(same / ALL.length, l).toBeLessThan(0.15);
    }
    // Every category has a label in the interface.
    for (const c of ART_CATEGORIES) expect((en as Record<string, string>)['art.cat.' + c]).toBeTruthy();
  });

  it('icons are single stroke paths of plain path data', () => {
    for (const it of ICONS) {
      expect(it.path, it.id).toMatch(pathChars);
      expect(it.path!.trim()[0], it.id).toMatch(/[Mm]/);
      expect(() => parseXML(artSVG({ kind: 'icon', id: it.id, size: 'm' }, light)!)).not.toThrow();
    }
  });

  it('clipart, avatars and animations parse and use only allowed elements, attributes and colours', () => {
    const fallbacks = new Map<string, string>();
    const drawn = [...CLIPART, ...AVATARS, ...ANIMS.filter((it) => !it.base)];
    expect(drawn.length).toBeGreaterThanOrEqual(CLIPART.length + AVATARS.length + 5);
    for (const it of drawn) {
      const svg = it.svg!;
      expect(svg, it.id).toBeTruthy();
      for (const bad of [/<script/i, /href/i, /url\(/i, /javascript:/i, /<!/, /<\?/, /\son\w+=/i, /style=/i, /<style/i, /@import/i, /&/])
        expect(svg, `${it.id} ${bad}`).not.toMatch(bad);
      const root = parseXML(svg);
      expect(root.name).toBe('svg');
      expect(root.attrs.xmlns).toBe('http://www.w3.org/2000/svg');
      expect(root.attrs.viewBox).toBe('0 0 120 120');
      walk(root, (el) => {
        const allowed = GEOMETRY[el.name];
        expect(allowed, `${it.id}: <${el.name}>`).toBeDefined();
        for (const [k, v] of Object.entries(el.attrs)) {
          expect([...allowed, ...PAINT], `${it.id}: <${el.name} ${k}>`).toContain(k);
          if (k === 'fill' || k === 'stroke') {
            expect(v, `${it.id} ${k}`).toMatch(/^(none|var\(--art-[a-z0-9-]+,#[0-9a-f]{6}\))$/);
            const m = /^var\((--art-[a-z0-9-]+),(#[0-9a-f]{6})\)$/.exec(v);
            if (m) {
              // A property has the same fallback everywhere.
              expect(fallbacks.get(m[1]) ?? m[2], `${it.id} ${m[1]}`).toBe(m[2]);
              fallbacks.set(m[1], m[2]);
            }
          } else if (k === 'd') expect(v, it.id).toMatch(pathChars);
          else if (k === 'points') expect(v).toMatch(/^[0-9.,\s-]+$/);
          else if (!['xmlns', 'viewBox', 'stroke-linecap', 'stroke-linejoin'].includes(k)) expect(v, `${it.id} ${k}`).toMatch(/^-?[0-9.]+$/);
        }
      });
    }
    // The themed properties exist, and the theme replaces every one of them.
    for (const v of ['--art-1', '--art-2', '--art-soft']) expect(fallbacks.has(v)).toBe(true);
  });

  it('matches the server: the same files are embedded by internal/art', () => {
    const goSrc = readFileSync(join(__dirname, '../../internal/art/art.go'), 'utf8');
    expect(goSrc).toContain('//go:embed icons.json clipart.json clipart/*.svg avatars.json avatars/*.svg animations.json anim/*.svg emoji.json');
    const notice = readFileSync(join(__dirname, '../../internal/art/NOTICE.md'), 'utf8');
    expect(notice).toMatch(/drawn for Plenum by hand/);
  });
});

describe('library search', () => {
  const ids = (items: ArtItem[]) => items.map((it) => it.id);

  it('folds case, accents and Nordic letters', () => {
    expect(fold('Älg Ø Æble Hämähäkki')).toBe('alg o aeble hamahakki');
  });

  it('finds items by name in every language, accent-insensitive', () => {
    for (const [q, l] of [['moose', 'en'], ['älg', 'sv'], ['alg', 'sv'], ['elg', 'nb'], ['elg', 'da'], ['hirvi', 'fi']] as [string, Lang][])
      expect(ids(searchArt(ICONS, q, l))[0], `${q} (${l})`).toBe('moose');
    // Any language matches, whatever the interface language.
    expect(ids(searchArt(ICONS, 'hirvi', 'en'))).toContain('moose');
    expect(ids(searchArt(CLIPART, 'kaffe', 'da'))).toContain('coffee');
  });

  it('ranks the own language and the name first, needs every word', () => {
    const r = searchArt(ICONS, 'heart', 'en');
    expect(r[0].id).toBe('heart');
    expect(searchArt(ICONS, 'heart zzzz', 'en')).toEqual([]);
    expect(searchArt(ICONS, 'qqqqq', 'sv')).toEqual([]);
    const two = searchArt(CLIPART, 'team high', 'en');
    expect(ids(two)).toContain('team-highfive');
  });

  it('filters by category and keeps library order without a query', () => {
    const nordic = searchArt(ICONS, '', 'fi', 'nordic');
    expect(nordic.length).toBeGreaterThanOrEqual(10);
    expect(nordic.every((it) => it.cat === 'nordic')).toBe(true);
    expect(searchArt(ICONS, '  ', 'en')).toEqual(ICONS);
    expect(searchArt(ICONS, 'moose', 'en', 'food')).toEqual([]);
  });

  it('gives localised names, falling back to English', () => {
    const moose = lookupArt('icon', 'moose')!;
    expect(artName(moose, 'fi')).toBe(moose.names.fi);
    expect(artName(moose, 'de')).toBe(moose.names.en);
  });
});

describe('library references', () => {
  const good = [
    ['icon:rocket', { kind: 'icon', id: 'rocket', color: 'primary', size: 'm' }],
    ['icon:rocket?color=accent&size=l', { kind: 'icon', id: 'rocket', color: 'accent', size: 'l' }],
    ['icon:heart?color=a1b2c3', { kind: 'icon', id: 'heart', color: 'a1b2c3', size: 'm' }],
    ['icon:x?size=s', { kind: 'icon', id: 'x', color: 'primary', size: 's' }],
    ['clipart:team-highfive', { kind: 'clipart', id: 'team-highfive', size: 'm' }],
    ['clipart:sun?size=l', { kind: 'clipart', id: 'sun', size: 'l' }],
    ['avatar:person-short-hair?size=s', { kind: 'avatar', id: 'person-short-hair', size: 's' }],
    ['anim:hourglass-flip', { kind: 'anim', id: 'hourglass-flip', size: 'm' }],
    ['emoji:1f600', { kind: 'emoji', id: '1f600', size: 'm' }],
    ['emoji:2764-fe0f?size=l', { kind: 'emoji', id: '2764-fe0f', size: 'l' }],
  ] as const;
  const bad = [
    '', 'icon', 'icon:', 'Icon:rocket', 'emoji:x', 'icon:Rocket', 'icon:-a', 'icon:a--b', 'icon:a b', 'icon:' + 'a'.repeat(41),
    'icon:rocket?', 'icon:rocket?color', 'icon:rocket?color=primary', 'icon:rocket?size=m', 'icon:rocket?size=l&color=accent',
    'icon:rocket?color=accent&color=text', 'icon:rocket?color=ABCDEF', 'icon:rocket?color=#abcdef', 'icon:rocket?color=red',
    'icon:rocket?x=1', 'clipart:sun?color=accent', 'icon:rocket#x', 'icon:rocket?size=l&size=s', 'emoji:1f600?color=accent', 'emoji:d800', 'emoji:110000', 'emoji:1', 'emoji:1F600', 'avatar:x?color=text', 'anim:spin?color=accent', 'sound:bell', 'icon:' + 'a'.repeat(30) + '?color=abcdef&size=l&x=' + 'y'.repeat(30),
  ];

  it('parses the canonical grammar (as internal/art)', () => {
    for (const [s, want] of good) {
      expect(parseArtRef(s), s).toEqual(want);
      expect(formatArtRef(parseArtRef(s)!), s).toBe(s);
    }
    for (const s of bad) expect(parseArtRef(s), s).toBeNull();
    expect(isArtRef('icon:anything')).toBe(true);
    expect(isArtRef('/media/abc')).toBe(false);
    expect(isArtRef(undefined)).toBe(false);
  });

  it('formats canonically', () => {
    expect(formatArtRef({ kind: 'icon', id: 'star', color: '#A1B2C3', size: 'l' })).toBe('icon:star?color=a1b2c3&size=l');
    expect(formatArtRef({ kind: 'icon', id: 'star', color: 'primary', size: 'm' })).toBe('icon:star');
    expect(formatArtRef({ kind: 'icon', id: 'star', color: 'nonsense' })).toBe('icon:star');
    expect(formatArtRef({ kind: 'clipart', id: 'sun', color: 'accent', size: 's' })).toBe('clipart:sun?size=s');
    const rocket = lookupArt('icon', 'rocket')!;
    expect(refFor(rocket, 'muted', 'l')).toBe('icon:rocket?color=muted&size=l');
    expect(refFor(lookupArt('clipart', 'sun')!, 'muted', 'm')).toBe('clipart:sun');
  });

  it('every reference the library can produce is valid', () => {
    for (const it of ALL) for (const s of ['s', 'm', 'l'] as const) expect(parseArtRef(refFor(it, 'accent', s))).not.toBeNull();
  });
});

describe('drawing in the theme', () => {
  it('mixes like the server', () => {
    // internal/art TestPaletteColor: primary #3B5BDB at 20 % on white.
    expect(artVars(light)['art-soft']).toBe('#d8def8');
    expect(mixHex('#000000', '#ffffff', 0.5)).toBe('#808080');
    expect(artVars({ ...light, chart3: undefined, chart4: 'nope', surface: '' })).toEqual({ 'art-1': '#3b5bdb', 'art-2': '#c2410c', 'art-muted': '#5c6370' });
  });

  it('colours icons with theme tokens or a custom colour', () => {
    expect(iconColor('primary', light)).toBe('#3b5bdb');
    expect(iconColor(undefined, light)).toBe('#3b5bdb');
    expect(iconColor('accent', light)).toBe('#c2410c');
    expect(iconColor('text', light)).toBe('#1f2330');
    expect(iconColor('muted', light)).toBe('#5c6370');
    expect(iconColor('0a7c86', light)).toBe('#0a7c86');
    expect(iconColor('primary', { ...light, primary: 'var(--x)' })).toBe('#3b5bdb');
    const svg = artSVG({ kind: 'icon', id: 'rocket', color: 'accent', size: 'l' }, light)!;
    expect(svg).toContain('stroke="#c2410c"');
    expect(svg).toContain('viewBox="0 0 24 24"');
    expect(svg).toContain(lookupArt('icon', 'rocket')!.path!);
  });

  it('fills clipart with the theme and keeps fixed colours', () => {
    const dark: ArtPalette = { primary: '#91A7FF', accent: '#FFA94D', text: '#F1F3F5', muted: '#ADB5BD', surface: '#1E2233', chart3: '#69DB7C', chart4: '#FFD43B' };
    for (const it of CLIPART) {
      const svg = artSVG({ kind: 'clipart', id: it.id, size: 'l' }, dark)!;
      expect(svg).not.toContain('var(');
      expect(() => parseXML(svg)).not.toThrow();
    }
    const svg = artSVG({ kind: 'clipart', id: 'team-highfive', size: 'm' }, dark)!;
    expect(svg).toContain('#91a7ff');
    expect(svg).toContain('#343a40'); // --art-dark keeps its fallback
    expect(svg).not.toContain('#3b5bdb');
  });

  it('leaves room around smaller pictures', () => {
    expect(ART_SCALE).toEqual({ s: 0.5, m: 0.75, l: 1 });
    expect(artSVG({ kind: 'icon', id: 'star', size: 's' }, light)).toContain('viewBox="-12 -12 48 48"');
    expect(artSVG({ kind: 'clipart', id: 'sun', size: 's' }, light)).toContain('viewBox="-60 -60 240 240"');
    expect(artSVG({ kind: 'icon', id: 'star', size: 'm' }, light)).toContain('viewBox="-4 -4 32 32"');
  });

  it('returns data URLs and nothing for unknown items', () => {
    const url = artDataURL({ kind: 'icon', id: 'star', size: 'm' }, light)!;
    expect(url.startsWith('data:image/svg+xml;charset=utf-8,%3Csvg')).toBe(true);
    expect(decodeURIComponent(url.slice(url.indexOf(',') + 1))).toContain('<path d=');
    expect(artSVG({ kind: 'icon', id: 'no-such-icon', size: 'm' }, light)).toBeNull();
    expect(artDataURL({ kind: 'clipart', id: 'no-such', size: 'm' }, light)).toBeNull();
  });
});

describe('grid keyboard navigation', () => {
  it('moves by cell, row, page and to the ends', () => {
    expect(gridMove(0, 'ArrowRight', 4, 10)).toBe(1);
    expect(gridMove(9, 'ArrowRight', 4, 10)).toBe(9);
    expect(gridMove(0, 'ArrowLeft', 4, 10)).toBe(0);
    expect(gridMove(5, 'ArrowLeft', 4, 10)).toBe(4);
    expect(gridMove(5, 'ArrowDown', 4, 10)).toBe(9);
    expect(gridMove(7, 'ArrowDown', 4, 10)).toBe(7);
    expect(gridMove(5, 'ArrowUp', 4, 10)).toBe(1);
    expect(gridMove(2, 'ArrowUp', 4, 10)).toBe(2);
    expect(gridMove(5, 'Home', 4, 10)).toBe(0);
    expect(gridMove(5, 'End', 4, 10)).toBe(9);
    expect(gridMove(0, 'PageDown', 2, 10)).toBe(6);
    expect(gridMove(9, 'PageUp', 2, 10)).toBe(3);
    expect(gridMove(0, 'PageDown', 4, 10)).toBe(9);
    expect(gridMove(3, 'PageUp', 4, 10)).toBe(0);
    expect(gridMove(50, 'ArrowLeft', 0, 10)).toBe(8);
    expect(gridMove(0, 'a', 4, 10)).toBeNull();
    expect(gridMove(0, 'ArrowRight', 4, 0)).toBeNull();
  });

  it('counts grid columns', () => {
    expect(gridColumns('88px 88px 88px')).toBe(3);
    expect(gridColumns('repeat(2, 1fr) 10px')).toBe(2);
    expect(gridColumns('none')).toBe(1);
    expect(gridColumns('')).toBe(1);
  });
});
