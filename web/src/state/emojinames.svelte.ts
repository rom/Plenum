// Names of the library's emoji for reactions, loaded on demand: the emoji
// library (names in every language) is only fetched when a set has an emoji
// outside the standard five, whose names are in the translations.

import { needsLibrary } from '../lib/reactions';

const names = $state<{ lookup: ((id: string, lang: string) => string | undefined) | null }>({ lookup: null });
let loading = false;

/** Loads the emoji names if the set needs them. */
export function ensureEmojiNames(set: readonly string[] | undefined): void {
  if (names.lookup || loading || !needsLibrary(set)) return;
  loading = true;
  Promise.all([import('../lib/emojilib'), import('../lib/artlib')]).then(
    ([, lib]) => {
      names.lookup = (id, lang) => {
        const it = lib.lookupArt('emoji', id);
        return it ? lib.artName(it, lang) : undefined;
      };
    },
    () => (loading = false),
  );
}

/** The library name of an emoji in a language (undefined until loaded). */
export function emojiName(id: string, lang: string): string | undefined {
  return names.lookup?.(id, lang);
}
