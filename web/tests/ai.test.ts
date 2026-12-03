import { describe, expect, it, vi } from 'vitest';
import { Api } from '../src/lib/api';
import { aiFollowUps, aiQuestions, aiStatus, aiSummary, disabledStatus, metaKey, normalizeFollowUps, normalizeMeta, normalizeStatus, normalizeSummary, optionLabels } from '../src/lib/ai';
import type { Slide } from '../src/lib/types';

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

describe('normalizeStatus', () => {
  it('is disabled unless the server says enabled: true', () => {
    expect(normalizeStatus(null)).toEqual(disabledStatus);
    expect(normalizeStatus({ enabled: 'yes', providers: [{ name: 'x' }] })).toEqual(disabledStatus);
  });
  it('keeps providers with names and residency labels', () => {
    const s = normalizeStatus({ enabled: true, providers: [{ name: 'local', kind: 'ollama', residency: 'local' }, { kind: 'x' }, 'junk'], residency: ['local', 5, ''] });
    expect(s).toEqual({ enabled: true, providers: [{ name: 'local', kind: 'ollama', residency: 'local' }], residency: ['local'] });
    expect(normalizeStatus({ enabled: true })).toEqual({ enabled: true, providers: [], residency: [] });
  });
});

describe('normalizeMeta and metaKey', () => {
  it('maps AI and fallback answers', () => {
    expect(normalizeMeta({ source: 'ai', provider: 'eu', residency: 'EU' })).toEqual({ source: 'ai', provider: 'eu', residency: 'EU' });
    expect(normalizeMeta({ source: 'fallback', reason: 'opted_out' })).toEqual({ source: 'fallback', reason: 'opted_out' });
    expect(normalizeMeta({ source: 'fallback', reason: '<script>' })).toEqual({ source: 'fallback', reason: 'unavailable' });
    expect(normalizeMeta(undefined)).toEqual({ source: 'fallback', reason: 'unavailable' });
    expect(metaKey({ source: 'ai' })).toBe('ai.generated');
    expect(metaKey({ source: 'fallback', reason: 'timeout' })).toBe('ai.fallback.timeout');
    expect(metaKey({ source: 'fallback' })).toBe('ai.fallback.unavailable');
  });
});

describe('normalizeSummary (untrusted output)', () => {
  it('bounds and type-checks every field', () => {
    const long = 'x'.repeat(5000);
    const s = normalizeSummary({
      ai: { source: 'ai', provider: 'p', residency: 'EU' },
      overview: long,
      items: 7.8,
      themes: [
        { title: 'Onboarding', summary: 'Slow', quotes: ['a', 3, '', 'b', 'c', 'd'], count: 4 },
        { title: '', summary: 'untitled' },
        null,
        ...Array.from({ length: 10 }, (_, i) => ({ title: 'T' + i, count: -1 })),
      ],
    });
    expect(s.overview.length).toBe(600);
    expect(s.items).toBe(7);
    expect(s.themes[0]).toEqual({ title: 'Onboarding', summary: 'Slow', quotes: ['a', 'b', 'c'], count: 4 });
    expect(s.themes.length).toBe(6);
    expect(s.themes[1]).toEqual({ title: 'T0', summary: '', quotes: [], count: 0 });
  });
  it('copes with garbage', () => {
    expect(normalizeSummary('nope')).toEqual({ ai: { source: 'fallback', reason: 'unavailable' }, overview: '', themes: [], items: 0 });
  });
});

describe('normalizeFollowUps', () => {
  it('keeps only suggestions with a slide title', () => {
    const slide = { id: 's', type: 'multiple_choice', title: 'Pick', options: [{ id: 'a', label: 'A' }, { id: 'b', label: '' }] } as Slide;
    const f = normalizeFollowUps({ ai: { source: 'ai' }, suggestions: [{ slide, rationale: 'why' }, { slide: null }, { slide: { title: 3 } }, 'x'] });
    expect(f.suggestions).toEqual([{ slide, rationale: 'why' }]);
    expect(optionLabels(slide)).toEqual(['A']);
    expect(optionLabels({ id: 'x', type: 'open_text', title: 'T' } as Slide)).toEqual([]);
    expect(normalizeFollowUps(null).suggestions).toEqual([]);
  });
});

describe('API calls', () => {
  it('fetches the status once and treats errors as disabled', async () => {
    const fetchFn = vi.fn().mockResolvedValueOnce(json({ enabled: true, providers: [{ name: 'l', kind: 'ollama', residency: 'local' }], residency: ['local'] }));
    const api = new Api(fetchFn);
    const a = await aiStatus(api, true);
    const b = await aiStatus(api);
    expect(a.enabled).toBe(true);
    expect(b).toBe(a);
    expect(fetchFn).toHaveBeenCalledTimes(1);
    fetchFn.mockResolvedValueOnce(json({ error: { code: 'unauthenticated' } }, 401));
    expect(await aiStatus(api, true)).toEqual(disabledStatus);
  });
  it('posts summary and follow-up requests with CSRF', async () => {
    const fetchFn = vi.fn()
      .mockResolvedValueOnce(json({ ai: { source: 'fallback', reason: 'empty' }, overview: '', themes: [], items: 0 }))
      .mockResolvedValueOnce(json({ ai: { source: 'ai' }, overview: 'o', themes: [], items: 1 }))
      .mockResolvedValueOnce(json({ ai: { source: 'ai' }, suggestions: [] }));
    const api = new Api(fetchFn);
    api.csrf = 'tok';
    expect((await aiSummary(api, 'p1', 's/1')).ai.reason).toBe('empty');
    expect((await aiSummary(api, 'p1')).overview).toBe('o');
    expect((await aiFollowUps(api, 'p1')).ai.source).toBe('ai');
    expect(fetchFn.mock.calls[0][0]).toBe('/api/v1/presentations/p1/ai/summary?slide=s%2F1');
    expect(fetchFn.mock.calls[1][0]).toBe('/api/v1/presentations/p1/ai/summary');
    expect(fetchFn.mock.calls[2][0]).toBe('/api/v1/presentations/p1/ai/followups');
    expect(fetchFn.mock.calls[2][1].method).toBe('POST');
    expect(fetchFn.mock.calls[2][1].headers['X-CSRF-Token']).toBe('tok');
  });
  it('sends the document for AI question drafts', async () => {
    const pres = { title: 'T', slides: [] };
    const fetchFn = vi.fn().mockResolvedValueOnce(json({ ai: { source: 'ai', provider: 'l', residency: 'local' }, presentation: pres, images: { found: 0, stored: 0, skipped: 0 } }));
    const api = new Api(fetchFn);
    const r = await aiQuestions(api, new URLSearchParams({ language: 'sv' }), '# A', 'text/plain');
    expect(r.ai).toEqual({ source: 'ai', provider: 'l', residency: 'local' });
    expect(r.presentation).toEqual(pres);
    expect(fetchFn.mock.calls[0][0]).toBe('/api/v1/ai/questions?language=sv');
    expect(fetchFn.mock.calls[0][1].headers['Content-Type']).toBe('text/plain');
  });
});
