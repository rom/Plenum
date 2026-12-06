import { describe, expect, it } from 'vitest';
import { deckProblems, estimateSeconds, expectedSeconds, notShown, paceOf, rehearsalTips, summaryCSV, type RehearsalSummary, type SlideSummary } from '../src/lib/rehearsal';
import type { Slide } from '../src/lib/types';
import en from '../src/i18n/en.json';

const row = (index: number, over: Partial<SlideSummary> = {}): SlideSummary => ({ index, id: 's' + index, title: 'Slide ' + index, type: 'multiple_choice', seconds: 60, responses: 10, interactions: 10, ...over });
const sum = (slides: SlideSummary[], over: Partial<RehearsalSummary> = {}): RehearsalSummary => ({
  mode: 'rehearsal', seconds: slides.reduce((a, s) => a + s.seconds, 0), synthetic: 20, real_participants: 0,
  stats: { joined: 20, answers: 0, changed: 0, questions: 0, upvotes: 0, reactions: 0, refused: 0 }, slides, busiest: [], ...over,
});

describe('rehearsal summary', () => {
  it('expects a time per slide from its timer or its kind', () => {
    expect(expectedSeconds({ type: 'multiple_choice', planned: 45 })).toBe(45);
    expect(expectedSeconds({ type: 'multiple_choice' })).toBe(60);
    expect(expectedSeconds({ type: 'content' })).toBe(30);
    expect(expectedSeconds({ type: 'leaderboard' })).toBe(20);
    expect(expectedSeconds({ type: 'quiz', planned: 20 })).toBe(35);
    expect(expectedSeconds({ type: 'quiz' })).toBe(35);
    expect(estimateSeconds(sum([row(0, { planned: 30 }), row(1, { type: 'content' }), row(2, { hidden: true })]))).toBe(60);
  });

  it('compares time spent with the plan', () => {
    expect(paceOf(100, 60)).toBe('over');
    expect(paceOf(20, 60)).toBe('under');
    expect(paceOf(60, 60)).toBe('ok');
    expect(paceOf(60, 0)).toBe('none');
    expect(paceOf(0, 60)).toBe('none');
  });

  it('separates skipped and hidden slides', () => {
    const s = sum([row(0), row(1, { seconds: 0, responses: 0 }), row(2, { seconds: 0, responses: 0, hidden: true }), row(3, { seconds: 0, responses: 2 })]);
    const m = notShown(s);
    expect(m.skipped.map((x) => x.id)).toEqual(['s1']);
    expect(m.hidden.map((x) => x.id)).toEqual(['s2']);
  });

  it('finds problems in the deck', () => {
    const slides: Slide[] = [
      { id: 'a', type: 'multiple_choice', title: 'Q', options: [{ id: 'o1', label: '' }, { id: 'o2', label: 'B' }], timer: 30 },
      { id: 'b', type: 'multiple_choice', title: 'Q2', options: [{ id: 'o1', label: 'A' }, { id: 'o2', label: 'B' }] },
      { id: 'c', type: 'content', title: 'x'.repeat(130), image: 'icon:rocket', body: 'y'.repeat(700) },
      { id: 'd', type: 'image_choice', title: 'Pick', options: [{ id: 'o1', label: 'z'.repeat(90), image: '/media/abc' }, { id: 'o2', label: 'B' }], timer: 20 },
    ] as Slide[];
    const p = deckProblems(slides);
    const by = Object.fromEntries(p.map((x) => [x.id, x.keys]));
    expect(by.a).toContain('editor.problem.emptyOption');
    expect(by.b).toContain('rehearsal.problem.noTimer');
    expect(by.c).toEqual(expect.arrayContaining(['rehearsal.problem.alt', 'rehearsal.problem.longTitle', 'rehearsal.problem.longBody']));
    expect(by.d).toEqual(expect.arrayContaining(['rehearsal.problem.optionAlt', 'rehearsal.problem.longOption']));
    for (const x of p) for (const k of x.keys) expect((en as Record<string, string>)[k], k).toBeTruthy();
    // A deck mostly without timers does not ask for one.
    expect(deckProblems([slides[1], { ...slides[1], id: 'e' }, { ...slides[0], id: 'f', options: [{ id: 'o1', label: 'A' }, { id: 'o2', label: 'B' }] }] as Slide[])).toEqual([]);
  });

  it('gives tips from what happened', () => {
    expect(rehearsalTips(sum([row(0, { planned: 60 })]), [])).toEqual(['rehearsal.tip.allGood']);
    const tips = rehearsalTips(sum([row(0, { planned: 30, seconds: 200, responses: 3 }), row(1, { seconds: 0, responses: 0 })]), [{ index: 0, id: 's0', title: '', keys: ['x'] }]);
    expect(tips).toEqual(['rehearsal.tip.overTime', 'rehearsal.tip.overSlide', 'rehearsal.tip.skipped', 'rehearsal.tip.lowResponses', 'rehearsal.tip.problems']);
    for (const k of tips) expect((en as Record<string, string>)[k]).toBeTruthy();
  });

  it('exports the table as safe CSV', () => {
    const csv = summaryCSV(sum([row(0, { title: '=HYPERLINK("x")', planned: 30, mini: [{ label: 'Yes, "really"', count: 4 }] }), row(1, { hidden: true })]));
    const lines = csv.trim().split('\n');
    expect(lines[0]).toBe('slide,title,type,seconds,planned,hidden,responses,top answer');
    expect(lines[1]).toBe('1,"\'=HYPERLINK(""x"")",multiple_choice,60,30,,10,"Yes, ""really"" (4)"');
    expect(lines[2]).toContain(',yes,');
  });
});
