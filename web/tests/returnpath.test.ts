import { describe, expect, it } from 'vitest';
import { currentReturn, DEFAULT_RETURN, MAX_RETURN_LEN, returnTarget, safeReturnPath, ssoStartURL } from '../src/lib/returnpath';

const O = 'https://plenum.example.org';
const drive = '/import/google?state=%7B%22ids%22%3A%5B%221AbC%22%5D%2C%22action%22%3A%22open%22%2C%22userId%22%3A%22123%22%7D';

describe('safeReturnPath', () => {
  it('keeps same-origin paths with their query', () => {
    expect(safeReturnPath('/dashboard', O)).toBe('/dashboard');
    expect(safeReturnPath('/edit/abc-123', O)).toBe('/edit/abc-123');
    expect(safeReturnPath(drive, O)).toBe(drive);
    expect(safeReturnPath('/results/x?tab=2&q=a%2Fb%2F%2Fc', O)).toBe('/results/x?tab=2&q=a%2Fb%2F%2Fc');
  });

  it('drops the fragment', () => {
    expect(safeReturnPath('/admin?x=1#users', O)).toBe('/admin?x=1');
    expect(safeReturnPath('/admin#users', O)).toBe('/admin');
  });

  it.each([
    ['empty', ''],
    ['protocol-relative', '//evil.example'],
    ['protocol-relative with path', '//evil.example/dashboard'],
    ['backslash', '/\\evil.example'],
    ['backslash later', '/a\\b'],
    ['absolute URL', 'https://evil.example/'],
    ['javascript URL', 'javascript:alert(1)'],
    ['data URL', 'data:text/html,hi'],
    ['relative', 'dashboard'],
    ['encoded slashes', '/%2F%2Fevil.example'],
    ['encoded slash then slash', '/%2F/evil.example'],
    ['encoded backslash', '/%5Cevil.example'],
    ['raw newline', '/a\nb'],
    ['raw tab', '/\t/evil.example'],
    ['encoded newline', '/a%0d%0aSet-Cookie:x'],
    ['encoded newline in query', '/a?x=%0a'],
    ['encoded NUL', '/a%00'],
    ['space', '/a b'],
    ['unicode', '/ä'],
    ['malformed encoding', '/a%zz'],
    ['the login page', '/login?next=/login'],
    ['too long', '/' + 'a'.repeat(MAX_RETURN_LEN)],
  ])('refuses %s', (_name, raw) => {
    expect(safeReturnPath(raw, O)).toBeNull();
  });

  it('accepts up to the length limit', () => {
    const p = '/' + 'a'.repeat(MAX_RETURN_LEN - 1);
    expect(safeReturnPath(p, O)).toBe(p);
  });

  it('refuses null and undefined', () => {
    expect(safeReturnPath(null, O)).toBeNull();
    expect(safeReturnPath(undefined, O)).toBeNull();
  });
});

describe('returnTarget', () => {
  it('falls back to the default page', () => {
    expect(returnTarget('//evil.example', O)).toBe(DEFAULT_RETURN);
    expect(returnTarget(null, O)).toBe(DEFAULT_RETURN);
    expect(returnTarget(drive, O)).toBe(drive);
  });
});

describe('ssoStartURL', () => {
  it('passes the return path on, except the default', () => {
    expect(ssoStartURL('/api/v1/auth/oidc/start', DEFAULT_RETURN)).toBe('/api/v1/auth/oidc/start');
    expect(ssoStartURL('/api/v1/auth/saml/start', drive)).toBe('/api/v1/auth/saml/start?next=' + encodeURIComponent(drive));
  });
});

describe('currentReturn', () => {
  it('joins path and query', () => {
    expect(currentReturn({ pathname: '/import/google', search: '?state=x' })).toBe('/import/google?state=x');
  });
});
