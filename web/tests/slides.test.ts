import { describe, expect, it } from 'vitest';
import { convertSlide, duplicateSlide, fieldKinds, hasOptionList, isInteractive, localID, move, newField, newSlide, parseNumber, slideProblems, slideTypes, typeIcon } from '../src/lib/slides';
import { sampleResults } from '../src/lib/sample';

const t = (k: string) => k;

describe('slides', () => {
  it('creates valid defaults for every type', () => {
    for (const ty of slideTypes) {
      const s = newSlide(ty, t);
      expect(s.type).toBe(ty);
      expect(s.id).toMatch(/^[A-Za-z0-9_-]{1,32}$/);
      expect(typeIcon[ty]).toBeTruthy();
      // A new image choice slide waits for its pictures to be uploaded.
      if (ty === 'image_choice') expect(slideProblems(s)).toEqual(['editor.problem.optionImage', 'editor.problem.optionAlt']);
      else if (ty !== 'content' && ty !== 'leaderboard') expect(slideProblems(s)).toEqual([]);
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

describe('newer interactive types', () => {
  it('are interactive and have option lists where needed', () => {
    for (const ty of ['points', 'number', 'matrix', 'pin', 'form'] as const) expect(isInteractive(ty)).toBe(true);
    expect(hasOptionList('points')).toBe(true);
    expect(hasOptionList('matrix')).toBe(true);
    expect(hasOptionList('form')).toBe(false);
    expect(hasOptionList('pin')).toBe(false);
  });
  it('new slides are usable immediately', () => {
    expect(newSlide('points', t).budget).toBe(100);
    expect(newSlide('number', t)).toMatchObject({ min_value: 0, max_value: 100, step: 1 });
    expect(newSlide('matrix', t).quadrants).toHaveLength(4);
    expect(newSlide('pin', t).max_pins).toBe(1);
    const f = newSlide('form', t);
    expect(f.fields!.map((x) => x.kind)).toEqual(['short_text', 'rating', 'long_text']);
    expect(f.fields![0].required).toBe(true);
    for (const k of fieldKinds) {
      const fd = newField(k, t);
      expect(fd.id).toMatch(/^[A-Za-z0-9_-]{1,32}$/);
      expect(fd.label).toBe('fieldKind.' + k);
      expect(!!fd.options).toBe(k === 'single_choice' || k === 'multi_choice');
    }
  });
  it('reports problems for the new types', () => {
    const n = newSlide('number', t);
    expect(slideProblems({ ...n, min_value: 5, max_value: 5 })).toContain('editor.problem.range');
    expect(slideProblems({ ...n, step: 0 })).toContain('editor.problem.range');
    expect(slideProblems({ ...n, step: 101 })).toContain('editor.problem.range');
    expect(slideProblems({ ...n, correct_value: 101 })).toContain('editor.problem.correctValue');
    expect(slideProblems({ ...n, correct_value: 50 })).toEqual([]);
    expect(slideProblems({ ...n, min_value: undefined, max_value: undefined, step: undefined })).toEqual([]);
    expect(slideProblems({ ...newSlide('points', t), options: [{ id: 'a', label: 'x' }] })).toContain('editor.problem.options');
    expect(slideProblems({ ...newSlide('matrix', t), options: [{ id: 'a', label: 'x' }] })).toEqual([]);
    const f = newSlide('form', t);
    expect(slideProblems({ ...f, fields: [] })).toContain('editor.problem.fields');
    expect(slideProblems({ ...f, fields: undefined })).toContain('editor.problem.fields');
    expect(slideProblems({ ...f, fields: [{ ...f.fields![0], label: ' ' }] })).toContain('editor.problem.fieldLabel');
    const choice = newField('single_choice', t);
    expect(slideProblems({ ...f, fields: [choice] })).toEqual([]);
    expect(slideProblems({ ...f, fields: [{ ...choice, options: choice.options!.slice(0, 1) }] })).toContain('editor.problem.fieldOptions');
    expect(slideProblems({ ...f, fields: [{ ...choice, options: [choice.options![0], { id: 'z', label: '' }] }] })).toContain('editor.problem.fieldOptions');
    expect(slideProblems({ ...f, fields: [{ ...choice, options: undefined }] })).toContain('editor.problem.fieldOptions');
  });
  it('keeps options when converting between option types', () => {
    const mc = newSlide('multiple_choice', t);
    const pts = convertSlide(mc, 'points', t);
    expect(pts.options!.map((o) => o.id)).toEqual(mc.options!.map((o) => o.id));
    expect(pts.budget).toBe(100);
    expect(convertSlide(mc, 'form', t).options).toBeUndefined();
  });
  it('parses number inputs', () => {
    expect(parseNumber('')).toBeUndefined();
    expect(parseNumber('  ')).toBeUndefined();
    expect(parseNumber('12,5')).toBe(12.5);
    expect(parseNumber('-3')).toBe(-3);
    expect(parseNumber('abc')).toBeUndefined();
  });
  it('sample results cover the new types', () => {
    const pts = sampleResults(newSlide('points', t));
    expect(pts.points).toHaveLength(4);
    expect(pts.points![0].total).toBeGreaterThanOrEqual(pts.points![3].total);
    expect(sampleResults({ ...newSlide('points', t), budget: undefined, options: [{ id: 'a', label: '' }] }).points![0].label).toBe('…');
    const num = sampleResults({ ...newSlide('number', t), correct_value: 40 }).number!;
    expect(num.bins.reduce((a, b) => a + b.count, 0)).toBe(24);
    expect(num.correct).toBe(40);
    expect(sampleResults({ ...newSlide('number', t), min_value: undefined, max_value: undefined }).number!.max).toBeLessThan(100);
    const mx = sampleResults(newSlide('matrix', t)).matrix!;
    expect(mx.every((m) => m.x >= 0 && m.x <= 10 && m.y >= 0 && m.y <= 10)).toBe(true);
    expect(sampleResults({ ...newSlide('matrix', t), options: [{ id: 'a', label: '' }] }).matrix![0].label).toBe('…');
    const pin = sampleResults(newSlide('pin', t));
    expect(pin.heat!.reduce((a, b) => a + b, 0)).toBe(pin.pins!.length);
    expect(pin.pins!.every((p) => p.x >= 0 && p.x <= 1 && p.y >= 0 && p.y <= 1)).toBe(true);
    const f = newSlide('form', t);
    f.fields = [...fieldKinds.map((k) => newField(k, t)), { ...newField('single_choice', t), label: '', options: [{ id: 'x', label: '' }] }, { ...newField('multi_choice', t), options: undefined }];
    const fr = sampleResults(f).fields!;
    expect(fr.map((x) => x.kind)).toEqual([...fieldKinds, 'single_choice', 'multi_choice']);
    expect(fr.find((x) => x.kind === 'email')!.hidden).toBe(true);
    expect(fr.find((x) => x.kind === 'rating')!.options).toHaveLength(5);
    expect(fr.find((x) => x.kind === 'number')!.stats).toBeTruthy();
    expect(fr.find((x) => x.kind === 'long_text')!.texts!.length).toBeGreaterThan(0);
    expect(fr[fr.length - 2].label).toBe('…');
    expect(fr[fr.length - 2].options![0].label).toBe('…');
    expect(fr[fr.length - 1].options).toEqual([]);
    expect(sampleResults({ ...f, fields: undefined }).fields).toEqual([]);
    const withRange = { ...newSlide('form', t), fields: [{ ...newField('number', t), min: 3, max: 9 }] };
    expect(sampleResults(withRange).fields![0].stats).toMatchObject({ min: 3, max: 9 });
  });
});
