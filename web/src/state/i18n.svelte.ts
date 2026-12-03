import en from '../i18n/en.json';
import { detectLanguage, isLang, translate, type Dict, type Lang } from '../lib/i18n';
import { store } from '../lib/storage';

// English is bundled; other languages are fetched on demand so the
// participant bundle stays small on slow conference Wi-Fi.
const loaders = import.meta.glob<{ default: Dict }>(['../i18n/*.json', '!../i18n/en.json']);
export const dicts: Record<string, Dict> = $state({ en });

async function ensure(l: Lang) {
  if (dicts[l]) return;
  const load = loaders[`../i18n/${l}.json`];
  if (load) dicts[l] = (await load()).default;
}

const saved = store.get('lang');
const initial: Lang = isLang(saved) ? saved : detectLanguage(typeof navigator !== 'undefined' ? navigator.languages : []);

export const i18n = $state({ lang: initial as Lang, override: null as Lang | null });
ensure(initial);

/** Current effective language: a presentation can override the UI language for participants. */
export function lang(): Lang {
  return i18n.override ?? i18n.lang;
}

export function setLang(l: string) {
  if (!isLang(l)) return;
  ensure(l);
  i18n.lang = l;
  store.set('lang', l);
}

export function overrideLang(l: string | null) {
  if (l && isLang(l)) ensure(l);
  i18n.override = l && isLang(l) ? l : null;
}

export function t(key: string, params?: Record<string, string | number>): string {
  return translate(dicts, lang(), key, params);
}

/** Translates in a given language (an audience's language on the big screen), loading it if needed. */
export function tIn(l: string, key: string, params?: Record<string, string | number>): string {
  if (isLang(l)) ensure(l);
  return translate(dicts, isLang(l) ? l : lang(), key, params);
}

$effect.root(() => {
  $effect(() => {
    document.documentElement.lang = lang();
  });
});
