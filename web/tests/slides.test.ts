import { describe, expect, it } from 'vitest';
import { convertSlide, duplicateSlide, isInteractive, localID, move, newSlide, slideProblems, slideTypes, typeIcon } from '../src/lib/slides';
import { sampleResults } from '../src/lib/sample';

const t = (k: string) => k;

describe('slides', () => {
  it('creates valid defaults for every type', () => {
    for (const ty of slideTypes) {
      const s = newSlide(ty, t);
      expect(s.type).toBe(ty);
      expect(s.id).toMatch(/^[A-Za-z0-9_-]{1,32}$/);
      expect(typeIcon[ty]).toBeTruthy();
      if (ty !== 'content' && ty !== 'leaderboard') expect(slideProblems(s)).toEqual([]);
    }
  });
  it('generates unique ids', () => {
    const ids = new Set(Array.from({ length: 2000 }, () => localID()));
    expect(ids.size).toBe(2000);
  });
  it('knows interactive types', () => {
    expect(isInteractive('quiz')).toBe(true);
    expect(isInteractive('content')).toBe(false);
    expect(isInteractive(undefined)).toBe(false);
  });
  it('moves items and ignores invalid moves', () => {
    expect(move([1, 2, 3], 0, 2)).toEqual([2, 3, 1]);
    expect(move([1, 2, 3], 2, 0)).toEqual([3, 1, 2]);
    expect(move([1, 2, 3], 1, 1)).toEqual([1, 2, 3]);
    expect(move([1, 2, 3], -1, 1)).toEqual([1, 2, 3]);
    expect(move([1, 2, 3], 0, 9)).toEqual([1, 2, 3]);
  });
  it('reports problems', () => {
    const mc = newSlide('multiple_choice', t);
    expect(slideProblems({ ...mc, title: '  ' })).toContain('editor.problem.title');
    expect(slideProblems({ ...mc, options: [] })).toContain('editor.problem.options');
    expect(slideProblems({ ...mc, options: [{ id: 'a', label: ' ' }] })).toContain('editor.problem.emptyOption');
    expect(slideProblems({ ...mc, options: [{ id: 'a', label: '', image: '/media/x' }] })).toEqual([]);
    const q = newSlide('quiz', t);
    expect(slideProblems({ ...q, correct: ['nope'] })).toContain('editor.problem.correct');
    expect(slideProblems({ ...q, correct: undefined })).toContain('editor.problem.correct');
    expect(slideProblems({ ...newSlide('ranking', t), options: [{ id: 'a', label: 'x' }] })).toContain('editor.problem.options');
    const ct = newSlide('content', t);
    expect(slideProblems({ ...ct, data_chart: { type: 'radar', labels: ['a'], series: [{ name: 's', values: [1] }] } })).toContain('chart.problem.radar');
    expect(slideProblems({ ...ct, data_chart: { type: 'column', labels: ['a'], series: [{ name: 's', values: [1] }] } })).toEqual([]);
  });
  it('converts between types keeping compatible data', () => {
    const mc = { ...newSlide('multiple_choice', t), title: 'Q', notes: 'n' };
    const q = convertSlide(mc, 'quiz', t);
    expect(q.id).toBe(mc.id);
    expect(q.title).toBe('Q');
    expect(q.options).toHaveLength(3);
    expect(q.correct).toEqual([mc.options![0].id]);
    const wc = convertSlide(mc, 'word_cloud', t);
    expect(wc.options).toBeUndefined();
    const single = convertSlide({ ...mc, options: [{ id: 'x', label: 'only' }] }, 'quiz', t);
    expect(single.options).toHaveLength(2);
    const fromEmpty = convertSlide({ ...newSlide('content', t), title: '' }, 'scale', t);
    expect(fromEmpty.title).toBe('editor.default.scale');
  });
  it('duplicates with fresh ids and remapped correct answers', () => {
    const q = newSlide('quiz', t);
    const d = duplicateSlide(q);
    expect(d.id).not.toBe(q.id);
    expect(d.options!.map((o) => o.id)).not.toEqual(q.options!.map((o) => o.id));
    expect(d.correct).toEqual([d.options![0].id]);
    const c = duplicateSlide(newSlide('content', t));
    expect(c.options).toBeUndefined();
    const keep = duplicateSlide({ ...q, correct: ['ghost'] });
    expect(keep.correct).toEqual(['ghost']);
  });
  it('sample results are deterministic and type-shaped', () => {
    for (const ty of slideTypes) {
      const s = newSlide(ty, t);
      const a = sampleResults(s);
      expect(a).toEqual(sampleResults(s));
      expect(a.type).toBe(ty);
    }
    const mc = newSlide('multiple_choice', t);
    expect(sampleResults(mc).options!.reduce((x, o) => x + o.count, 0)).toBe(sampleResults(mc).respondents);
    expect(sampleResults({ ...mc, id: '', title: '', options: [] }).options).toEqual([]);
    const sc = sampleResults({ ...newSlide('scale', t), scale_min: undefined, scale_max: undefined, options: [{ id: 'a', label: '' }] });
    expect(sc.statements![0].histogram).toHaveLength(5);
    expect(sc.statements![0].label).toBe('…');
    expect(sampleResults({ ...newSlide('ranking', t), options: [{ id: 'a', label: '' }] }).ranking![0].label).toBe('…');
    expect(sampleResults({ ...newSlide('quiz', t), options: [{ id: 'a', label: '' }] }).options![0].label).toBe('…');
  });
});
