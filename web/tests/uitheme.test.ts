// The appearance of the application (lib/uitheme.ts): preferences, the
// early script that applies them before the first paint, and the names of
// every theme in all five languages.
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { runInNewContext } from 'node:vm';
import en from '../src/i18n/en.json';
import sv from '../src/i18n/sv.json';
import nb from '../src/i18n/nb.json';
import da from '../src/i18n/da.json';
import fi from '../src/i18n/fi.json';
import {
  BASIC_PREFS, PREF_KEY, documentTheme, isAppRoute, isPref, legacyChoice, loginTheme, moreThemes, nextPref, pickPref, prefIcon, prefLabelKey, resolveTheme,
} from '../src/lib/uitheme';
import { match } from '../src/lib/router';
import { STATIC_FILES } from '../src/lib/swpolicy';
import { display, optionKey, type SettingField } from '../src/lib/settings';

const root = join(__dirname, '..');
// The server's themes, in its order (internal/theme is the only source of colours).
const themeNames = [...readFileSync(join(root, '../internal/theme/theme.go'), 'utf8').matchAll(/\{Name: "([a-z]+)"/g)].map((m) => m[1]);

describe('preferences', () => {
  it('accepts theme names and system only', () => {
    for (const v of ['system', 'light', 'dark', 'contrast', 'autumn']) expect(isPref(v)).toBe(true);
    for (const v of ['', 'Light', 'a', 'x'.repeat(25), 'light dark', '"]{}', null, undefined, 3]) expect(isPref(v)).toBe(false);
  });

  it('resolves system to light or dark', () => {
    expect(resolveTheme('system', false)).toBe('light');
    expect(resolveTheme('system', true)).toBe('dark');
    expect(resolveTheme('autumn', true)).toBe('autumn');
    expect(resolveTheme('contrast', false)).toBe('contrast');
    expect(resolveTheme('<b>', true)).toBe('dark');
  });

  it('gives the login pages their own light and dark look', () => {
    expect(loginTheme('light')).toBe('lavender');
    expect(loginTheme('dark')).toBe('midnight');
    expect(loginTheme('contrast')).toBe('contrast');
    expect(loginTheme('nordic')).toBe('nordic');
  });

  it('picks the user, then the organisation default, then the cache', () => {
    expect(pickPref({ signedIn: true, user: 'autumn', org: 'winter', cached: 'dark' })).toBe('autumn');
    expect(pickPref({ signedIn: true, user: '', org: 'winter', cached: 'dark' })).toBe('winter');
    expect(pickPref({ signedIn: true, org: undefined, cached: 'dark' })).toBe('dark');
    expect(pickPref({ signedIn: true })).toBe('system');
    expect(pickPref({ signedIn: true, user: 'BAD', org: 'BAD', cached: 'BAD' })).toBe('system');
    // Signed out (the login page): as the last user left it, else the organisation default.
    expect(pickPref({ signedIn: false, user: 'autumn', org: 'winter', cached: 'dark' })).toBe('dark');
    expect(pickPref({ signedIn: false, org: 'winter', cached: null })).toBe('winter');
    expect(pickPref({ signedIn: false })).toBe('system');
  });

  it('moves a device-only light or dark choice of an older version to the account once', () => {
    expect(legacyChoice('dark', null, undefined)).toBe('dark');
    expect(legacyChoice('light', null, undefined)).toBe('light');
    expect(legacyChoice('system', null, undefined)).toBeNull();
    expect(legacyChoice('dark', '1', undefined)).toBeNull();
    expect(legacyChoice('dark', null, 'autumn')).toBeNull();
    expect(legacyChoice(null, null, undefined)).toBeNull();
  });

  it('cycles the header button and names every choice', () => {
    expect(nextPref('light')).toBe('dark');
    expect(nextPref('dark')).toBe('system');
    expect(nextPref('system')).toBe('light');
    expect(nextPref('autumn')).toBe('light');
    expect(['light', 'dark', 'system', 'contrast'].map(prefIcon)).toEqual(['sun', 'moon', 'monitor', 'palette']);
    expect(prefLabelKey('system')).toBe('apptheme.system');
    expect(prefLabelKey('contrast')).toBe('apptheme.contrast');
    expect(prefLabelKey('autumn')).toBe('theme.autumn');
  });

  it('offers the server themes beyond the basic choices', () => {
    expect(BASIC_PREFS).toEqual(['system', 'light', 'dark', 'contrast']);
    const more = moreThemes(themeNames);
    expect(more).toContain('autumn');
    expect(more).toContain('nordic');
    expect(more).not.toContain('light');
    expect(more).not.toContain('contrast');
    expect(more.length).toBe(themeNames.length - 3);
  });
});

describe('pages', () => {
  it('colours only the application pages', () => {
    for (const r of ['dashboard', 'edit', 'present', 'rehearse', 'catalogue', 'account', 'admin', 'analytics', 'results', 'moderate', 'remote', 'login', 'notfound']) expect(isAppRoute(r), r).toBe(true);
    for (const r of ['home', 'join', 'qrjoin', 'screen', 'rehearsescreen', 'embed', 'lti', 'sharedresults']) expect(isAppRoute(r), r).toBe(false);
    expect(documentTheme('dashboard', 'autumn')).toBe('autumn');
    expect(documentTheme('login', 'dark')).toBe('midnight');
    expect(documentTheme('reset', 'light')).toBe('lavender');
    expect(documentTheme('unsubscribe', 'contrast')).toBe('contrast');
    expect(documentTheme('join', 'dark')).toBeNull();
    expect(documentTheme('screen', 'autumn')).toBeNull();
  });

  // public/theme-boot.js runs before the app: it must decide as the app does.
  const boot = readFileSync(join(root, 'public/theme-boot.js'), 'utf8');
  function runBoot(path: string, stored: string | null, dark: boolean, storage = true): string | null {
    let theme: string | null = null;
    const window = {
      localStorage: {
        getItem: (k: string) => {
          if (!storage) throw new Error('blocked');
          return k === 'plenum:' + PREF_KEY ? stored : null;
        },
      },
      matchMedia: (q: string) => ({ matches: dark && q === '(prefers-color-scheme: dark)' }),
    };
    const document = { documentElement: { setAttribute: (a: string, v: string) => a === 'data-theme' && (theme = v) } };
    runInNewContext(boot, { window, document, location: { pathname: path } });
    return theme;
  }

  it('applies the stored choice before the first paint, as the app does', () => {
    const paths = [
      '/', '/dashboard', '/dashboard/', '/edit/abc', '/present/abc', '/screen/abc', '/rehearse/r1', '/rehearse/r1/screen', '/results/abc', '/moderate/abc',
      '/analytics/abc', '/catalogue', '/admin', '/account', '/login', '/reset-password', '/unsubscribe', '/remote', '/embed', '/embed/j/123456', '/embed/lti',
      '/j/123456', '/join/123456', '/q', '/s/tok', '/123456', '/MATH', '/abc1', '/dashbord', '/present-from', '/import/google',
    ];
    for (const path of paths)
      for (const stored of [null, 'system', 'light', 'dark', 'autumn', 'contrast', 'Bad"'])
        for (const dark of [false, true]) {
          const pref = isPref(stored) ? stored : 'system';
          expect(runBoot(path, stored, dark), `${path} ${stored} ${dark}`).toBe(documentTheme(match(path).name, resolveTheme(pref, dark)));
        }
    // Blocked storage: nothing applied, nothing thrown.
    expect(runBoot('/dashboard', 'dark', true, false)).toBeNull();
  });

  it('is loaded in <head> before the app and kept for offline use', () => {
    const html = readFileSync(join(root, 'index.html'), 'utf8');
    const at = html.indexOf('<script src="/theme-boot.js"></script>');
    expect(at).toBeGreaterThan(html.indexOf('/theme.css'));
    expect(at).toBeLessThan(html.indexOf('</head>'));
    expect(at).toBeLessThan(html.indexOf('type="module"'));
    expect(STATIC_FILES).toContain('/theme-boot.js');
  });
});

describe('names', () => {
  const dicts: Record<string, Record<string, string>> = { en, sv, nb, da, fi };

  it('has every server theme', () => {
    expect(themeNames.length).toBeGreaterThan(30);
    for (const n of ['light', 'dark', 'contrast', 'autumn', 'spring', 'summer', 'winter', 'nordic']) expect(themeNames).toContain(n);
  });

  it('names every theme and choice in all five languages', () => {
    const keys = [...themeNames.map((n) => 'theme.' + n), ...BASIC_PREFS.map((p) => 'apptheme.' + p)];
    for (const [l, d] of Object.entries(dicts)) {
      const missing = keys.filter((k) => !(d[k] ?? '').trim());
      expect(missing, l).toEqual([]);
      if (l !== 'en') expect(keys.filter((k) => d[k] === (en as Record<string, string>)[k]).length / keys.length, l).toBeLessThan(0.25);
    }
  });

  it('names the choices of the organisation default in Admin → Settings', () => {
    const f = { key: 'branding.app_theme', kind: 'string', enum: ['system', ...themeNames] } as unknown as SettingField;
    expect(optionKey(f.key, 'system')).toBe('apptheme.system');
    expect(optionKey(f.key, 'winter')).toBe('theme.winter');
    expect(optionKey(f.key, '')).toBeNull();
    expect(optionKey('branding.default_theme', 'winter')).toBeNull();
    const tr = (k: string) => (en as Record<string, string>)[k] ?? k;
    expect(display(f, 'system', tr)).toBe('Match system');
    expect(display(f, 'contrast', tr)).toBe('High contrast');
    expect(display(f, 'nordic', tr)).toBe('Nordic');
    expect(display({ ...f, key: 'branding.default_theme' }, 'nordic', tr)).toBe('nordic');
  });
});
