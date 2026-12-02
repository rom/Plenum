// Translation core (pure). Messages use {name} placeholders; plural forms use
// "key.one" / "key.other" selected with Intl.PluralRules.

export type Dict = Record<string, string>;
export const supported = ['en', 'sv', 'nb', 'da', 'fi'] as const;
export type Lang = (typeof supported)[number];

export function isLang(l: unknown): l is Lang {
  return typeof l === 'string' && (supported as readonly string[]).includes(l);
}

/** Maps browser language tags to a supported language. */
export function detectLanguage(prefs: readonly string[] | undefined, fallback: Lang = 'en'): Lang {
  for (const raw of prefs ?? []) {
    if (typeof raw !== 'string') continue;
    const tag = raw.trim().toLowerCase();
    const base = tag.split(/[-_]/)[0];
    if (base === 'no' || base === 'nn' || base === 'nb') return 'nb';
    if (isLang(base)) return base;
  }
  return fallback;
}

export function interpolate(msg: string, params?: Record<string, string | number>): string {
  if (!params) return msg;
  return msg.replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m));
}

export function translate(dicts: Record<string, Dict>, lang: string, key: string, params?: Record<string, string | number>): string {
  const d = dicts[lang] ?? {};
  const en = dicts.en ?? {};
  let k = key;
  if (params && typeof params.count === 'number') {
    let form = 'other';
    try {
      form = new Intl.PluralRules(lang).select(params.count);
    } catch {
      form = params.count === 1 ? 'one' : 'other';
    }
    const pk = `${key}.${form}`;
    if (pk in d || pk in en) k = pk;
    else if (`${key}.other` in d || `${key}.other` in en) k = `${key}.other`;
  }
  const msg = d[k] ?? en[k];
  return msg === undefined ? key : interpolate(msg, params);
}

/** Keys present in a but missing in b (for parity tests and dev warnings). */
export function missingKeys(a: Dict, b: Dict): string[] {
  return Object.keys(a)
    .filter((k) => !(k in b))
    .sort();
}

export const languageNames: Record<Lang, string> = {
  en: 'English',
  sv: 'Svenska',
  nb: 'Norsk bokmål',
  da: 'Dansk',
  fi: 'Suomi',
};
