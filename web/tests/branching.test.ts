import { describe, expect, it } from 'vitest';
import {
  END_SURVEY,
  branchTarget,
  conditionDefaults,
  conditionText,
  flowOverview,
  hasBranching,
  reachable,
  isBranchable,
  isSelfPaced,
  newRule,
  pruneBranches,
  ruleMatches,
  ruleProblem,
  surveyPath,
  targetText,
  targetsFrom,
} from '../src/lib/branching';
import type { Answer, Slide } from '../src/lib/types';

const t = (k: string, v?: Record<string, string | number>) => (v ? `${k}(${Object.values(v).join('|')})` : k);

// Mirrors survey() in internal/model/branching_test.go so both walks agree.
function survey(): Slide[] {
  return [
    { id: 'role', type: 'multiple_choice', title: 'Role?', options: [{ id: 'dev', label: 'Dev' }, { id: 'ops', label: 'Ops' }, { id: 'pm', label: 'PM' }],
      branching: { rules: [{ option: 'ops', goto: 'ops_q' }, { option: 'pm', goto: END_SURVEY }] } },
    { id: 'dev_q', type: 'scale', title: 'Rate the IDE', options: [{ id: 'ide', label: 'IDE' }], scale_min: 1, scale_max: 5,
      branching: { rules: [{ option: 'ide', min: 4, goto: 'num' }], otherwise: 'ops_q' } },
    { id: 'intro', type: 'content', title: 'Intro' },
    { id: 'ops_q', type: 'number', title: 'Pages per week', min_value: 0, max_value: 100, branching: { rules: [{ min: 10, max: 100, goto: 'form' }] } },
    { id: 'num', type: 'word_cloud', title: 'One word' },
    { id: 'form', type: 'form', title: 'About you', fields: [
      { id: 'team', label: 'Team', kind: 'single_choice', options: [{ id: 'red', label: 'Red' }, { id: 'blue', label: 'Blue' }] },
      { id: 'ok', label: 'Contact me', kind: 'checkbox' },
      { id: 'city', label: 'City', kind: 'short_text' },
      { id: 'stars', label: 'Stars', kind: 'rating' },
    ], branching: { rules: [
      { field: 'team', option: 'red', goto: 'last' },
      { field: 'ok', value: 'true', goto: 'last' },
      { field: 'city', value: 'Åbo', goto: END_SURVEY },
      { field: 'stars', max: 2, goto: END_SURVEY },
    ] } },
    { id: 'mid', type: 'open_text', title: 'Anything else?' },
    { id: 'quiz', type: 'quiz', title: 'Quiz', options: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }], correct: ['a'] },
    { id: 'last', type: 'multiple_choice', title: 'Again?', options: [{ id: 'y', label: 'Yes' }] },
  ];
}

const walk = (slides: Slide[], answers: Record<string, Answer> = {}) => surveyPath(slides, (id) => answers[id]).join(' ');

describe('surveyPath (same cases as the Go tests)', () => {
  const cases: [string, Record<string, Answer>, string][] = [
    ['defaults', {}, 'role dev_q ops_q num form mid last'],
    ['pm ends', { role: { choices: ['pm'] } }, 'role'],
    ['ops jumps', { role: { choices: ['ops'] } }, 'role ops_q num form mid last'],
    ['high rating', { dev_q: { scores: { ide: 4 } } }, 'role dev_q num form mid last'],
    ['low rating → otherwise', { dev_q: { scores: { ide: 3 } } }, 'role dev_q ops_q num form mid last'],
    ['number lower bound', { ops_q: { number: 10 } }, 'role dev_q ops_q form mid last'],
    ['number below', { ops_q: { number: 9.99 } }, 'role dev_q ops_q num form mid last'],
    ['form choice array', { form: { fields: { team: ['red'] } } }, 'role dev_q ops_q num form last'],
    ['form choice string', { form: { fields: { team: 'red' } } }, 'role dev_q ops_q num form last'],
    ['form checkbox', { form: { fields: { ok: true } } }, 'role dev_q ops_q num form last'],
    ['form text, case and spaces', { form: { fields: { city: '  ÅBO ' } } }, 'role dev_q ops_q num form'],
    ['form rating', { form: { fields: { stars: 2 } } }, 'role dev_q ops_q num form'],
    ['form rating above', { form: { fields: { stars: 3 } } }, 'role dev_q ops_q num form mid last'],
    ['first rule wins', { form: { fields: { team: ['red'], city: 'Åbo' } } }, 'role dev_q ops_q num form last'],
  ];
  for (const [name, answers, want] of cases) it(name, () => expect(walk(survey(), answers)).toBe(want));

  it('terminates on invalid run-time targets (no loops)', () => {
    const s: Slide[] = [
      { id: 'a', type: 'multiple_choice', title: '', branching: { otherwise: 'c' } },
      { id: 'b', type: 'multiple_choice', title: '', branching: { otherwise: 'a' } },
      { id: 'c', type: 'multiple_choice', title: '', branching: { otherwise: 'c' } },
      { id: 'd', type: 'multiple_choice', title: '', branching: { otherwise: 'zzz' } },
      { id: 'e', type: 'content', title: '' },
      { id: 'f', type: 'multiple_choice', title: '' },
    ];
    expect(walk(s)).toBe('a c d f');
    expect(walk([])).toBe('');
  });

  it('matches edge cases', () => {
    const f = survey()[5];
    expect(ruleMatches(f, { field: 'ok', value: 'false', goto: 'x' }, { fields: {} })).toBe(true);
    expect(ruleMatches(f, { field: 'ok', value: 'false', goto: 'x' }, { fields: { ok: true } })).toBe(false);
    expect(ruleMatches(f, { field: 'nope', value: 'x', goto: 'x' }, { fields: {} })).toBe(false);
    expect(ruleMatches(f, { field: 'city', value: 'x', goto: 'x' }, { fields: { city: ' ' } })).toBe(false);
    expect(ruleMatches(f, { field: 'team', option: 'red', goto: 'x' }, { fields: {} })).toBe(false);
    expect(ruleMatches(f, { field: 'stars', min: 1, goto: 'x' }, { fields: { stars: '3' } })).toBe(false);
    expect(ruleMatches(survey()[0], { option: 'dev', goto: 'x' }, undefined)).toBe(false);
    expect(ruleMatches(survey()[0], { goto: 'x' }, { choices: [] })).toBe(false);
    expect(ruleMatches(survey()[1], { goto: 'x', min: 1 }, { scores: { ide: 3 } })).toBe(false);
    expect(ruleMatches(survey()[3], { goto: 'x', max: 5 }, {})).toBe(false);
    expect(ruleMatches({ id: 'r', type: 'ranking', title: '' }, { option: 'a', goto: 'x' }, { order: ['a'] })).toBe(false);
    expect(branchTarget({ id: 'x', type: 'multiple_choice', title: '' }, undefined)).toBe('');
  });
});

describe('types', () => {
  it('self-paced and branchable types', () => {
    expect(isSelfPaced('quiz')).toBe(false);
    expect(isSelfPaced('content')).toBe(false);
    expect(isSelfPaced('pin')).toBe(true);
    expect(isBranchable('form')).toBe(true);
    expect(isBranchable('word_cloud')).toBe(false);
    expect(hasBranching(survey())).toBe(true);
    expect(hasBranching([])).toBe(false);
  });
  it('lists only forward self-paced targets', () => {
    expect(targetsFrom(survey(), 1).map((x) => x.id)).toEqual(['ops_q', 'num', 'form', 'mid', 'last']);
    expect(targetsFrom(survey(), 8)).toEqual([]);
  });
});

describe('pruneBranches (deleted slides, options, fields, moves)', () => {
  it('keeps a valid deck unchanged', () => {
    const s = survey();
    const r = pruneBranches(s);
    expect(r.removed).toBe(0);
    expect(r.slides[0]).toBe(s[0]);
  });
  it('drops rules to deleted slides', () => {
    const s = survey().filter((x) => x.id !== 'ops_q');
    const r = pruneBranches(s);
    expect(r.removed).toBe(2); // role → ops_q and dev_q otherwise → ops_q
    expect(r.slides[0].branching?.rules).toEqual([{ option: 'pm', goto: END_SURVEY }]);
    expect(r.slides[1].branching).toEqual({ rules: [{ option: 'ide', min: 4, goto: 'num' }] });
  });
  it('drops rules on deleted options and fields', () => {
    const s = survey();
    s[0].options = s[0].options!.filter((o) => o.id !== 'pm');
    s[5].fields = s[5].fields!.filter((f) => f.id !== 'city');
    s[5].fields![0].options = [{ id: 'green', label: 'Green' }];
    const r = pruneBranches(s);
    expect(r.removed).toBe(3);
    expect(r.slides[5].branching?.rules?.map((x) => x.field)).toEqual(['ok', 'stars']);
  });
  it('drops rules that became backward after a move', () => {
    const s = survey();
    const [ops] = s.splice(3, 1);
    s.splice(0, 0, ops); // ops_q is now first: role → ops_q points backwards
    const r = pruneBranches(s);
    expect(r.removed).toBe(2);
    expect(r.slides[1].branching?.rules?.length).toBe(1);
  });
  it('drops all skip logic when the type changes', () => {
    const s = survey();
    s[0] = { ...s[0], type: 'quiz' };
    s[1] = { ...s[1], type: 'word_cloud' };
    const r = pruneBranches(s);
    expect(r.removed).toBe(3);
    expect(r.slides[0].branching).toBeUndefined();
    expect(r.slides[1].branching).toEqual({ rules: [], otherwise: 'ops_q' });
  });
  it('removes empty branching and keeps statement-less scale rules for single statements', () => {
    const s: Slide[] = [
      { id: 'a', type: 'scale', title: '', options: [{ id: 's', label: 'S' }], branching: { rules: [{ min: 3, goto: 'b' }], otherwise: 'zzz' } },
      { id: 'b', type: 'multiple_choice', title: '', branching: { rules: [{ option: 'gone', goto: END_SURVEY }] } },
    ];
    const r = pruneBranches(s);
    expect(r.removed).toBe(2);
    expect(r.slides[0].branching).toEqual({ rules: [{ min: 3, goto: 'b' }] });
    expect(r.slides[1].branching).toBeUndefined();
  });
});

describe('editor helpers', () => {
  it('reports value problems', () => {
    const s = survey();
    expect(ruleProblem(s[3], { goto: 'x' })).toBe('branch.problem.range');
    expect(ruleProblem(s[3], { min: 5, max: 1, goto: 'x' })).toBe('branch.problem.order');
    expect(ruleProblem(s[1], { option: 'ide', min: 6, goto: 'x' })).toBe('branch.problem.scale');
    expect(ruleProblem(s[1], { option: 'ide', min: 2.5, goto: 'x' })).toBe('branch.problem.scale');
    expect(ruleProblem({ ...s[1], scale_min: undefined, scale_max: undefined }, { option: 'ide', max: 5, goto: 'x' })).toBe('');
    expect(ruleProblem(s[5], { field: 'city', value: ' ', goto: 'x' })).toBe('branch.problem.value');
    expect(ruleProblem(s[5], { field: 'stars', goto: 'x' })).toBe('branch.problem.range');
    expect(ruleProblem(s[5], { field: 'team', option: 'red', goto: 'x' })).toBe('');
    expect(ruleProblem(s[0], { option: 'dev', goto: 'x' })).toBe('');
  });
  it('creates sensible first rules', () => {
    const s = survey();
    expect(newRule(s, 0)).toEqual({ option: 'dev', goto: 'ops_q' });
    expect(newRule(s, 1)).toEqual({ option: 'ide', min: 5, goto: 'num' });
    expect(newRule(s, 3)).toEqual({ min: 0, goto: 'form' });
    expect(newRule(s, 5)).toEqual({ field: 'team', option: 'red', goto: 'last' });
    expect(newRule(s, 6).goto).toBe('last');
    expect(newRule(s, 8).goto).toBe(END_SURVEY);
    expect(newRule([{ id: 'n', type: 'number', title: '' }, { id: 's', type: 'scale', title: '' }], 0)).toEqual({ min: 0, goto: 's' });
    expect(newRule([{ id: 's', type: 'scale', title: '' }], 0)).toEqual({ option: undefined, min: 5, goto: END_SURVEY });
  });
  it('condition defaults per field kind', () => {
    expect(conditionDefaults({ id: 'f', label: '', kind: 'number', min: 3 })).toEqual({ min: 3 });
    expect(conditionDefaults({ id: 'f', label: '', kind: 'number' })).toEqual({ min: 0 });
    expect(conditionDefaults({ id: 'f', label: '', kind: 'rating' })).toEqual({ min: 4 });
    expect(conditionDefaults({ id: 'f', label: '', kind: 'checkbox' })).toEqual({ value: 'true' });
    expect(conditionDefaults({ id: 'f', label: '', kind: 'date' })).toEqual({ value: '' });
    expect(conditionDefaults(undefined)).toEqual({ value: '' });
    expect(newRule([{ id: 'f', type: 'form', title: '' }], 0)).toEqual({ field: undefined, value: '', goto: END_SURVEY });
  });
  it('describes conditions and targets as sentences', () => {
    const s = survey();
    expect(conditionText(s[0], s[0].branching!.rules![0], t)).toBe('branch.cond.choice(Ops)');
    expect(conditionText(s[1], { option: 'ide', min: 4, goto: '' }, t)).toBe('branch.cond.statement(IDE|branch.cond.atLeast(4))');
    expect(conditionText(s[1], { min: 4, max: 4, goto: '' }, t)).toBe('branch.cond.statement(IDE|branch.cond.equals(4))');
    expect(conditionText(s[3], { min: 1, max: 9, goto: '' }, t)).toBe('branch.cond.number(branch.cond.between(1|9))');
    expect(conditionText(s[3], { max: 9, goto: '' }, t)).toBe('branch.cond.number(branch.cond.atMost(9))');
    expect(conditionText(s[3], { goto: '' }, t)).toBe('branch.cond.number(branch.cond.atMost(0))');
    expect(conditionText(s[5], { field: 'team', option: 'blue', goto: '' }, t)).toBe('branch.cond.field(Team|Blue)');
    expect(conditionText(s[5], { field: 'team', option: 'gone', goto: '' }, t)).toBe('branch.cond.field(Team|?)');
    expect(conditionText(s[5], { field: 'stars', min: 4, goto: '' }, t)).toBe('branch.cond.statement(Stars|branch.cond.atLeast(4))');
    expect(conditionText(s[5], { field: 'ok', value: 'true', goto: '' }, t)).toBe('branch.cond.checked(Contact me)');
    expect(conditionText(s[5], { field: 'ok', value: 'false', goto: '' }, t)).toBe('branch.cond.unchecked(Contact me)');
    expect(conditionText(s[5], { field: 'city', value: 'Oslo', goto: '' }, t)).toBe('branch.cond.field(City|Oslo)');
    expect(conditionText(s[5], { field: 'zzz', goto: '' }, t)).toBe('?');
    expect(conditionText(s[4], { goto: '' }, t)).toBe('?');
    expect(targetText(s, '', t)).toBe('branch.next');
    expect(targetText(s, END_SURVEY, t)).toBe('branch.end');
    expect(targetText(s, 'last', t)).toBe('branch.slide(9|Again?)');
    expect(targetText(s, 'nope', t)).toBe('?');
    expect(targetText([{ id: 'a', type: 'content', title: '' }], 'a', t)).toBe('branch.slide(1|editor.untitled)');
  });
  it('builds a flow overview of self-paced slides only', () => {
    const f = flowOverview(survey(), t);
    expect(f.map((x) => x.slide.id)).toEqual(['role', 'dev_q', 'ops_q', 'num', 'form', 'mid', 'last']);
    expect(f[0].rules).toEqual([
      { condition: 'branch.cond.choice(Ops)', target: 'branch.slide(4|Pages per week)' },
      { condition: 'branch.cond.choice(PM)', target: 'branch.end' },
    ]);
    expect(f[1].then).toBe('branch.slide(4|Pages per week)');
    expect(f[3].then).toBe('branch.next');
    expect(f.filter((x) => x.unreachable)).toEqual([]);
  });
  it('finds slides no path leads to', () => {
    const s: Slide[] = [
      { id: 'a', type: 'multiple_choice', title: '', options: [{ id: 'x', label: 'X' }], branching: { rules: [{ option: 'x', goto: 'd' }], otherwise: 'c' } },
      { id: 'b', type: 'open_text', title: '' },
      { id: 'c', type: 'open_text', title: '', branching: { otherwise: END_SURVEY } },
      { id: 'ct', type: 'content', title: '' },
      { id: 'd', type: 'word_cloud', title: '' },
      { id: 'e', type: 'word_cloud', title: '', branching: { otherwise: 'zzz' } },
      { id: 'f', type: 'open_text', title: '' },
    ];
    expect([...reachable(s)].sort()).toEqual(['a', 'c', 'd', 'e', 'f']);
    expect(flowOverview(s, t).filter((x) => x.unreachable).map((x) => x.slide.id)).toEqual(['b']);
    expect(reachable([]).size).toBe(0);
  });
});

describe('yes/no and NPS conditions', () => {
  const slides: Slide[] = [
    { id: 'yn', type: 'yes_no', title: 'Coffee?', options: [{ id: 'yes', label: 'Yes' }, { id: 'no', label: 'No' }], branching: { rules: [{ option: 'no', goto: 'end' }] } },
    { id: 'np', type: 'nps', title: 'Recommend?', branching: { rules: [{ max: 6, goto: 'end' }] } },
    { id: 'fb', type: 'fill_blanks', title: 'Fill', cloze: 'I like ___' },
    { id: 'end', type: 'categorize', title: 'Sort' },
  ];
  it('match, describe and validate like the server', () => {
    for (const ty of ['yes_no', 'nps'] as const) expect(isBranchable(ty)).toBe(true);
    for (const ty of ['fill_blanks', 'categorize'] as const) {
      expect(isBranchable(ty)).toBe(false);
      expect(isSelfPaced(ty)).toBe(true);
    }
    expect(ruleMatches(slides[0], slides[0].branching!.rules![0], { choices: ['no'] })).toBe(true);
    expect(ruleMatches(slides[0], slides[0].branching!.rules![0], { choices: ['yes'] })).toBe(false);
    expect(ruleMatches(slides[1], slides[1].branching!.rules![0], { number: 3 })).toBe(true);
    expect(ruleMatches(slides[1], slides[1].branching!.rules![0], { number: 9 })).toBe(false);
    expect(surveyPath(slides, (id) => (id === 'yn' ? { choices: ['no'] } : undefined))).toEqual(['yn', 'end']);
    expect(surveyPath(slides, (id) => (id === 'yn' ? { choices: ['yes'] } : { number: 10 }))).toEqual(['yn', 'np', 'fb', 'end']);
    expect(conditionText(slides[0], { option: 'no', goto: 'end' }, t)).toBe('branch.cond.choice(No)');
    expect(conditionText(slides[1], { max: 6, goto: 'end' }, t)).toContain('branch.cond.number');
    expect(newRule(slides, 1)).toMatchObject({ max: 6 });
    expect(ruleProblem(slides[1], { goto: 'end' })).toBe('branch.problem.range');
    expect(ruleProblem(slides[1], { min: 8, max: 2, goto: 'end' })).toBe('branch.problem.order');
    expect(ruleProblem(slides[1], { min: 11, goto: 'end' })).toBe('branch.problem.scale');
    expect(ruleProblem(slides[1], { min: 2.5, goto: 'end' })).toBe('branch.problem.scale');
    expect(ruleProblem(slides[1], { min: 9, goto: 'end' })).toBe('');
    // A deleted yes/no option drops its rule.
    const pruned = pruneBranches([{ ...slides[0], options: [{ id: 'yes', label: 'Yes' }] }, ...slides.slice(1)]);
    expect(pruned.removed).toBe(1);
  });
});
