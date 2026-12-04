import { describe, expect, it } from 'vitest';
import {
  bestWorstSets, confidenceAllowed, matrixPresets, matrixStep, pairwiseSchedule, phaseOf, pos100, rng, scaleValues, scoreText, snapMatrix,
} from '../src/lib/exercises';
import type { Slide } from '../src/lib/types';
import { quadrantOf } from '../src/lib/interactive';
import { editsOptions, exerciseProblems, newSlide, quadrantAreas, slideProblems } from '../src/lib/slides';

const items = (n: number) => Array.from({ length: n }, (_, i) => ({ id: `o${i + 1}`, label: `Item ${i + 1}` }));

describe('exercise schedules', () => {
  it('match the server exactly (pinned in internal/model/exercises_test.go)', () => {
    const bw: Slide = { id: 'slide1', type: 'best_worst', title: 'P', options: items(6), set_size: 3, rounds: 4 };
    const pw: Slide = { id: 'slide2', type: 'pairwise', title: 'P', options: items(4), rounds: 4 };
    expect(bestWorstSets(bw, 'abc')).toEqual([['o2', 'o3', 'o5'], ['o1', 'o6', 'o4'], ['o4', 'o6', 'o1'], ['o5', 'o3', 'o2']]);
    expect(pairwiseSchedule(pw, 'abc')).toEqual([['o4', 'o2'], ['o3', 'o1'], ['o2', 'o1'], ['o3', 'o4']]);
  });
  it('balance items and never repeat a pair', () => {
    const bw: Slide = { id: 'b', type: 'best_worst', title: 'P', options: items(8), set_size: 4, rounds: 4 };
    const seen = new Map<string, number>();
    for (const set of bestWorstSets(bw, 'p1')) {
      expect(new Set(set).size).toBe(4);
      for (const id of set) seen.set(id, (seen.get(id) ?? 0) + 1);
    }
    expect([...seen.values()]).toEqual(new Array(8).fill(2));
    const pw: Slide = { id: 'p', type: 'pairwise', title: 'P', options: items(5), rounds: 40 };
    const pairs = pairwiseSchedule(pw, 'p1');
    expect(pairs).toHaveLength(10);
    expect(new Set(pairs.map(([a, b]) => [a, b].sort().join()))).toHaveProperty('size', 10);
    expect(pairwiseSchedule(pw, 'p2')).not.toEqual(pairs);
  });
  it('are empty for other slides', () => {
    expect(bestWorstSets({ id: 'x', type: 'ranking', title: '' }, 'a')).toEqual([]);
    expect(bestWorstSets({ id: 'x', type: 'best_worst', title: '', options: items(3) }, 'a')).toEqual([]);
    expect(pairwiseSchedule({ id: 'x', type: 'pairwise', title: '', options: items(1), rounds: 1 }, 'a')).toEqual([]);
  });
  it('rng handles non-ASCII keys like Go (code points)', () => {
    const a = rng('åäö😀');
    const b = rng('åäö😀');
    expect(a()).toBe(b());
    expect(a()).toBeGreaterThanOrEqual(0);
  });
});

describe('positioning', () => {
  it('snaps, steps and maps quadrants', () => {
    expect(snapMatrix({}, 3.14159)).toBe(3.1);
    expect(snapMatrix({ steps: 5 }, 3.4)).toBe(2.5);
    expect(snapMatrix({ steps: 4 }, 3.4)).toBe(3.3333);
    expect(matrixStep({})).toBe(0.5);
    expect(matrixStep({ steps: 3 })).toBe(5);
    expect([quadrantOf({ x: 1, y: 9 }), quadrantOf({ x: 5, y: 5 }), quadrantOf({ x: 1, y: 1 }), quadrantOf({ x: 9, y: 4.9 })]).toEqual([0, 1, 2, 3]);
    expect(pos100(2.5)).toBe(25);
    expect(matrixPresets).toHaveLength(10);
  });
});

describe('editor helpers', () => {
  const t = (k: string) => k;
  it('flags exercise problems', () => {
    const qn = newSlide('quadrant_notes', t);
    expect(qn.categories?.map((c) => c.id)).toEqual(['a1', 'a2', 'a3', 'a4']);
    expect(quadrantAreas('', t)[0].label).toBe('editor.area 1');
    expect(exerciseProblems({ ...qn, categories: qn.categories!.slice(0, 3) })).toContain('editor.problem.areas');
    const pr = newSlide('prediction', t);
    expect(editsOptions(pr)).toBe(true);
    expect(exerciseProblems({ ...pr, correct: [] })).toContain('editor.problem.actual');
    expect(exerciseProblems({ ...pr, format: 'number', options: undefined, correct_value: undefined })).toContain('editor.problem.correctValue');
    expect(exerciseProblems({ ...pr, format: 'number', min_value: 5, max_value: 1 })).toContain('editor.problem.range');
    const ba = newSlide('before_after', t);
    expect(editsOptions(ba)).toBe(false);
    expect(exerciseProblems({ ...ba, format: 'scale', scale_min: 1, scale_max: 1 })).toContain('editor.problem.range');
    const bw = newSlide('best_worst', t);
    expect(exerciseProblems({ ...bw, set_size: 9 })).toContain('editor.problem.setSize');
    expect(exerciseProblems({ ...bw, rounds: 0 })).toContain('editor.problem.rounds');
    const pw = newSlide('pairwise', t);
    expect(exerciseProblems({ ...pw, rounds: 7 })).toContain('editor.problem.rounds');
    expect(exerciseProblems({ ...pw, options: items(21), rounds: 1 })).toContain('editor.problem.tooManyItems');
    expect(exerciseProblems({ id: 'm', type: 'matrix', title: 'x', steps: 1 })).toContain('editor.problem.steps');
    expect(slideProblems({ ...pw, options: [...pw.options!, { id: 'i', label: '', image: '/media/x' }] })).toContain('editor.problem.optionAlt');
  });
  it('accepts picture matches with a description', () => {
    const m: Slide = { id: 'q', type: 'quiz', quiz_kind: 'match', title: 'M', options: [{ id: 'a', label: 'A', match_image: '/media/1' }, { id: 'b', label: 'B', match: 'b' }] };
    expect(slideProblems(m)).toContain('editor.problem.matchAlt');
    m.options![0].match_alt = 'a lock';
    expect(slideProblems(m)).toEqual([]);
  });
});

describe('misc', () => {
  it('formats scores, phases and scales', () => {
    expect(scoreText(0.5)).toBe('+50');
    expect(scoreText(-0.25)).toBe('−25');
    expect(scoreText(0)).toBe('0');
    expect(phaseOf({ type: 'prediction' })).toBe('predict');
    expect(phaseOf({ type: 'prediction', phase: 'reflect' })).toBe('reflect');
    expect(phaseOf({ type: 'before_after', phase: 'after' })).toBe('after');
    expect(phaseOf({ type: 'before_after' })).toBe('before');
    expect(phaseOf({ type: 'quiz' })).toBe('');
    expect(scaleValues({ scale_min: 0, scale_max: 3 })).toEqual([0, 1, 2, 3]);
    expect(scaleValues({})).toEqual([1, 2, 3, 4, 5]);
    expect(confidenceAllowed({ type: 'yes_no' })).toBe(true);
    expect(confidenceAllowed({ type: 'ranking' })).toBe(false);
  });
});
