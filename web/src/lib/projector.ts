// Projector mode for the big screen: a high-contrast variant of the theme
// (colours come from /theme.css under [data-projector]) and a zoom in steps.

import type { Settings } from './types';
import { chromeScale, clampZoom, SCREEN_STEPS, stepZoom, ZOOM_DEFAULT } from './zoom';

export const SCALE_MIN = SCREEN_STEPS[0];
export const SCALE_MAX = SCREEN_STEPS[SCREEN_STEPS.length - 1];
export const SCALE_DEFAULT = ZOOM_DEFAULT;

/** Clamps a zoom (percent) to the allowed range; junk gives the default. */
export function clampScale(v: unknown): number {
  return clampZoom(SCREEN_STEPS, v);
}

/** The next zoom step up (dir 1) or down (dir -1). */
export function stepScale(current: unknown, dir: 1 | -1): number {
  return stepZoom(SCREEN_STEPS, current, dir);
}

/** CSS custom properties carrying the zoom of the content (--ps) and of the chrome (--pc). */
export function scaleStyle(scale: unknown): string {
  const z = clampScale(scale);
  return `--ps: ${z / 100}; --pc: ${chromeScale(z)}`;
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
