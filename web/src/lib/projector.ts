// Projector mode for the big screen: a high-contrast variant of the theme
// (colours come from /theme.css under [data-projector]) and a text scale.

import type { Settings } from './types';

export const SCALE_MIN = 80;
export const SCALE_MAX = 160;
export const SCALE_STEP = 10;
export const SCALE_DEFAULT = 100;

/** Clamps a text scale (percent) to the allowed range; junk gives the default. */
export function clampScale(v: unknown): number {
  const n = typeof v === 'number' ? v : typeof v === 'string' && v.trim() !== '' ? Number(v) : NaN;
  if (!Number.isFinite(n)) return SCALE_DEFAULT;
  return Math.min(SCALE_MAX, Math.max(SCALE_MIN, Math.round(n)));
}

/** The next scale one step up (dir 1) or down (dir -1), snapped to the step grid. */
export function stepScale(current: unknown, dir: 1 | -1): number {
  const cur = clampScale(current);
  const snapped = dir > 0 ? Math.floor(cur / SCALE_STEP) * SCALE_STEP + SCALE_STEP : Math.ceil(cur / SCALE_STEP) * SCALE_STEP - SCALE_STEP;
  return clampScale(snapped);
}

/** CSS custom property carrying the text scale factor. */
export function scaleStyle(scale: unknown): string {
  return `--ps: ${clampScale(scale) / 100}`;
}

/**
 * Settings as the big screen should render them. In projector mode, custom
 * brand colours and background images are dropped: they are not checked for
 * contrast and would override the boosted theme.
 */
export function screenSettings(s: Settings): Settings {
  if (!s.projector_mode) return s;
  return { ...s, primary_color: '', accent_color: '', background: '' };
}
