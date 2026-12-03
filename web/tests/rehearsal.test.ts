import { describe, expect, it } from 'vitest';
import {
  barWidth,
  busiestSlides,
  clampParticipants,
  consoleURL,
  duration,
  runBase,
  screenURL,
  shownSlides,
  skillKey,
  SKILLS,
  SPEEDS,
  startErrorKey,
  type RehearsalSummary,
} from '../src/lib/rehearsal';
import { match, needsAuth } from '../src/lib/router';
import { joinURL } from '../src/lib/code';
import en from '../src/i18n/en.json';

const summary: RehearsalSummary = {
  mode: 'rehearsal',
  seconds: 125,
  synthetic: 30,
  real_participants: 1,
  stats: { joined: 30, answers: 80, changed: 3, questions: 4, upvotes: 9, reactions: 12, refused: 0 },
  slides: [
    { index: 0, id: 'a', title: 'Intro', type: 'content', seconds: 20, responses: 0, interactions: 0 },
    { index: 1, id: 'b', title: 'Poll', type: 'multiple_choice', seconds: 60, responses: 27, interactions: 27 },
    { index: 2, id: 'c', title: 'Skipped', type: 'word_cloud', seconds: 0, responses: 0, interactions: 0 },
    { index: 3, id: 'd', title: 'Q&A', type: 'qa', seconds: 45, responses: 0, interactions: 13 },
  ],
  busiest: ['b', 'd', 'missing'],
};

describe('rehearsal helpers', () => {
  it('builds run paths and routes them to the console and screen', () => {
    expect(runBase('p1-abc')).toBe('/api/v1/rehearsals/p1-abc');
    expect(runBase('a/b')).toBe('/api/v1/rehearsals/a%2Fb');
    expect(match(consoleURL('p1-abc'))).toEqual({ name: 'rehearse', params: { rid: 'p1-abc' } });
    expect(match(screenURL('p1-abc'))).toEqual({ name: 'rehearsescreen', params: { rid: 'p1-abc' } });
    expect(needsAuth('rehearse')).toBe(true);
    expect(needsAuth('rehearsescreen')).toBe(true);
  });
  it('phones reach a 12-digit run code through the join shortcut', () => {
    expect(match('/123456789012')).toEqual({ name: 'join', params: { code: '123456789012' } });
    expect(match(new URL(joinURL('https://x.example', '123456789012')).pathname).name).toBe('join');
  });
  it('clamps the audience size', () => {
    expect(clampParticipants(30, 500)).toBe(30);
    expect(clampParticipants(1, 500)).toBe(5);
    expect(clampParticipants(9999, 500)).toBe(500);
    expect(clampParticipants(12.6, 500)).toBe(13);
    expect(clampParticipants(NaN, 500)).toBe(30);
    expect(clampParticipants(NaN, 10)).toBe(10);
    expect(clampParticipants(40, 0)).toBe(40);
  });
  it('maps skill values to presets', () => {
    expect(skillKey(0.6)).toBe('medium');
    expect(skillKey(0)).toBe('low');
    expect(skillKey(0.85)).toBe('high');
    for (const s of SKILLS) expect(en).toHaveProperty(['rehearsal.skill.' + s.key]);
    expect(SPEEDS[0]).toBe(0.5);
    expect(SPEEDS[SPEEDS.length - 1]).toBe(8);
  });
  it('formats durations', () => {
    expect(duration(0)).toBe('0s');
    expect(duration(-3)).toBe('0s');
    expect(duration(59.6)).toBe('1m 00s');
    expect(duration(125)).toBe('2m 05s');
    expect(duration(3 * 3600 + 7 * 60)).toBe('3h 07m');
  });
  it('summarises shown and busiest slides', () => {
    expect(shownSlides(summary).map((s) => s.id)).toEqual(['a', 'b', 'd']);
    expect(busiestSlides(summary).map((s) => s.id)).toEqual(['b', 'd']);
    const shown = shownSlides(summary);
    expect(barWidth(shown[1], shown)).toBe(100);
    expect(barWidth(shown[0], shown)).toBe(33);
    expect(barWidth(summary.slides[2], [summary.slides[2]])).toBe(0);
    expect(shownSlides({ ...summary, slides: undefined as never })).toEqual([]);
    expect(busiestSlides({ ...summary, busiest: undefined as never })).toEqual([]);
  });
  it('translates start errors', () => {
    for (const c of ['rehearsal_disabled', 'demo_disabled', 'rehearsal_busy', 'rate_limited']) {
      const k = startErrorKey(c);
      expect(k).not.toBe('');
      expect(en).toHaveProperty([k]);
    }
    expect(startErrorKey('bad_request')).toBe('');
    expect(startErrorKey(undefined)).toBe('');
  });
});
