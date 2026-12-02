import { describe, it, expect } from 'vitest';
import en from './en';
import sv from './sv';
import nb from './nb';
import da from './da';
import fi from './fi';

const locales: Record<string, Record<string, string>> = { sv, nb, da, fi };

const placeholders = (s: string): string[] =>
  [...new Set(s.match(/\{[^{}]+\}/g) ?? [])].sort();

describe('locales', () => {
  const enKeys = Object.keys(en);

  it('English has no empty strings', () => {
    for (const k of enKeys) expect(en[k].trim(), k).not.toBe('');
  });

  for (const [code, dict] of Object.entries(locales)) {
    describe(code, () => {
      it('has exactly the same keys as English, in the same order', () => {
        expect(Object.keys(dict)).toEqual(enKeys);
      });

      it('has no empty strings', () => {
        for (const [k, v] of Object.entries(dict)) {
          expect(typeof v, `${code}:${k}`).toBe('string');
          expect(v.trim(), `${code}:${k}`).not.toBe('');
        }
      });

      it('keeps every placeholder from English', () => {
        for (const k of enKeys) {
          expect(placeholders(dict[k] ?? ''), `${code}:${k}`).toEqual(placeholders(en[k]));
        }
      });
    });
  }
});
