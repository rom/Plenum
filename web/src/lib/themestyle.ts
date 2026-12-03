// Theme suggestions and template search.
//
// A theme may suggest a font, frame and layout. Picking the theme in the
// editor applies those suggestions, but never overrides a choice the user
// made: a value is replaced only while it is still the base default or the
// previous theme's suggestion, and never once the user picked it by hand.

export type StyleKey = 'font' | 'frame' | 'layout';
export type ThemeStyle = Partial<Record<StyleKey, string>>;

export const styleKeys: StyleKey[] = ['font', 'frame', 'layout'];
export const baseStyle: Record<StyleKey, string> = { font: 'inter', frame: 'none', layout: 'classic' };

/** Returns the settings to change when switching from theme `prev` to `next`. */
export function themeStyleChanges(
  current: ThemeStyle,
  prev: ThemeStyle | undefined,
  next: ThemeStyle | undefined,
  pinned: Iterable<StyleKey> = [],
): ThemeStyle {
  const keep = new Set(pinned);
  const out: ThemeStyle = {};
  for (const k of styleKeys) {
    if (keep.has(k)) continue;
    const cur = current[k] || baseStyle[k];
    if (cur !== baseStyle[k] && cur !== prev?.[k]) continue;
    const want = next?.[k] || baseStyle[k];
    if (want !== cur) out[k] = want;
  }
  return out;
}

export interface TemplateLike {
  id: string;
  presentation: { title: string; settings: { theme?: string; font?: string; language?: string }; slides: { type: string; title?: string }[] };
}

const fold = (s: string) => s.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();

/** Filters templates by every word of `query` (title, id, theme, font,
 *  language and slide types, accent-insensitive). `typeLabel` maps a slide
 *  type to its localised name so users can search in their own language. */
export function filterTemplates<T extends TemplateLike>(list: T[], query: string, typeLabel: (type: string) => string = (x) => x): T[] {
  const words = fold(query).split(/\s+/).filter(Boolean);
  if (!words.length) return list;
  return list.filter((tp) => {
    const p = tp.presentation;
    const hay = fold(
      [tp.id, p.title, p.settings.theme, p.settings.font, p.settings.language, ...p.slides.flatMap((s) => [s.type, typeLabel(s.type)])]
        .filter(Boolean)
        .join(' '),
    );
    return words.every((w) => hay.includes(w));
  });
}
