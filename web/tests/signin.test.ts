import { describe, expect, it } from 'vitest';
import { describeUA, deviceText, NOTICE_ROUTES, signInNoticeDue } from '../src/lib/signin';

const ua = {
  chromeWin: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
  edge: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0',
  firefoxLinux: 'Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0',
  safariMac: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15',
  safariPhone: 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1',
  chromeIPad: 'Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0 Mobile/15E148 Safari/604.1',
  firefoxIOS: 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/133.0 Mobile/15E148 Safari/605.1.15',
  samsung: 'Mozilla/5.0 (Linux; Android 14; SM-S911B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/25.0 Chrome/121.0.0.0 Mobile Safari/537.36',
  opera: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 OPR/115.0.0.0',
  chromebook: 'Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
};

describe('describeUA', () => {
  it('names common browsers and systems', () => {
    expect(describeUA(ua.chromeWin)).toEqual({ browser: 'Chrome', os: 'Windows' });
    expect(describeUA(ua.edge)).toEqual({ browser: 'Edge', os: 'Windows' });
    expect(describeUA(ua.firefoxLinux)).toEqual({ browser: 'Firefox', os: 'Linux' });
    expect(describeUA(ua.safariMac)).toEqual({ browser: 'Safari', os: 'macOS' });
    expect(describeUA(ua.safariPhone)).toEqual({ browser: 'Safari', os: 'iPhone' });
    expect(describeUA(ua.chromeIPad)).toEqual({ browser: 'Chrome', os: 'iPad' });
    expect(describeUA(ua.firefoxIOS)).toEqual({ browser: 'Firefox', os: 'iPhone' });
    expect(describeUA(ua.samsung)).toEqual({ browser: 'Samsung Internet', os: 'Android' });
    expect(describeUA(ua.opera)).toEqual({ browser: 'Opera', os: 'Windows' });
    expect(describeUA(ua.chromebook)).toEqual({ browser: 'Chrome', os: 'ChromeOS' });
  });
  it('leaves unknown parts empty', () => {
    expect(describeUA('curl/8.5.0')).toEqual({ browser: '', os: '' });
    expect(describeUA('')).toEqual({ browser: '', os: '' });
    expect(describeUA(undefined as unknown as string)).toEqual({ browser: '', os: '' });
    expect(describeUA('SomeBot (Linux)')).toEqual({ browser: '', os: 'Linux' });
  });
  it('reads only the start of very long values', () => {
    expect(describeUA('x'.repeat(400) + ' Firefox/1')).toEqual({ browser: '', os: '' });
  });
});

describe('deviceText', () => {
  const t = (k: string, p?: Record<string, string>) => (p ? `${k}:${p.browser}/${p.os}` : k);
  it('joins browser and system', () => {
    expect(deviceText(ua.chromeWin, t)).toBe('signin.deviceOn:Chrome/Windows');
  });
  it('uses what is known, or a fallback', () => {
    expect(deviceText('SomeBot (Linux)', t)).toBe('Linux');
    expect(deviceText('Mozilla/5.0 Firefox/1', t)).toBe('Firefox');
    expect(deviceText('curl/8', t)).toBe('signin.unknownDevice');
  });
});

describe('signInNoticeDue', () => {
  const base = { route: 'dashboard', signedIn: true, mfaPending: false, fresh: true, signedInAt: 1000, seen: null as string | null };
  it('shows once after a fresh sign-in', () => {
    expect(signInNoticeDue(base)).toBe(true);
    expect(signInNoticeDue({ ...base, seen: '999' })).toBe(true);
    expect(signInNoticeDue({ ...base, seen: '1000' })).toBe(false);
  });
  it('waits for sign-in and two-step verification, and only fresh sign-ins', () => {
    expect(signInNoticeDue({ ...base, signedIn: false })).toBe(false);
    expect(signInNoticeDue({ ...base, mfaPending: true })).toBe(false);
    expect(signInNoticeDue({ ...base, fresh: false })).toBe(false);
    expect(signInNoticeDue({ ...base, signedInAt: 0 })).toBe(false);
  });
  it('never shows on screens others may see', () => {
    for (const r of ['present', 'screen', 'remote', 'embed', 'join', 'moderate']) expect(signInNoticeDue({ ...base, route: r })).toBe(false);
    for (const r of NOTICE_ROUTES) expect(signInNoticeDue({ ...base, route: r })).toBe(true);
  });
});
