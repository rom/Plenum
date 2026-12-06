// Presentation-wide and slide-level settings: which slide settings
// override a presentation setting, and on how many slides.
//
// The Settings tab of the editor has two sections, "This presentation (all
// slides)" and "This slide". A setting that exists at both levels is listed
// here once, with a test for "this slide overrides it"; the presentation
// section shows "Overridden on N slides" with overriddenCount and the slide
// section offers "Override for this slide" / "Use presentation setting".
// A new slide-level setting that overrides a presentation one is added to
// SLIDE_OVERRIDES.

import type { Slide } from './types';

/** Slide settings that override a presentation setting. */
export const SLIDE_OVERRIDES = {
  /** Own emoji set or no reactions instead of the presentation's set. */
  reactions: (s: Slide) => s.reaction_mode === 'custom' || s.reaction_mode === 'off',
  /** Own soundtrack or opening sound, or silence instead of the background track. */
  sound: (s: Slide) => !!(s.sound && (s.sound.track || s.sound.open || s.sound.silence)),
  /** The presentation logo hidden on this slide. */
  logo: (s: Slide) => !!s.hide_logo,
  /** Own background picture, or none, instead of the presentation's. */
  background: (s: Slide) => !!s.background,
} satisfies Record<string, (s: Slide) => boolean>;

export type OverrideKey = keyof typeof SLIDE_OVERRIDES;

/** Whether a slide overrides the presentation setting. */
export function isOverridden(slide: Slide | null | undefined, key: OverrideKey): boolean {
  return !!slide && SLIDE_OVERRIDES[key](slide);
}

/** The number of slides that override the presentation setting. */
export function overriddenCount(slides: readonly (Slide | null | undefined)[] | null | undefined, key: OverrideKey): number {
  let n = 0;
  for (const s of slides ?? []) if (isOverridden(s, key)) n++;
  return n;
}

/** The 1-based numbers of the slides that override the setting. */
export function overriddenSlides(slides: readonly (Slide | null | undefined)[] | null | undefined, key: OverrideKey): number[] {
  const out: number[] = [];
  (slides ?? []).forEach((s, i) => {
    if (isOverridden(s, key)) out.push(i + 1);
  });
  return out;
}

/** The title of a slide for the "This slide (slide N: title)" heading, cut to max characters. */
export function scopeSlideTitle(title: string | undefined, untitled: string, max = 40): string {
  const s = (title ?? '').replace(/\s+/g, ' ').trim();
  if (!s) return untitled;
  const r = [...s];
  return r.length > max ? r.slice(0, max - 1).join('').trimEnd() + '…' : s;
}
