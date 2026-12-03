import { describe, expect, it } from 'vitest';
import { cacheName, cacheable, classify, precacheList, staleCaches, versionOf, CACHE_PREFIX, OFFLINE_URL, SHELL_URL, STATIC_FILES } from '../src/lib/swpolicy';

const O = 'https://plenum.example';
const u = (path: string, origin = O) => new URL(path, origin);
const nav = (path: string) => classify('GET', 'navigate', u(path), O);
const sub = (path: string) => classify('GET', 'cors', u(path), O);

describe('classify', () => {
  it('serves the offline shell only for participant pages', () => {
    for (const p of ['/j/123456', '/j/123456/', '/join/123 456', '/123456', '/1234', '/j/abc', '/MATH101', '/math101', '/QUIZ', '/q']) expect(nav(p)).toBe('participant');
    for (const p of ['/', '/present/abc', '/screen/abc', '/edit/abc', '/dashboard', '/admin', '/remote', '/login', '/results/x', '/123', '/j/1/2', '/1234567890123', '/catalogue', '/account', '/qr']) {
      expect(nav(p)).toBe('bypass');
    }
  });
  it('never touches API calls, streams, sockets, media or metrics', () => {
    for (const p of ['/api/v1/live/123456/stream?t=x', '/api/v1/live/123456/ws', '/api/v1/info', '/api/v1/themes', '/media/abc', '/metrics', '/healthz', '/readyz', '/sw.js']) {
      expect(sub(p)).toBe('bypass');
      expect(nav(p)).toBe('bypass');
    }
  });
  it('caches hashed assets and the static files', () => {
    expect(sub('/assets/index-abc.js')).toBe('asset');
    expect(sub('/assets/fonts/inter-latin.woff2')).toBe('asset');
    for (const p of STATIC_FILES.filter((f) => f !== SHELL_URL)) expect(sub(p)).toBe('static');
    expect(sub(SHELL_URL)).toBe('bypass');
    expect(sub('/logo.svg')).toBe('bypass');
  });
  it('ignores other methods and other origins', () => {
    expect(classify('POST', 'cors', u('/assets/a.js'), O)).toBe('bypass');
    expect(classify('HEAD', 'navigate', u('/j/123456'), O)).toBe('bypass');
    expect(classify('GET', 'navigate', u('/j/123456', 'https://evil.example'), O)).toBe('bypass');
    expect(classify('GET', 'no-cors', u('/assets/a.js', 'https://cdn.example'), O)).toBe('bypass');
  });
});

describe('cache versions', () => {
  it('names caches with the build version', () => {
    expect(cacheName('abc')).toBe(CACHE_PREFIX + 'abc');
  });
  it('finds stale Plenum caches but leaves others alone', () => {
    const cur = cacheName('v2');
    expect(staleCaches([cacheName('v1'), cur, 'other-app', cacheName('v0')], cur)).toEqual([cacheName('v1'), cacheName('v0')]);
    expect(staleCaches([], cur)).toEqual([]);
    expect(staleCaches([cur], cur)).toEqual([]);
  });
  it('derives a stable version that changes with any input', () => {
    const a = versionOf(['<html>', '/assets/index-1.js']);
    expect(a).toMatch(/^[0-9a-f]{16}$/);
    expect(versionOf(['<html>', '/assets/index-1.js'])).toBe(a);
    expect(versionOf(['<html>', '/assets/index-2.js'])).not.toBe(a);
    expect(versionOf(['<html>/assets/index-1.js'])).not.toBe(a); // part boundaries count
    expect(versionOf([])).toMatch(/^[0-9a-f]{16}$/);
  });
});

describe('precacheList', () => {
  const html = '<script type="module" crossorigin src="/assets/index-AbC.js"></script><link rel="stylesheet" crossorigin href="/assets/index-x_y.css"><link rel="modulepreload" href="/assets/vendor-1.js?v=2"><link rel="icon" href="/favicon.svg"><script src="https://cdn.example/x.js"></script>';
  it('lists the shell, offline page, static files and entry assets', () => {
    const l = precacheList(html);
    expect(l).toContain(SHELL_URL);
    expect(l).toContain(OFFLINE_URL);
    expect(l).toContain('/theme.css');
    expect(l).toContain('/assets/index-AbC.js');
    expect(l).toContain('/assets/index-x_y.css');
    expect(l).toContain('/assets/vendor-1.js');
    expect(l.some((x) => x.includes('cdn.example'))).toBe(false);
    expect(new Set(l).size).toBe(l.length);
  });
  it('adds the translation chunks but not operator views or fonts', () => {
    const l = precacheList(html, ['sv-Cwjq.js', 'fi-X1.js', 'Editor-abc.js', 'inter-latin.woff2', 'datachart-1.js', 'en-Z.js', 'index-AbC.js']);
    expect(l).toContain('/assets/sv-Cwjq.js');
    expect(l).toContain('/assets/fi-X1.js');
    expect(l).toContain('/assets/en-Z.js');
    expect(l).not.toContain('/assets/Editor-abc.js');
    expect(l).not.toContain('/assets/inter-latin.woff2');
    expect(l).not.toContain('/assets/datachart-1.js');
  });
  it('copes with an empty page', () => {
    expect(precacheList('')).toEqual(STATIC_FILES);
  });
});

describe('cacheable', () => {
  const res = (ok: boolean, type: string, cc: string | null = null) => ({ ok, type, headers: { get: (n: string) => (n === 'Cache-Control' ? cc : null) } });
  it('stores successful same-origin responses', () => {
    expect(cacheable(res(true, 'basic'))).toBe(true);
    expect(cacheable(res(true, 'default', 'no-cache'))).toBe(true);
  });
  it('refuses errors, opaque responses and no-store', () => {
    expect(cacheable(res(false, 'basic'))).toBe(false);
    expect(cacheable(res(true, 'opaque'))).toBe(false);
    expect(cacheable(res(true, 'cors'))).toBe(false);
    expect(cacheable(res(true, 'basic', 'private, no-store'))).toBe(false);
  });
});
