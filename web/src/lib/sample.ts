// Deterministic sample results so editor previews show what a chart will
// look like before anyone has answered.
import type { Results, Slide } from './types';
import { hash } from './wordcloud';
import { sliderTolerance } from './media';

const sampleWords = ['inspiring', 'teamwork', 'growth', 'clarity', 'fun', 'focus', 'energy', 'trust', 'speed', 'quality', 'learning', 'balance'];

export function sampleResults(s: Slide): Results {
  const seed = hash(s.id || s.title || 'x');
  const n = (i: number, max = 20) => 1 + ((seed >>> (i % 24)) + i * 7) % max;
  const base: Results = { slide_id: s.id, type: s.type, round: 0, respondents: 24 };
  const opts = s.options ?? [];
  const kind = s.type === 'quiz' ? (s.quiz_kind ?? '') : '';
  const cats = s.categories ?? [];
  const sorted = () =>
    opts.map((o, i) => {
      const counts = cats.map((c, k) => (o.match === c.id ? 12 + n(i, 8) : n(i * 3 + k, 6)));
      const count = counts.reduce((a, b) => a + b, 0);
      return { id: o.id, label: o.label || '…', count, counts, match: kind === 'categorize' ? o.match : undefined, right: kind === 'categorize' ? counts[cats.findIndex((c) => c.id === o.match)] : undefined };
    });
  if (kind && kind !== 'true_false') {
    const quiz = { kind, correct: 14, partial: kind === 'order' || kind === 'match' || kind === 'categorize' || kind === 'number' || kind === 'graded' ? 5 : 0 };
    switch (kind) {
      case 'type_answer':
      case 'graded': {
        const right = (s.accepted ?? []).filter((a) => a.trim());
        const answers = [...right.slice(0, 2).map((a, i) => ({ text: a, count: 9 - i * 4, correct: true })), { text: '…', count: 3 }];
        return { ...base, quiz: { ...quiz, answers, pending: kind === 'graded' ? 4 : undefined } };
      }
      case 'order':
        return { ...base, quiz: { ...quiz, items: opts.map((o, i) => ({ id: o.id, label: o.label || '…', right: 20 - i * 3 - n(i, 3), avg_position: i + 1 + (n(i, 5) - 3) / 10 })) } };
      case 'match':
        return { ...base, quiz: { ...quiz, items: opts.map((o, i) => ({ id: o.id, label: o.label || '…', match: o.match, right: 22 - n(i, 8) })) } };
      case 'categorize':
        return { ...base, quiz, sorted: sorted() };
      case 'number': {
        const lo = s.min_value ?? 0;
        const hi = s.max_value ?? 100;
        const step = (hi - lo) / 8;
        const bins = Array.from({ length: 8 }, (_, i) => ({ from: lo + i * step, to: lo + (i + 1) * step, count: [1, 2, 4, 6, 5, 3, 2, 1][i] }));
        return { ...base, quiz, number: { count: 24, mean: lo + (hi - lo) * 0.48, median: lo + (hi - lo) / 2, min: lo + step / 2, max: hi - step / 2, bins, correct: s.correct_value, tolerance: s.tolerance } };
      }
    }
  }
  switch (s.type) {
    case 'yes_no': {
      const counts = opts.map((o) => (o.id === 'yes' ? 15 : o.id === 'no' ? 7 : 2));
      const total = counts.reduce((a, b) => a + b, 0) || 1;
      return { ...base, respondents: total, options: opts.map((o, i) => ({ id: o.id, label: o.label || '…', count: counts[i], percent: Math.round((counts[i] / total) * 1000) / 10 })) };
    }
    case 'nps': {
      const histogram = [0, 1, 0, 1, 1, 2, 2, 4, 5, 5, 3];
      return { ...base, nps: { count: 24, score: 4, promoters: 8, passives: 9, detractors: 7, average: 7.1, histogram } };
    }
    case 'fill_blanks': {
      const blanks = Math.max(0, (s.cloze ?? '').split(/_{3,}/).length - 1);
      return {
        ...base,
        blanks: Array.from({ length: blanks }, (_, b) => ({ index: b, count: 24, words: sampleWords.slice(b * 3, b * 3 + 7).map((w, i) => ({ text: w, count: n(i + b, 9) })).sort((x, y) => y.count - x.count) })),
      };
    }
    case 'categorize':
      return { ...base, sorted: sorted() };
    case 'multiple_choice':
    case 'image_choice':
    case 'quiz': {
      const counts = opts.map((_, i) => n(i));
      const total = counts.reduce((a, b) => a + b, 0) || 1;
      return {
        ...base,
        respondents: total,
        options: opts.map((o, i) => ({ id: o.id, label: o.label || o.alt || '…', image: o.image, alt: o.alt, count: counts[i], percent: Math.round((counts[i] / total) * 1000) / 10, correct: s.correct?.includes(o.id) })),
      };
    }
    case 'word_cloud':
      return { ...base, words: sampleWords.map((w, i) => ({ text: w, count: n(i, 12) })).sort((a, b) => b.count - a.count) };
    case 'open_text':
      return {
        ...base,
        entries: ['Great session!', 'More time for questions, please.', 'Loved the examples.', 'Can we get the slides afterwards?'].map((b, i) => ({ id: 'e' + i, body: b, created_at: 0, status: 'visible' })),
      };
    case 'scale': {
      const span = (s.scale_max ?? 5) - (s.scale_min ?? 1) + 1;
      return {
        ...base,
        statements: opts.map((o, i) => {
          const hist = Array.from({ length: span }, (_, k) => n(i * 3 + k, 9));
          const cnt = hist.reduce((a, b) => a + b, 0);
          const sum = hist.reduce((a, b, k) => a + b * ((s.scale_min ?? 1) + k), 0);
          return { id: o.id, label: o.label || '…', count: cnt, average: Math.round((sum / cnt) * 10) / 10, histogram: hist };
        }),
      };
    }
    case 'ranking':
      return {
        ...base,
        ranking: opts
          .map((o, i) => ({ id: o.id, label: o.label || '…', score: n(i, 40) / 10, avg_position: 1 + (i % opts.length), count: 24 }))
          .sort((a, b) => b.score - a.score),
      };
    case 'points': {
      const budget = s.budget ?? 100;
      const raw = opts.map((_, i) => n(i, 9));
      const sum = raw.reduce((a, b) => a + b, 0) || 1;
      return {
        ...base,
        points: opts
          .map((o, i) => {
            const average = Math.round((raw[i] / sum) * budget * 10) / 10;
            return { id: o.id, label: o.label || '…', average, total: Math.round(average * 24), count: 12 + n(i, 12) };
          })
          .sort((a, b) => b.total - a.total),
      };
    }
    case 'number': {
      const lo = s.min_value ?? 0;
      const hi = s.max_value ?? 100;
      const step = (hi - lo) / 8;
      const bins = Array.from({ length: 8 }, (_, i) => ({ from: lo + i * step, to: lo + (i + 1) * step, count: [1, 2, 4, 6, 5, 3, 2, 1][i] }));
      return { ...base, number: { count: 24, mean: lo + (hi - lo) * 0.48, median: lo + (hi - lo) / 2, min: lo + step / 2, max: hi - step / 2, bins, correct: s.correct_value } };
    }
    case 'slider': {
      const lo = s.min_value ?? 0;
      const hi = s.max_value ?? 100;
      const shape = [0, 1, 1, 2, 3, 5, 6, 4, 3, 2, 1, 0];
      const w = (hi - lo) / shape.length;
      const bins = shape.map((count, i) => ({ from: lo + i * w, to: lo + (i + 1) * w, count }));
      const target = s.correct_value;
      return {
        ...base,
        number: {
          count: 28, mean: lo + (hi - lo) * 0.52, median: lo + (hi - lo) * 0.5, min: lo + w, max: hi - w, bins,
          ...(target !== undefined ? { correct: target, tolerance: sliderTolerance(s), mae: Math.round((hi - lo) * 0.12 * 10) / 10, within: 32.1 } : {}),
        },
      };
    }
    case 'matrix':
      return { ...base, matrix: opts.map((o, i) => ({ id: o.id, label: o.label || '…', x: n(i, 9) + 0.5, y: n(i + 5, 9) + 0.5, count: 24 })) };
    case 'pin': {
      const pins = Array.from({ length: 24 }, (_, i) => ({ x: 0.2 + (n(i, 60) / 100), y: 0.15 + (n(i + 7, 70) / 100) }));
      const heat = Array.from({ length: 400 }, () => 0);
      for (const p of pins) heat[Math.min(19, Math.floor(p.y * 20)) * 20 + Math.min(19, Math.floor(p.x * 20))]++;
      return { ...base, pins, heat };
    }
    case 'form':
      return {
        ...base,
        fields: (s.fields ?? []).map((f, i) => {
          const r = { id: f.id, label: f.label || '…', kind: f.kind, count: 20 + n(i, 4) };
          const opt = (ids: string[], labels: string[]) => {
            const counts = ids.map((_, k) => n(i * 3 + k, 9));
            const total = counts.reduce((a, b) => a + b, 0) || 1;
            return ids.map((id, k) => ({ id, label: labels[k], count: counts[k], percent: Math.round((counts[k] / total) * 1000) / 10 }));
          };
          switch (f.kind) {
            case 'single_choice':
            case 'multi_choice':
              return { ...r, options: opt((f.options ?? []).map((o) => o.id), (f.options ?? []).map((o) => o.label || '…')) };
            case 'checkbox':
              return { ...r, options: opt(['true', 'false'], ['yes', 'no']) };
            case 'rating':
              return { ...r, options: opt(['1', '2', '3', '4', '5'], ['1', '2', '3', '4', '5']), stats: { min: 1, max: 5, average: 3.8 } };
            case 'number':
              return { ...r, stats: { min: f.min ?? 1, max: f.max ?? 42, average: 17.5 } };
            case 'email':
              return { ...r, hidden: true };
            default:
              return { ...r, texts: ['Looking forward to it', 'Great idea', 'Count me in'] };
          }
        }),
      };
    case 'leaderboard':
      return { ...base, leaderboard: ['Swift Otter', 'Brave Lynx', 'Calm Puffin', 'Lucky Moose', 'Witty Fox'].map((nm, i) => ({ rank: i + 1, nickname: nm, score: 4200 - i * 650 })) };
    default:
      return base;
  }
}
