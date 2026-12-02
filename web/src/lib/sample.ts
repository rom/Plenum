// Deterministic sample results so editor previews show what a chart will
// look like before anyone has answered.
import type { Results, Slide } from './types';
import { hash } from './wordcloud';

const sampleWords = ['inspiring', 'teamwork', 'growth', 'clarity', 'fun', 'focus', 'energy', 'trust', 'speed', 'quality', 'learning', 'balance'];

export function sampleResults(s: Slide): Results {
  const seed = hash(s.id || s.title || 'x');
  const n = (i: number, max = 20) => 1 + ((seed >>> (i % 24)) + i * 7) % max;
  const base: Results = { slide_id: s.id, type: s.type, round: 0, respondents: 24 };
  const opts = s.options ?? [];
  switch (s.type) {
    case 'multiple_choice':
    case 'quiz': {
      const counts = opts.map((_, i) => n(i));
      const total = counts.reduce((a, b) => a + b, 0) || 1;
      return {
        ...base,
        respondents: total,
        options: opts.map((o, i) => ({ id: o.id, label: o.label || '…', count: counts[i], percent: Math.round((counts[i] / total) * 1000) / 10, correct: s.correct?.includes(o.id) })),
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
    case 'leaderboard':
      return { ...base, leaderboard: ['Swift Otter', 'Brave Lynx', 'Calm Puffin', 'Lucky Moose', 'Witty Fox'].map((nm, i) => ({ rank: i + 1, nickname: nm, score: 4200 - i * 650 })) };
    default:
      return base;
  }
}
