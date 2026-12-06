// References to pictures of the built-in library ("icon:rocket",
// "clipart:team-highfive?size=l", "anim:confetti", "avatar:robot",
// "emoji:1f389"), stored where an image URL would be. The grammar mirrors
// internal/art/ref.go exactly, so a reference is one canonical string:
// kind ":" id, then optionally "?color=…" (icons only: primary, accent,
// text, muted or six lowercase hex digits) and "&size=…" (s or l).
// Defaults (colour primary, size m) are left out. An emoji's id is its
// code points in lowercase hex joined by "-". Background pictures
// ("bg:alpine-lake-at-rose-dawn") are photos and artwork served by the
// server (bgURL); their ids may be 60 characters long and they have no size.

export type ArtKind = 'icon' | 'clipart' | 'anim' | 'avatar' | 'emoji' | 'bg';
/** Where a picture is used (internal/art Place…). */
/** Where a picture goes; 'reaction' is a reaction set (emoji only, chosen in the editor); 'background' a slide or presentation background. */
export type ArtPlace = 'slide' | 'board' | 'option' | 'logo' | 'reaction' | 'background';
export type ArtColorToken = 'primary' | 'accent' | 'text' | 'muted';
export type ArtSize = 's' | 'm' | 'l';

export const ART_KINDS: ArtKind[] = ['icon', 'clipart', 'anim', 'avatar', 'emoji', 'bg'];
export const COLOR_TOKENS: ArtColorToken[] = ['primary', 'accent', 'text', 'muted'];
export const ART_SIZES: ArtSize[] = ['s', 'm', 'l'];
export const DEFAULT_COLOR: ArtColorToken = 'primary';
export const DEFAULT_SIZE: ArtSize = 'm';

export interface ArtRef {
  kind: ArtKind;
  id: string;
  /** A colour token or six lowercase hex digits without "#" (icons; clipart has none). */
  color?: string;
  size: ArtSize;
}

const MAX_REF = 80;
const MAX_ID = 40;
const MAX_BG_ID = 60;
const idRe = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const hexRe = /^[0-9a-f]{6}$/;

/** Reports whether s uses a library scheme (valid or not). */
export function isArtRef(s: string | undefined | null): s is string {
  if (typeof s !== 'string') return false;
  const colon = s.indexOf(':');
  return colon > 0 && (ART_KINDS as string[]).includes(s.slice(0, colon));
}

/**
 * The kinds of pictures a place takes (as internal/art AllowedIn): every
 * kind on a slide; no animations on pictures that participants work on
 * (pin boards, jigsaws) or on options; the logo, which PDF and PowerPoint
 * results draw, only still artwork; backgrounds only background pictures.
 */
export function kindsFor(place: ArtPlace): ArtKind[] {
  if (place === 'slide') return [...ART_KINDS];
  if (place === 'logo') return ['icon', 'clipart', 'avatar'];
  if (place === 'reaction') return ['emoji'];
  if (place === 'background') return ['bg'];
  return ART_KINDS.filter((k) => k !== 'anim');
}

/** Parses a reference without checking that the item exists. */
export function parseArtRef(s: string | undefined | null): ArtRef | null {
  if (!isArtRef(s) || s.length > MAX_REF) return null;
  const colon = s.indexOf(':');
  const kind = s.slice(0, colon) as ArtKind;
  const rest = s.slice(colon + 1);
  const q = rest.indexOf('?');
  const id = q < 0 ? rest : rest.slice(0, q);
  if (id.length > (kind === 'bg' ? MAX_BG_ID : MAX_ID) || !idRe.test(id) || (kind === 'emoji' && !emojiChars(id))) return null;
  const ref: ArtRef = { kind, id, size: DEFAULT_SIZE };
  if (kind === 'icon') ref.color = DEFAULT_COLOR;
  if (q < 0) return ref;
  const query = rest.slice(q + 1);
  if (!query) return null;
  let seen = 0; // 1 = color, 2 = size: in this order, each once
  for (const p of query.split('&')) {
    const eq = p.indexOf('=');
    if (eq < 0) return null;
    const k = p.slice(0, eq);
    const v = p.slice(eq + 1);
    if (k === 'color') {
      if (kind !== 'icon' || seen >= 1 || v === DEFAULT_COLOR || !((COLOR_TOKENS as string[]).includes(v) || hexRe.test(v))) return null;
      ref.color = v;
      seen = 1;
    } else if (k === 'size') {
      if (kind === 'bg' || seen >= 2 || v === DEFAULT_SIZE || !(ART_SIZES as string[]).includes(v)) return null;
      ref.size = v as ArtSize;
      seen = 2;
    } else {
      return null;
    }
  }
  return ref;
}

/** Formats the canonical reference. Hex colours may be given with "#" and in any case. */
export function formatArtRef(r: { kind: ArtKind; id: string; color?: string; size?: ArtSize }): string {
  const params: string[] = [];
  let color = (r.color ?? '').toLowerCase().replace(/^#/, '');
  if (r.kind === 'icon' && color && color !== DEFAULT_COLOR) {
    if (!(COLOR_TOKENS as string[]).includes(color) && !hexRe.test(color)) color = DEFAULT_COLOR;
    if (color !== DEFAULT_COLOR) params.push('color=' + color);
  }
  if (r.size && r.size !== DEFAULT_SIZE && r.kind !== 'bg') params.push('size=' + r.size);
  return `${r.kind}:${r.id}${params.length ? '?' + params.join('&') : ''}`;
}

/** The text of an emoji id ("2764-fe0f" → "❤️"), or "" when it is not a list of code points. */
export function emojiChars(id: string): string {
  const parts = id.split('-');
  if (!parts.every((x) => /^[0-9a-f]{2,6}$/.test(x))) return '';
  const cps = parts.map((x) => parseInt(x, 16));
  if (cps.some((c) => c > 0x10ffff || (c >= 0xd800 && c <= 0xdfff))) return '';
  return String.fromCodePoint(...cps);
}

/** The URL of a background picture (served from the binary), or of its 400 px thumbnail. */
export function bgURL(id: string, thumb = false): string {
  return `/art/bg/${thumb ? 'thumb/' : ''}${encodeURIComponent(id)}.webp`;
}
