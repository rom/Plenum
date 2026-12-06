// The background pictures of the library: abstract artwork and photographs
// added by the owner (internal/art/backgrounds, see its NOTICE.md). The
// server embeds WebP versions made by scripts/backgrounds.py and serves
// them under /art/bg/ (bgURL); this module holds the manifest with names
// and keywords in every language, so load it lazily (the picker does).

import data from '../../../internal/art/backgrounds.json';
import { buildItems, registerArt, type ArtItem, type RawArt } from './artlib';

export const BACKGROUNDS: ArtItem[] = buildItems('bg', data as unknown as RawArt[]);
registerArt(BACKGROUNDS);

/** The groups of background pictures, for the picker's filter. */
export const BG_GROUPS = ['abstract', 'photo'] as const;
export type BgGroup = (typeof BG_GROUPS)[number];

/** The pictures of a group ('' for all). */
export function backgroundsOf(group: BgGroup | '' = ''): ArtItem[] {
  return group ? BACKGROUNDS.filter((it) => it.bg?.group === group) : BACKGROUNDS;
}

/** The size and brightness of a background picture of the library, from a bg: reference. */
export function bgInfoOf(ref: string | undefined | null): ArtItem['bg'] | undefined {
  if (!ref?.startsWith('bg:')) return undefined;
  const id = ref.slice(3);
  return BACKGROUNDS.find((it) => it.id === id)?.bg;
}
