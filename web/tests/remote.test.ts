import { describe, expect, it } from 'vitest';
import { isRemoteToken, remoteControls, remoteQuestions, takeRemoteToken } from '../src/lib/remote';
import type { LiveState, QuestionView, Slide } from '../src/lib/types';

const tok = 'r1:abcdefgh23456789:userid1234567890:1767225600:AbC-dEf_GhIjKlMn.' + 'x'.repeat(32);

describe('remote token', () => {
  it('recognises the token shape', () => {
    expect(isRemoteToken(tok)).toBe(true);
    for (const bad of ['', 'abc', 'r2:' + tok.slice(3), tok + ' ', tok.replace('.', ''), '<script>', null, 42, tok.replace(':', '/')]) {
      expect(isRemoteToken(bad)).toBe(false);
    }
    expect(isRemoteToken('r1:' + 'a'.repeat(500) + '.' + 'x'.repeat(32))).toBe(false);
  });
  it('prefers a token from the fragment and reports it', () => {
    expect(takeRemoteToken('#' + tok, null)).toEqual({ token: tok, fromHash: true });
    expect(takeRemoteToken('#' + encodeURIComponent(tok), 'old')).toEqual({ token: tok, fromHash: true });
  });
  it('falls back to the stored token', () => {
    expect(takeRemoteToken('', tok)).toEqual({ token: tok, fromHash: false });
    expect(takeRemoteToken('#garbage', tok)).toEqual({ token: tok, fromHash: false });
    expect(takeRemoteToken('#%E0%A4%A', tok)).toEqual({ token: tok, fromHash: false });
  });
  it('gives nothing without a valid token', () => {
    expect(takeRemoteToken('', null)).toEqual({ token: null, fromHash: false });
    expect(takeRemoteToken('#x', 'also bad')).toEqual({ token: null, fromHash: false });
    expect(takeRemoteToken(undefined as unknown as string, null)).toEqual({ token: null, fromHash: false });
  });
});

describe('remoteControls', () => {
  const st = (over: Partial<LiveState> = {}): LiveState => ({ active: true, slide_index: 0, results_visible: true, locked: false, revealed: false, ...over });
  const slide = (type: string, over: Partial<Slide> = {}) => ({ id: 's', type, title: 'T', ...over }) as Slide;
  it('shows nothing for content slides or without state', () => {
    expect(remoteControls(slide('content'), st())).toEqual({ results: false, lock: false, reveal: false, timer: false, phase: '' });
    expect(remoteControls(undefined, st()).results).toBe(false);
    expect(remoteControls(slide('multiple_choice'), undefined).results).toBe(false);
  });
  it('offers results and lock for polls', () => {
    expect(remoteControls(slide('multiple_choice'), st())).toEqual({ results: true, lock: true, reveal: false, timer: false, phase: '' });
  });
  it('offers reveal and timer for quizzes until revealed', () => {
    expect(remoteControls(slide('quiz'), st())).toEqual({ results: true, lock: false, reveal: true, timer: true, phase: '' });
    expect(remoteControls(slide('quiz'), st({ revealed: true })).reveal).toBe(false);
  });
  it('offers reveal for number guesses with a correct value', () => {
    expect(remoteControls(slide('number', { correct_value: 0 }), st()).reveal).toBe(true);
    expect(remoteControls(slide('number'), st()).reveal).toBe(false);
  });
  it('moves prediction and before/after phases', () => {
    expect(remoteControls(slide('prediction'), st(), 'predict')).toMatchObject({ reveal: true, phase: '' });
    expect(remoteControls(slide('prediction'), st(), 'reflect')).toMatchObject({ reveal: false, phase: 'predict' });
    expect(remoteControls(slide('before_after'), st()).phase).toBe('after');
    expect(remoteControls(slide('before_after'), st(), 'after').phase).toBe('before');
  });
});

describe('remoteQuestions', () => {
  it('puts pending first and hidden last, stable otherwise', () => {
    const q = (id: string, status: string) => ({ id, status, body: id, votes: 0, created_at: 0 }) as QuestionView;
    const out = remoteQuestions([q('a', 'visible'), q('b', 'hidden'), q('c', 'pending'), q('d', 'answered'), q('e', 'pending')]);
    expect(out.map((x) => x.id)).toEqual(['c', 'e', 'a', 'd', 'b']);
    expect(remoteQuestions(undefined)).toEqual([]);
  });
});
