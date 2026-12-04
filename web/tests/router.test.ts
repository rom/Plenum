import { describe, expect, it } from 'vitest';
import { match, needsAuth, pathChanged } from '../src/lib/router';

describe('router', () => {
  it('matches routes with params', () => {
    expect(match('/')).toEqual({ name: 'home', params: {} });
    expect(match('/j/123456')).toEqual({ name: 'join', params: { code: '123456' } });
    expect(match('/join/123456')).toEqual({ name: 'join', params: { code: '123456' } });
    expect(match('/edit/abc')).toEqual({ name: 'edit', params: { id: 'abc' } });
    expect(match('/present/abc/')).toEqual({ name: 'present', params: { id: 'abc' } });
    expect(match('//screen//abc')).toEqual({ name: 'screen', params: { id: 'abc' } });
    expect(match('/results/x?y=1#z')).toEqual({ name: 'results', params: { id: 'x' } });
    expect(match('/reset-password#token=abc')).toEqual({ name: 'reset', params: {} });
    expect(needsAuth('reset')).toBe(false);
    expect(match('/embed#e1:x')).toEqual({ name: 'embed', params: {} });
    expect(match('/embed/j/123456')).toEqual({ name: 'join', params: { code: '123456' } });
    expect(match('/embed/lti#t=abc')).toEqual({ name: 'lti', params: {} });
    expect(needsAuth('lti')).toBe(false);
    expect(match('/present-from?url=https%3A%2F%2Fx')).toEqual({ name: 'presentfrom', params: {} });
    expect(needsAuth('embed')).toBe(false);
    expect(needsAuth('presentfrom')).toBe(true);
    expect(needsAuth('moderate')).toBe(true);
    expect(needsAuth('speaker')).toBe(true);
    expect(match('/moderate/p1')).toEqual({ name: 'moderate', params: { id: 'p1' } });
    expect(match('/speaker/p1')).toEqual({ name: 'speaker', params: { id: 'p1' } });
  });
  it('decodes params and rejects malformed encodings', () => {
    expect(match('/edit/a%20b').params.id).toBe('a b');
    expect(match('/edit/%E0%A4%A').name).toBe('notfound');
  });
  it('treats a bare code as a join shortcut', () => {
    expect(match('/123456')).toEqual({ name: 'join', params: { code: '123456' } });
    expect(match('/123').name).toBe('notfound');
    expect(match('/MATH101')).toEqual({ name: 'join', params: { code: 'MATH101' } });
    expect(match('/math101')).toEqual({ name: 'join', params: { code: 'math101' } });
    expect(match('/QUIZ')).toEqual({ name: 'join', params: { code: 'QUIZ' } });
    expect(match('/dashbord').name).toBe('notfound');
  });
  it('routes the QR join page', () => {
    expect(match('/q')).toEqual({ name: 'qrjoin', params: {} });
    expect(match('/q#abcdefghijkmnpqr')).toEqual({ name: 'qrjoin', params: {} });
  });
  it('returns notfound for unknown paths', () => {
    expect(match('/nope').name).toBe('notfound');
    expect(match('/edit').name).toBe('notfound');
    expect(match('').name).toBe('home');
  });
  it('knows which views need auth', () => {
    expect(needsAuth('dashboard')).toBe(true);
    expect(needsAuth('join')).toBe(false);
    expect(needsAuth('home')).toBe(false);
  });
});

describe('pathChanged', () => {
  it('ignores a change of the fragment alone', () => {
    expect(pathChanged('/admin', '/admin#settings-moderation')).toBe(false);
    expect(pathChanged('/admin#a', '/admin#b')).toBe(false);
  });
  it('sees a new path or query', () => {
    expect(pathChanged('/admin', '/dashboard')).toBe(true);
    expect(pathChanged('/admin', '/admin?tab=x')).toBe(true);
    expect(pathChanged('/admin?tab=x#a', '/admin#a')).toBe(true);
  });
});
