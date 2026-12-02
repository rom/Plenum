// Editor helpers for slides.
import type { Option, Slide, SlideType } from './types';
import { chartProblems } from './datachart';

export const slideTypes: SlideType[] = ['multiple_choice', 'word_cloud', 'open_text', 'scale', 'ranking', 'quiz', 'leaderboard', 'qa', 'content'];

export const typeIcon: Record<SlideType, string> = {
  multiple_choice: 'bars',
  word_cloud: 'cloud',
  open_text: 'chat',
  scale: 'sliders',
  ranking: 'list',
  quiz: 'trophy',
  leaderboard: 'podium',
  qa: 'question',
  content: 'text',
};

export function isInteractive(t: SlideType | undefined): boolean {
  return t === 'multiple_choice' || t === 'word_cloud' || t === 'open_text' || t === 'scale' || t === 'ranking' || t === 'quiz';
}

let seq = 0;
/** Client-side id that satisfies the server's id rule ^[A-Za-z0-9_-]{1,32}$. */
export function localID(prefix = 'n'): string {
  seq = (seq + 1) % 1e6;
  const rnd = Math.random().toString(36).slice(2, 10).replace(/[^a-z0-9]/g, '');
  return (prefix + Date.now().toString(36) + seq.toString(36) + rnd).slice(0, 24);
}

/** Labels are translated by the caller (t function) so defaults are localised. */
export function newSlide(type: SlideType, t: (k: string) => string): Slide {
  const opt = (n: number): Option[] => Array.from({ length: n }, (_, i) => ({ id: localID('o'), label: `${t('editor.option')} ${i + 1}` }));
  const base: Slide = { id: localID('s'), type, title: '' };
  switch (type) {
    case 'multiple_choice':
      return { ...base, title: t('editor.default.mc'), options: opt(3), chart: 'bars' };
    case 'quiz': {
      const o = opt(4);
      return { ...base, title: t('editor.default.quiz'), options: o, correct: [o[0].id], time_limit: 20, points: 1000 };
    }
    case 'ranking':
      return { ...base, title: t('editor.default.ranking'), options: opt(4) };
    case 'scale':
      return {
        ...base,
        title: t('editor.default.scale'),
        options: [{ id: localID('o'), label: t('editor.statement') + ' 1' }],
        scale_min: 1,
        scale_max: 5,
        min_label: t('editor.default.scaleMin'),
        max_label: t('editor.default.scaleMax'),
      };
    case 'word_cloud':
      return { ...base, title: t('editor.default.wordcloud'), max_entries: 3, max_length: 25 };
    case 'open_text':
      return { ...base, title: t('editor.default.open'), max_entries: 3, max_length: 280 };
    case 'leaderboard':
      return { ...base, title: t('type.leaderboard') };
    case 'qa':
      return { ...base, title: t('editor.default.qa') };
    case 'content':
      return { ...base, title: t('editor.default.content'), body: '' };
  }
}

/** Returns a new array with the item moved; out-of-range moves are no-ops. */
export function move<T>(list: T[], from: number, to: number): T[] {
  if (from < 0 || from >= list.length || to < 0 || to >= list.length || from === to) return list.slice();
  const out = list.slice();
  const [it] = out.splice(from, 1);
  out.splice(to, 0, it);
  return out;
}

/** Converts a slide to another type, keeping the title and compatible options. */
export function convertSlide(s: Slide, type: SlideType, t: (k: string) => string): Slide {
  const fresh = newSlide(type, t);
  const keepOptions = s.options && s.options.length > 0 && fresh.options !== undefined;
  const out: Slide = { ...fresh, id: s.id, title: s.title || fresh.title, image: s.image, notes: s.notes };
  if (keepOptions) out.options = s.options!.map((o) => ({ ...o }));
  if (type === 'quiz' && out.options && out.options.length > 0) out.correct = [out.options[0].id];
  if (type === 'quiz' && out.options && out.options.length < 2) out.options.push({ id: localID('o'), label: t('editor.option') + ' 2' });
  return out;
}

/** Problems that would make the server reject the slide (shown inline). */
export function slideProblems(s: Slide): string[] {
  const p: string[] = [];
  if (!s.title.trim() && isInteractive(s.type)) p.push('editor.problem.title');
  const opts = s.options ?? [];
  if (['multiple_choice', 'ranking', 'scale', 'quiz'].includes(s.type)) {
    const min = s.type === 'multiple_choice' || s.type === 'scale' ? 1 : 2;
    if (opts.length < min) p.push('editor.problem.options');
    if (opts.some((o) => !o.label.trim() && !o.image)) p.push('editor.problem.emptyOption');
  }
  if (s.type === 'content' && s.data_chart) p.push(...chartProblems(s.data_chart));
  if (s.type === 'quiz' && !(s.correct && s.correct.some((c) => opts.some((o) => o.id === c)))) p.push('editor.problem.correct');
  return p;
}

export function duplicateSlide(s: Slide): Slide {
  const copy: Slide = JSON.parse(JSON.stringify(s));
  copy.id = localID('s');
  if (copy.options) {
    const ids = new Map<string, string>();
    copy.options = copy.options.map((o) => {
      const id = localID('o');
      ids.set(o.id, id);
      return { ...o, id };
    });
    if (copy.correct) copy.correct = copy.correct.map((c) => ids.get(c) ?? c);
  }
  return copy;
}
