// Backgrounds of the presentation and of single slides (as
// internal/model/background.go). A background is a library picture
// ("bg:…"), an upload ("/media/…") or an https URL. A slide's own
// background replaces the presentation's on that slide; "none" shows the
// plain theme there.

import { bgURL, parseArtRef } from './artref';
import type { ImageFx } from './imagefx';

/** A slide background that shows no picture, even when the presentation has one. */
export const BG_NONE = 'none';

/**
 * The background shown on a slide: its own or the presentation's ('' when
 * none). Projector mode shows no picture at all, not even a slide's own.
 */
export function effectiveBackground(settings: { background?: string; projector_mode?: boolean } | null | undefined, slide?: { background?: string } | null): string {
  if (settings?.projector_mode) return '';
  const own = slide?.background ?? '';
  if (own === BG_NONE) return '';
  return own || settings?.background || '';
}

/** The URL of a background reference for CSS or an img ('' for none). */
export function backgroundURL(ref: string | undefined | null): string {
  if (!ref || ref === BG_NONE) return '';
  if (ref.startsWith('bg:')) {
    const r = parseArtRef(ref);
    return r?.kind === 'bg' ? bgURL(r.id) : '';
  }
  return ref;
}

/**
 * The transform of the background shown on a slide: the slide's own with
 * its own background, else the presentation's (model.SlideBackgroundFx).
 */
export function effectiveBackgroundFx(
  settings: { background_fx?: ImageFx } | null | undefined,
  slide?: { background?: string; background_fx?: ImageFx } | null,
): ImageFx | undefined {
  const own = slide?.background ?? '';
  if (own === BG_NONE) return undefined;
  return own ? slide?.background_fx : settings?.background_fx;
}
