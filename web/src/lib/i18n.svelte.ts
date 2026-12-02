// Tiny reactive i18n: English, Swedish, Norwegian (Bokmål), Danish, Finnish.
import en from '../locales/en';
import sv from '../locales/sv';
import nb from '../locales/nb';
import da from '../locales/da';
import fi from '../locales/fi';

export type Lang = 'en' | 'sv' | 'nb' | 'da' | 'fi';
export const dictionaries: Record<Lang, Record<string, string>> = { en, sv, nb, da, fi };
export const languages: { code: Lang; name: string }[] = [
  { code: 'en', name: 'English' },
  { code: 'sv', name: 'Svenska' },
  { code: 'nb', name: 'Norsk' },
  { code: 'da', name: 'Dansk' },
  { code: 'fi', name: 'Suomi' },
];

function detect(): Lang {
  const saved = localStorage.getItem('plenum.lang');
  if (saved && saved in dictionaries) return saved as Lang;
  for (const l of navigator.languages || [navigator.language]) {
    const base = l.toLowerCase().split('-')[0];
    if (base === 'no' || base === 'nn') return 'nb';
    if (base in dictionaries) return base as Lang;
  }
  return 'en';
}

export const i18n = $state({ lang: detect() as Lang });
document.documentElement.lang = i18n.lang;

export function setLang(l: Lang, persist = true) {
  i18n.lang = l;
  document.documentElement.lang = l;
  if (persist) localStorage.setItem('plenum.lang', l);
}

/** Translate a key; {name} placeholders are replaced from params. */
export function t(key: string, params?: Record<string, string | number>): string {
  const s = dictionaries[i18n.lang][key] ?? en[key] ?? key;
  if (!params) return s;
  return s.replace(/\{(\w+)\}/g, (_, k) => (k in params ? String(params[k]) : `{${k}}`));
}

/** Plural helper: key.one / key.other */
export function tn(key: string, n: number, params: Record<string, string | number> = {}): string {
  return t(n === 1 ? key + '.one' : key + '.other', { n, ...params });
}

export function fmtNumber(n: number, digits = 0): string {
  return new Intl.NumberFormat(i18n.lang === 'nb' ? 'nb-NO' : i18n.lang, { maximumFractionDigits: digits, minimumFractionDigits: digits }).format(n);
}

export function fmtDate(ms: number): string {
  return new Intl.DateTimeFormat(i18n.lang === 'nb' ? 'nb-NO' : i18n.lang, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(ms));
}
