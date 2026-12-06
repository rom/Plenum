// The emoji of the picture library: a curated list of Unicode emoji with
// names and keywords in every language (internal/art/emoji.json; the server
// accepts only these). The characters are drawn by the viewer's own emoji
// font. Loaded only when the picker's Emoji tab is opened.

import emojiData from '../../../internal/art/emoji.json';
import { buildItems, registerArt, type ArtItem, type RawArt } from './artlib';

export const EMOJI: ArtItem[] = buildItems('emoji', emojiData as unknown as RawArt[]);
registerArt(EMOJI);
