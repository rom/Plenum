// The built-in sound library: effects and music loops that the web app
// synthesises from recipes (effects.ts, music.ts), so no audio file ships
// with the app and nothing is loaded from a third party. A library sound
// is referenced as "library:<id>" (mirrors model.LibrarySounds); the ids
// are stable and never reused.
//
// This file holds only the index (ids, categories, lengths, search
// words): it is small and loads with every page. The recipes load on
// demand when a library sound first plays (render.ts).

export const LIBRARY_PREFIX = 'library:';

export type LibraryKind = 'effect' | 'music';

/** Sub-categories of effects and of music, in display order. */
export const EFFECT_CATEGORIES = ['crowd', 'quiz', 'musical', 'game', 'transition', 'office', 'nature', 'break'] as const;
export const MUSIC_CATEGORIES = ['relaxed', 'quiz', 'energetic', 'themed', 'break'] as const;

export interface LibraryItem {
  id: string;
  kind: LibraryKind;
  category: string;
  /** Length in seconds (of one pass of a loop). */
  seconds: number;
  /** Repeats seamlessly (music, and ambiences such as rain). */
  loop: boolean;
  /** English search words besides the translated name and description. */
  tags: string;
  /** Music: tempo in beats per minute, bars and beats per bar. */
  bpm?: number;
  bars?: number;
  beats?: number;
  /** Loudness correction in dB after normalisation (very short clicks sit a little lower). */
  trim?: number;
}

const fx = (id: string, category: string, seconds: number, tags: string, extra: Partial<LibraryItem> = {}): LibraryItem => ({ id, kind: 'effect', category, seconds, loop: false, tags, ...extra });
const music = (id: string, category: string, bpm: number, bars: number, tags: string, beats = 4): LibraryItem => ({
  id,
  kind: 'music',
  category,
  seconds: Math.round(((bars * beats * 60) / bpm) * 1e6) / 1e6,
  loop: true,
  tags,
  bpm,
  bars,
  beats,
});

/** Every library sound, effects first. The order is the browser's order. */
export const LIBRARY: readonly LibraryItem[] = [
  fx('applause', 'crowd', 4, 'clap clapping audience bravo'),
  fx('cheer', 'crowd', 4, 'cheering crowd yay hooray celebrate'),
  fx('whistle', 'crowd', 1.1, 'referee sport start stop'),
  fx('drumroll', 'quiz', 3.6, 'drum roll reveal winner suspense'),
  fx('correct', 'quiz', 1.2, 'right yes success answer'),
  fx('wrong', 'quiz', 0.9, 'incorrect no fail error'),
  fx('buzzer', 'quiz', 0.9, 'game show wrong buzz'),
  fx('ding', 'quiz', 1.6, 'desk bell service ping'),
  fx('ticktock', 'quiz', 4, 'clock ticking time thinking', { loop: true }),
  fx('countdown', 'quiz', 3.8, 'beeps start race ready go'),
  fx('alarm', 'quiz', 1.6, 'time up alarm clock beep'),
  fx('sadtrombone', 'quiz', 3.2, 'sad trombone fail wah lose'),
  fx('gameshow', 'quiz', 2.6, 'game show reveal brass hit'),
  fx('sting', 'quiz', 3, 'suspense dramatic shock horror'),
  fx('heartbeat', 'quiz', 2, 'heart pulse tension nervous', { loop: true }),
  fx('fanfare', 'musical', 3, 'trumpet brass royal winner announce'),
  fx('tada', 'musical', 2.2, 'ta-da reveal magic done'),
  fx('cymbal', 'musical', 3, 'crash cymbal drum'),
  fx('chime', 'musical', 2.5, 'chimes bells gentle'),
  fx('gong', 'musical', 5, 'gong asian start end'),
  fx('bell', 'musical', 4, 'church bell bong ring'),
  fx('harp', 'musical', 2.5, 'harp glissando dream'),
  fx('pop', 'game', 0.2, 'bubble pop mouth'),
  fx('coin', 'game', 0.7, 'coin money point score retro'),
  fx('levelup', 'game', 1.2, 'level up power up bonus retro'),
  fx('boing', 'game', 0.9, 'spring cartoon bounce jump'),
  fx('sparkle', 'game', 2.2, 'magic sparkle twinkle shine'),
  fx('whoosh', 'transition', 1, 'swoosh swish transition fast'),
  fx('riser', 'transition', 3, 'rise build up tension sweep'),
  fx('click', 'office', 0.12, 'click button mouse', { trim: -3 }),
  fx('typing', 'office', 3, 'keyboard typing computer'),
  fx('shutter', 'office', 0.4, 'camera photo shutter snap', { trim: -2 }),
  fx('pageturn', 'office', 0.8, 'page turn paper book'),
  fx('notification', 'office', 0.9, 'notification message alert marimba'),
  fx('thunder', 'nature', 6, 'thunder storm weather'),
  fx('birds', 'nature', 8, 'birds birdsong morning forest spring', { loop: true }),
  fx('waves', 'nature', 8, 'sea ocean waves beach', { loop: true }),
  fx('rain', 'nature', 6, 'rain shower weather', { loop: true }),
  fx('wind', 'nature', 8, 'wind breeze gust storm autumn', { loop: true }),
  fx('fire', 'nature', 6, 'fire fireplace campfire crackle cosy', { loop: true }),
  fx('stream', 'nature', 8, 'stream brook water river bubbles', { loop: true }),
  fx('breakchime', 'break', 2.6, 'break pause start coffee time marimba'),
  fx('backtowork', 'break', 2.2, 'break over end resume start again'),
  fx('singingbowl', 'break', 7, 'singing bowl meditation mindfulness calm breathe'),
  fx('kitchentimer', 'break', 2, 'timer done ready bell ring'),
  fx('kettle', 'break', 4.5, 'kettle tea coffee water whistle boil'),
  fx('doorbell', 'office', 2.2, 'door bell ding dong visitor arrive'),
  fx('dice', 'game', 1.4, 'dice roll board game chance random'),
  fx('powerdown', 'game', 1.2, 'power down lose retro game over'),
  fx('blip', 'game', 0.15, 'blip select beep retro menu', { trim: -2 }),
  fx('swipe', 'transition', 0.5, 'swipe swish slide next fast'),
  fx('rewind', 'transition', 1.2, 'rewind tape back undo'),
  fx('drop', 'transition', 1.5, 'drop fall land thud bass'),
  music('calm', 'relaxed', 72, 8, 'calm ambient peaceful pad bells'),
  music('lofi', 'relaxed', 80, 8, 'lo-fi lofi chill study hip hop'),
  music('focus', 'relaxed', 90, 8, 'focus concentration work minimal'),
  music('lounge', 'relaxed', 96, 8, 'lobby jazz lounge swing waiting'),
  music('thinking', 'quiz', 100, 8, 'quiz thinking pizzicato clock'),
  music('tension', 'quiz', 120, 4, 'suspense tension countdown thriller'),
  music('sunny', 'energetic', 116, 8, 'upbeat pop happy sunny'),
  music('energetic', 'energetic', 128, 8, 'energetic dance edm workout drive'),
  music('cinematic', 'energetic', 90, 8, 'cinematic epic trailer drums strings'),
  music('chiptune', 'energetic', 140, 8, 'retro chiptune 8-bit arcade video game'),
  music('festive', 'themed', 120, 8, 'festive christmas winter sleigh bells holiday'),
  music('folk', 'themed', 112, 8, 'nordic folk fiddle dance polska scandinavian', 3),
  music('playful', 'themed', 112, 8, 'playful kids marimba fun cartoon'),
  music('coffeebreak', 'break', 88, 8, 'coffee break bossa cafe lounge pause'),
  music('meditation', 'break', 60, 8, 'meditation mindfulness calm breathe drone bowl'),
];

const byId = new Map(LIBRARY.map((x) => [x.id, x]));

/** The library item of an id, or undefined. */
export function libraryItem(id: string): LibraryItem | undefined {
  return byId.get(id);
}

/** The library id of a source ("library:applause" → "applause"), or null. */
export function libraryId(src: string): string | null {
  if (!src.startsWith(LIBRARY_PREFIX)) return null;
  const id = src.slice(LIBRARY_PREFIX.length);
  return byId.has(id) ? id : null;
}

/** The source of a library item. */
export function librarySrc(id: string): string {
  return LIBRARY_PREFIX + id;
}

/** i18n keys of an item's name and description. */
export const nameKey = (id: string) => 'soundlib.name.' + id;
export const descKey = (id: string) => 'soundlib.desc.' + id;

/** "0.9 s", "4 s", "1:05": a short, language-neutral length. */
export function formatSeconds(s: number): string {
  if (s < 10) return (Math.round(s * 10) / 10).toString() + ' s';
  if (s < 60) return Math.round(s) + ' s';
  const m = Math.floor(s / 60);
  return `${m}:${String(Math.round(s - m * 60)).padStart(2, '0')}`;
}

export interface LibraryQuery {
  kind: LibraryKind;
  /** A sub-category, or "" for all. */
  category?: string;
  /** Free text; every word must match. */
  text?: string;
}

/**
 * Filters the library for the browser: by kind and sub-category, and by
 * words that must all appear in the translated name or description, the
 * English search words or the id (case- and accent-insensitive).
 */
export function searchLibrary(q: LibraryQuery, translate: (key: string) => string): LibraryItem[] {
  const words = fold(q.text ?? '')
    .split(/\s+/)
    .filter(Boolean);
  return LIBRARY.filter((x) => {
    if (x.kind !== q.kind || (q.category && x.category !== q.category)) return false;
    if (!words.length) return true;
    const hay = fold([x.id, x.tags, translate(nameKey(x.id)), translate(descKey(x.id))].join(' '));
    return words.every((w) => hay.includes(w));
  });
}

/** Lower case without diacritics ("Fanfár" matches "fanfar"), keeping å, ä, ö, æ, ø as their base letters. */
export function fold(s: string): string {
  return s.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/æ/gi, 'ae').replace(/ø/gi, 'o').toLowerCase();
}
