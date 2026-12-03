import { describe, expect, it } from 'vitest';
import { match, needsAuth } from '../src/lib/router';
import {
  LATEST,
  barPercent,
  defaultShareInput,
  inFrame,
  isShareToken,
  shareBody,
  shareProblem,
  shareProblems,
  tokenFromPath,
  wordSize,
} from '../src/lib/resultshare';

const tok = 'r1_' + 'a'.repeat(40) + '-_Z';

describe('result sharing links', () => {
  it('routes /s/<token> without an account', () => {
    expect(match('/s/' + tok)).toEqual({ name: 'sharedresults', params: { token: tok } });
    expect(needsAuth('sharedresults')).toBe(false);
  });

  it('recognises tokens and rejects tampered ones', () => {
    expect(isShareToken(tok)).toBe(true);
    expect(isShareToken(tok.slice(0, -1))).toBe(false);
    expect(isShareToken(tok + 'x')).toBe(false);
    expect(isShareToken('e1_' + tok.slice(3))).toBe(false);
    expect(isShareToken(tok.slice(0, -1) + '!')).toBe(false);
    expect(isShareToken(42)).toBe(false);
    expect(tokenFromPath('/s/' + tok)).toBe(tok);
    expect(tokenFromPath('/s/' + tok + '/')).toBe(tok);
    expect(tokenFromPath('/s/nope')).toBeNull();
    expect(tokenFromPath('/x/' + tok)).toBeNull();
  });

  it('maps API errors to friendly problems', () => {
    expect(shareProblem(404, 'share_invalid')).toBe('invalid');
    expect(shareProblem(410, 'share_revoked')).toBe('revoked');
    expect(shareProblem(410, 'share_expired')).toBe('expired');
    expect(shareProblem(410, 'share_erased')).toBe('erased');
    expect(shareProblem(410, 'share_unavailable')).toBe('unavailable');
    expect(shareProblem(429, 'rate_limited')).toBe('busy');
    expect(shareProblem(404, '')).toBe('invalid');
    expect(shareProblem(410, '')).toBe('unavailable');
    expect(shareProblem(429, '')).toBe('busy');
    expect(shareProblem(500, 'internal')).toBe('error');
  });

  it('validates the create form', () => {
    const s = defaultShareInput();
    expect(s.sessions).toEqual([LATEST]);
    expect(shareProblems(s)).toEqual(['rshare.needLabel']);
    s.label = '  Board  ';
    expect(shareProblems(s)).toEqual([]);
    s.sessions = [];
    expect(shareProblems(s)).toContain('rshare.needSession');
    s.sessions = Array.from({ length: 11 }, (_, i) => 's' + i);
    expect(shareProblems(s)).toContain('rshare.tooManySessions');
    s.sessions = [LATEST];
    s.questions = false;
    expect(shareProblems(s)).toEqual(['rshare.needSection']);
    s.leaderboard = 'anonymous';
    s.leaderboard_size = 11;
    expect(shareProblems(s)).toEqual(['rshare.badLeaderboard']);
    s.leaderboard_size = 1.5;
    expect(shareProblems(s)).toEqual(['rshare.badLeaderboard']);
    s.leaderboard_size = 3;
    expect(shareProblems(s)).toEqual([]);
    s.breakdowns = [{ source: 'a', target: 'a' }];
    expect(shareProblems(s)).toContain('rshare.badBreakdown');
  });

  it('builds the request body', () => {
    const s = defaultShareInput();
    s.label = '  ' + 'x'.repeat(200);
    const b = shareBody(s);
    expect(b.label.length).toBe(120);
    expect('leaderboard_size' in b).toBe(false);
    s.leaderboard = 'top';
    expect(shareBody(s).leaderboard_size).toBe(5);
  });

  it('sizes bars and words', () => {
    expect(barPercent(5, 10)).toBe(50);
    expect(barPercent(20, 10)).toBe(100);
    expect(barPercent(-1, 10)).toBe(0);
    expect(barPercent(1, 0)).toBe(0);
    expect(barPercent(NaN, 10)).toBe(0);
    expect(wordSize(4, 4)).toBe(2.6);
    expect(wordSize(0, 4)).toBe(1);
    expect(wordSize(1, 0)).toBe(1);
  });

  it('detects frames', () => {
    const w = { self: 1, top: 1 };
    expect(inFrame(w)).toBe(false);
    expect(inFrame({ self: 1, top: 2 })).toBe(true);
    expect(inFrame(undefined)).toBe(false);
    const hostile = {
      self: 1,
      get top(): unknown {
        throw new Error('cross-origin');
      },
    };
    expect(inFrame(hostile)).toBe(true);
  });
});
