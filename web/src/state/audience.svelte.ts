import { getContext, setContext } from 'svelte';
import { isLang, type Lang } from '../lib/i18n';
import { lang as uiLang, t, tIn } from './i18n.svelte';

// The audience language. A presentation has a language of its own
// (settings.language): everything its audience sees (the big screen, the
// phones, embeds, shared results) is in that language, whatever language
// the presenter's own interface is in. Views that show audience content
// declare the language with provideAudience(); components below them
// translate audience text with ta() from audienceT(). Without a declared
// language (or an unknown one) ta() falls back to the current language,
// which on the phone is the presentation's language already.
//
// Presenter-only controls inside audience views (the big screen's zoom
// and full-screen buttons) stay in the presenter's language: they use
// tPresenter(), so the choice is visible in the code. A test
// (tests/audience.test.ts) fails if an audience component imports t().

type Source = () => string | null | undefined;
const KEY = Symbol('plenum.audienceLang');

/** Declares the audience language for this component and everything below it.
 *  An empty or unknown language defers to an outer declaration. Call during component initialisation. */
export function provideAudience(src: Source): void {
  const outer = getContext<Source | undefined>(KEY);
  setContext<Source>(KEY, () => {
    const l = src();
    return isLang(l) ? l : outer?.();
  });
}

/** Returns a getter for the audience language here. Call during component initialisation. */
export function audienceLang(): () => Lang {
  const src = getContext<Source | undefined>(KEY);
  return () => {
    const l = src?.();
    return isLang(l) ? l : uiLang();
  };
}

/** Returns the audience translator for this component. Call during component initialisation. */
export function audienceT(): (key: string, params?: Record<string, string | number>) => string {
  const l = audienceLang();
  return (key, params) => tIn(l(), key, params);
}

/** Translates in the presenter's own interface language, for presenter-only controls inside audience views. */
export const tPresenter = t;
