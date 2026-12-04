// References to pictures of the built-in library ("icon:rocket",
// "clipart:team-highfive?size=l"), stored where an image URL would be. The
// grammar mirrors internal/art/ref.go exactly, so a reference is one
// canonical string: kind ":" id, then optionally "?color=…" (icons only:
// primary, accent, text, muted or six lowercase hex digits) and "&size=…"
// (s or l). Defaults (colour primary, size m) are left out.

export type ArtKind = 'icon' | 'clipart';
export type ArtColorToken = 'primary' | 'accent' | 'text' | 'muted';
export type ArtSize = 's' | 'm' | 'l';

export const ART_KINDS: ArtKind[] = ['icon', 'clipart'];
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
const idRe = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const hexRe = /^[0-9a-f]{6}$/;

/** Reports whether s uses a library scheme (valid or not). */
export function isArtRef(s: string | undefined | null): s is string {
  return typeof s === 'string' && (s.startsWith('icon:') || s.startsWith('clipart:'));
}

/** Parses a reference without checking that the item exists. */
export function parseArtRef(s: string | undefined | null): ArtRef | null {
  if (!isArtRef(s) || s.length > MAX_REF) return null;
  const colon = s.indexOf(':');
  const kind = s.slice(0, colon) as ArtKind;
  const rest = s.slice(colon + 1);
  const q = rest.indexOf('?');
  const id = q < 0 ? rest : rest.slice(0, q);
  if (id.length > 40 || !idRe.test(id)) return null;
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
      if (seen >= 2 || v === DEFAULT_SIZE || !(ART_SIZES as string[]).includes(v)) return null;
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
  if (r.size && r.size !== DEFAULT_SIZE) params.push('size=' + r.size);
  return `${r.kind}:${r.id}${params.length ? '?' + params.join('&') : ''}`;
}
