// The built-in picture library: stroke icons and flat clipart, hand-written
// SVG shared with the server (internal/art, see its NOTICE.md). This module
// holds the data, so import it lazily (artimg.ts and the picker do) to keep
// it out of the first download on phones.

import iconData from '../../../internal/art/icons.json';
import clipartData from '../../../internal/art/clipart.json';
import type { Lang } from './i18n';
import { supported } from './i18n';
import { formatArtRef, type ArtKind, type ArtRef, type ArtSize } from './artref';

type Raw = { id: string; cat: string; d?: string } & Record<Lang, [string, string]>;

const svgFiles = import.meta.glob<string>('../../../internal/art/clipart/*.svg', { query: '?raw', import: 'default', eager: true });

export interface ArtItem {
  kind: ArtKind;
  id: string;
  cat: string;
  names: Record<Lang, string>;
  keywords: Record<Lang, string>;
  /** Stroke path of an icon (24×24 view box). */
  path?: string;
  /** SVG document of an illustration, colours as var(--art-…, #fallback). */
  svg?: string;
}

/** Categories in display order (as internal/art.Categories). */
export const ART_CATEGORIES = [
  'people', 'communication', 'business', 'education', 'science', 'nature', 'weather', 'food',
  'travel', 'sports', 'celebration', 'technology', 'health', 'shapes', 'emotions', 'nordic',
  'break', 'animals', 'office', 'arts', 'games', 'home',
] as const;

function build(kind: ArtKind, raw: Raw[]): ArtItem[] {
  return raw.map((r) => {
    const it: ArtItem = { kind, id: r.id, cat: r.cat, names: {} as Record<Lang, string>, keywords: {} as Record<Lang, string> };
    for (const l of supported) {
      it.names[l] = r[l][0];
      it.keywords[l] = r[l][1];
    }
    if (kind === 'icon') it.path = r.d;
    else it.svg = svgFiles[`../../../internal/art/clipart/${r.id}.svg`]?.trim();
    return it;
  });
}

export const ICONS: ArtItem[] = build('icon', iconData as unknown as Raw[]);
export const CLIPART: ArtItem[] = build('clipart', clipartData as unknown as Raw[]);

const byKey = new Map<string, ArtItem>([...ICONS, ...CLIPART].map((it) => [`${it.kind}:${it.id}`, it]));

/** The item a parsed reference names, or undefined. */
export function lookupArt(kind: ArtKind, id: string): ArtItem | undefined {
  return byKey.get(`${kind}:${id}`);
}

/** Categories that have items of a kind, in display order. */
export function categoriesOf(kind: ArtKind): string[] {
  const items = kind === 'icon' ? ICONS : CLIPART;
  return ART_CATEGORIES.filter((c) => items.some((it) => it.cat === c));
}

// ---------- search ----------

/** Folds text for matching: lower case, accents and Nordic letters as base letters (ö ø → o, å ä → a, æ → ae). */
export function fold(s: string): string {
  return s
    .toLowerCase()
    .replace(/æ/g, 'ae')
    .replace(/ø/g, 'o')
    .replace(/œ/g, 'oe')
    .replace(/ß/g, 'ss')
    .normalize('NFD')
    .replace(/\p{M}/gu, '');
}

interface Folded {
  names: Record<string, string>;
  keywords: Record<string, string>;
  all: string;
}
const folded = new WeakMap<ArtItem, Folded>();

function foldedOf(it: ArtItem): Folded {
  let f = folded.get(it);
  if (!f) {
    const names: Record<string, string> = {};
    const keywords: Record<string, string> = {};
    for (const l of supported) {
      names[l] = fold(it.names[l]);
      keywords[l] = fold(it.keywords[l]);
    }
    f = { names, keywords, all: [it.id.replace(/-/g, ' '), ...Object.values(names), ...Object.values(keywords)].join(' ') };
    folded.set(it, f);
  }
  return f;
}

const startsWord = (text: string, tok: string) => text.startsWith(tok) || text.includes(' ' + tok) || text.includes('-' + tok);

function tokenScore(f: Folded, tok: string, lang: Lang): number {
  const name = f.names[lang];
  if (name === tok) return 100;
  if (startsWord(name, tok)) return 60;
  if (name.includes(tok)) return 40;
  if (startsWord(f.keywords[lang], tok)) return 30;
  if (f.keywords[lang].includes(tok)) return 20;
  if (startsWord(f.all, tok)) return 12;
  if (f.all.includes(tok)) return 8;
  return 0;
}

/**
 * Searches items by name and keywords in every language (the user's own
 * ranked first), ignoring case and accents; every word must match. An
 * empty query keeps the library order. category narrows to one category.
 */
export function searchArt(items: ArtItem[], query: string, lang: Lang, category = ''): ArtItem[] {
  const pool = category ? items.filter((it) => it.cat === category) : items;
  const toks = fold(query).split(/[\s,]+/).filter(Boolean);
  if (!toks.length) return pool;
  const scored: { it: ArtItem; s: number }[] = [];
  for (const it of pool) {
    const f = foldedOf(it);
    let s = 0;
    for (const tok of toks) {
      const ts = tokenScore(f, tok, lang);
      if (!ts) {
        s = 0;
        break;
      }
      s += ts;
    }
    if (s) scored.push({ it, s });
  }
  return scored.sort((a, b) => b.s - a.s || a.it.names[lang].localeCompare(b.it.names[lang], lang)).map((x) => x.it);
}

// ---------- drawing ----------

/** The theme colours a picture is drawn in (#rrggbb). */
export interface ArtPalette {
  primary: string;
  accent: string;
  text: string;
  muted: string;
  surface: string;
  chart3?: string;
  chart4?: string;
}

const hex6 = /^#[0-9a-f]{6}$/i;
const FALLBACK = '#3b5bdb';

/** Blends share of a into b, as internal/art mix. */
export function mixHex(a: string, b: string, share: number): string {
  const p = (c: string, i: number) => parseInt(c.slice(1 + 2 * i, 3 + 2 * i), 16);
  let out = '#';
  for (let i = 0; i < 3; i++) out += Math.round(p(a, i) * share + p(b, i) * (1 - share)).toString(16).padStart(2, '0');
  return out;
}

/** Values of the themed custom properties of illustrations (as internal/art Palette.vars). */
export function artVars(p: ArtPalette): Record<string, string> {
  const m: Record<string, string> = {};
  const set = (k: string, v: string | undefined) => {
    if (v && hex6.test(v)) m[k] = v.toLowerCase();
  };
  set('art-1', p.primary);
  set('art-2', p.accent);
  set('art-3', p.chart3);
  set('art-4', p.chart4);
  set('art-muted', p.muted);
  if (hex6.test(p.primary) && hex6.test(p.surface)) m['art-soft'] = mixHex(p.primary, p.surface, 0.2);
  return m;
}

/** The colour of an icon: a theme token or a hex colour without "#". */
export function iconColor(color: string | undefined, p: ArtPalette): string {
  let c = ({ primary: p.primary, accent: p.accent, text: p.text, muted: p.muted } as Record<string, string>)[color ?? 'primary'];
  if (color && /^[0-9a-f]{6}$/.test(color)) c = '#' + color;
  return c && hex6.test(c) ? c.toLowerCase() : FALLBACK;
}

/** Share of its box a picture fills at each size. */
export const ART_SCALE: Record<ArtSize, number> = { s: 0.5, m: 0.75, l: 1 };

function viewBox(edge: number, size: ArtSize): string {
  const w = edge / ART_SCALE[size];
  const o = (edge - w) / 2;
  const n = (x: number) => String(Math.round(x * 1000) / 1000);
  return `${n(o)} ${n(o)} ${n(w)} ${n(w)}`;
}

// An intrinsic size, so an image sized "auto" (pin boards) is not drawn at
// the browser's 150-pixel default; CSS scales it like a photo.
const PX = 'width="512" height="512"';

/** Drops the characters that could end an attribute or start markup (never in the library's paths). */
const attr = (s: string) => s.replace(/[&<>"']/g, '');

/**
 * Returns the picture of a reference as a standalone SVG document in the
 * palette's colours, with its size as margin, or null for an unknown item.
 */
export function artSVG(ref: ArtRef, p: ArtPalette): string | null {
  const it = lookupArt(ref.kind, ref.id);
  if (!it) return null;
  if (it.kind === 'icon') {
    return `<svg xmlns="http://www.w3.org/2000/svg" ${PX} viewBox="${viewBox(24, ref.size)}" fill="none" stroke="${iconColor(ref.color, p)}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="${attr(it.path ?? '')}"/></svg>`;
  }
  const vars = artVars(p);
  return (it.svg ?? '')
    .replace('viewBox="0 0 120 120"', `${PX} viewBox="${viewBox(120, ref.size)}"`)
    .replace(/var\(--([a-z0-9-]+),\s*(#[0-9a-fA-F]{6})\)/g, (_, name: string, fb: string) => vars[name] ?? fb.toLowerCase());
}

/** The picture as a data: URL for an img element (allowed by the CSP). */
export function artDataURL(ref: ArtRef, p: ArtPalette): string | null {
  const svg = artSVG(ref, p);
  return svg ? 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg) : null;
}

/** Localised name of an item (the default alt text). */
export function artName(it: ArtItem, lang: string): string {
  return it.names[(supported as readonly string[]).includes(lang) ? (lang as Lang) : 'en'];
}

/** The reference for an item with the chosen options. */
export function refFor(it: ArtItem, color: string, size: ArtSize): string {
  return formatArtRef({ kind: it.kind, id: it.id, color: it.kind === 'icon' ? color : undefined, size });
}
