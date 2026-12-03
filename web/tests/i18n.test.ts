import { describe, expect, it } from 'vitest';
import en from '../src/i18n/en.json';
import sv from '../src/i18n/sv.json';
import nb from '../src/i18n/nb.json';
import da from '../src/i18n/da.json';
import fi from '../src/i18n/fi.json';
import { detectLanguage, interpolate, isLang, languageNames, missingKeys, supported, translate } from '../src/lib/i18n';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const dicts: Record<string, Record<string, string>> = { en, sv, nb, da, fi };

describe('translations', () => {
  it('every language has exactly the same keys (parity)', () => {
    for (const l of supported) {
      expect(missingKeys(en, dicts[l]), `${l} is missing keys`).toEqual([]);
      expect(missingKeys(dicts[l], en), `${l} has extra keys`).toEqual([]);
    }
  });
  it('no empty translations and placeholders match English', () => {
    const ph = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort().join(',');
    for (const l of supported)
      for (const [k, v] of Object.entries(dicts[l])) {
        expect(v.trim(), `${l}:${k}`).not.toBe('');
        expect(ph(v), `${l}:${k} placeholders`).toBe(ph(en[k as keyof typeof en]));
      }
  });
  it('non-English dictionaries are actually translated', () => {
    for (const l of ['sv', 'nb', 'da', 'fi']) {
      const same = Object.keys(en).filter((k) => dicts[l][k] === (en as Record<string, string>)[k]).length;
      expect(same / Object.keys(en).length, l).toBeLessThan(0.15);
    }
  });
  it('every t() key used in the source exists (regression)', () => {
    const files: string[] = [];
    const walk = (d: string) => {
      for (const f of readdirSync(d, { withFileTypes: true })) {
        if (f.isDirectory()) walk(join(d, f.name));
        else if (/\.(svelte|ts)$/.test(f.name)) files.push(join(d, f.name));
      }
    };
    walk(join(__dirname, '../src'));
    const missing = new Set<string>();
    for (const f of files) {
      const src = readFileSync(f, 'utf8');
      for (const m of src.matchAll(/\b(?:t|ta|tPresenter)\('([a-zA-Z0-9_.]+)'(?!\s*\+)/g)) {
        const k = m[1];
        if (!(k in en) && !(`${k}.other` in en)) missing.add(k);
      }
    }
    expect([...missing]).toEqual([]);
  });
});

describe('i18n core', () => {
  it('detects languages including Norwegian variants', () => {
    expect(detectLanguage(['sv-SE', 'en'])).toBe('sv');
    expect(detectLanguage(['no'])).toBe('nb');
    expect(detectLanguage(['nn-NO'])).toBe('nb');
    expect(detectLanguage(['nb_NO'])).toBe('nb');
    expect(detectLanguage(['FI'])).toBe('fi');
    expect(detectLanguage(['de', 'da-DK'])).toBe('da');
    expect(detectLanguage(['de'])).toBe('en');
    expect(detectLanguage([], 'sv')).toBe('sv');
    expect(detectLanguage(undefined)).toBe('en');
    expect(detectLanguage([5 as never, ' sv '])).toBe('sv');
  });
  it('validates languages', () => {
    expect(isLang('fi')).toBe(true);
    expect(isLang('no')).toBe(false);
    expect(isLang(3)).toBe(false);
    expect(Object.keys(languageNames).sort()).toEqual([...supported].sort());
  });
  it('interpolates and leaves unknown placeholders', () => {
    expect(interpolate('Hi {name}!', { name: 'Ada' })).toBe('Hi Ada!');
    expect(interpolate('Hi {name} {x}', { name: '<b>' })).toBe('Hi <b> {x}');
    expect(interpolate('plain')).toBe('plain');
  });
  it('translates with plural forms and fallbacks', () => {
    expect(translate(dicts, 'en', 'part.wordsLeft', { count: 1 })).toBe('1 word left');
    expect(translate(dicts, 'en', 'part.wordsLeft', { count: 3 })).toBe('3 words left');
    expect(translate(dicts, 'fi', 'part.wordsLeft', { count: 2 })).toBe('2 sanaa jäljellä');
    expect(translate(dicts, 'xx', 'home.join')).toBe('Join');
    expect(translate(dicts, 'sv', 'home.join')).toBe('Gå med');
    expect(translate(dicts, 'en', 'no.such.key')).toBe('no.such.key');
    expect(translate({ en: { 'k.other': '{count} x' } }, 'en', 'k', { count: 1 })).toBe('1 x');
    expect(translate({ en: { k: 'v' } }, 'en', 'k', { count: 1 })).toBe('v');
    expect(translate({ en: { 'k.one': 'one', 'k.other': 'many' } }, 'zz-invalid-@@', 'k', { count: 1 })).toBe('one');
  });
});
