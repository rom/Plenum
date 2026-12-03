import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { runInNewContext } from 'node:vm';
import { describe, expect, it } from 'vitest';

// The PowerPoint, Teams and Zoom pages share integrations/shared/common.js;
// the Google Slides add-on has its texts in Code.gs. Both must offer every
// text in every language, and the error states must map as documented.
const root = resolve(__dirname, '../../integrations');
const langs = ['en', 'sv', 'nb', 'da', 'fi'];

function loadCommon(language: string) {
  const win: Record<string, unknown> = {};
  const doc = { documentElement: { lang: '' }, querySelectorAll: () => [] };
  runInNewContext(readFileSync(resolve(root, 'shared/common.js'), 'utf8'), {
    window: win,
    navigator: { language, languages: [] },
    document: doc,
    location: { origin: 'https://plenum.example' },
  });
  return win.Plenum as { t(k: string): string; problem(e: unknown): string; setLang(h: string): void };
}

describe('integration page texts', () => {
  it('translates the state messages into every language', () => {
    const keys = ['expired', 'unreachable', 'notRunning', 'embedOff', 'retry', 'invalidLink', 'settings'];
    const en = loadCommon('en');
    for (const l of langs) {
      const P = loadCommon(l);
      for (const k of keys) {
        expect(P.t(k), `${l}.${k}`).not.toBe(k);
        if (l !== 'en' && k !== 'settings') expect(P.t(k), `${l}.${k}`).not.toBe(en.t(k));
      }
    }
    expect(loadCommon('no-NO').t('retry')).toBe(loadCommon('nb').t('retry'));
  });

  it('maps request failures to a state', () => {
    const P = loadCommon('en');
    expect(P.problem({ status: 401 })).toBe('expired');
    expect(P.problem({ status: 403 })).toBe('expired');
    expect(P.problem({ status: 404 })).toBe('embedOff');
    expect(P.problem({ status: 502 })).toBe('unreachable');
    expect(P.problem(new TypeError('Failed to fetch'))).toBe('unreachable');
    expect(P.problem(null)).toBe('unreachable');
  });

  it('gives the Google Slides add-on the same texts in every language', () => {
    const ctx: Record<string, unknown> = { Session: { getActiveUserLocale: () => 'sv_SE' } };
    runInNewContext(readFileSync(resolve(root, 'google-slides/Code.gs'), 'utf8') + '\nthis.T = TEXTS_; this.L = lang_; this.X = text_;', ctx);
    const texts = ctx.T as Record<string, Record<string, string>>;
    const keys = Object.keys(texts.en).sort();
    for (const l of langs) {
      expect(Object.keys(texts[l]).sort(), l).toEqual(keys);
      for (const k of keys) expect(texts[l][k].trim(), `${l}.${k}`).not.toBe('');
    }
    for (const k of ['addonOff', 'notRunning', 'unreachable', 'unknownCode']) {
      for (const l of langs.slice(1)) expect(texts[l][k], `${l}.${k}`).not.toBe(texts.en[k]);
    }
    expect((ctx.L as () => string)()).toBe('sv');
    expect((ctx.X as (k: string) => string)('badCode')).toBe(texts.sv.badCode);
    (ctx.Session as { getActiveUserLocale: () => string }).getActiveUserLocale = () => 'nn';
    expect((ctx.L as () => string)()).toBe('nb');
    (ctx.Session as { getActiveUserLocale: () => string }).getActiveUserLocale = () => 'de';
    expect((ctx.L as () => string)()).toBe('en');
  });
});
