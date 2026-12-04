// Deterministic sample results so editor previews show what a chart will
// look like before anyone has answered.
import type { Results, Slide } from './types';
import { hash } from './wordcloud';
import { sliderTolerance } from './media';
import { contains, samplePins } from './pinquiz';

const sampleWords = ['inspiring', 'teamwork', 'growth', 'clarity', 'fun', 'focus', 'energy', 'trust', 'speed', 'quality', 'learning', 'balance'];

const sampleFinishers = ['Swift Otter', 'Brave Lynx', 'Calm Puffin', 'Lucky Moose', 'Witty Fox'].map((name, i) => ({ name, at: 0, ms: 95_000 + i * 21_000 }));

export function sampleResults(s: Slide): Results {
  const r = sampleBase(s);
  if (s.confidence && r.options?.length) {
    r.confidence = {
      rated: 20, levels: [3, 5, 7, 5],
      options: r.options.map((o, i) => ({ id: o.id, count: o.count, mean: 2 + ((i * 7) % 20) / 10 })),
      grid: s.correct?.length ? { confident_right: 9, confident_wrong: 3, unsure_right: 4, unsure_wrong: 4 } : undefined,
    };
  }
  return r;
}

function sampleBase(s: Slide): Results {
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
      case 'pin': {
        const areas = s.areas ?? [];
        const pins = samplePins(areas);
        const correct = pins.filter((p) => p.hit === 'correct').length;
        return { ...base, quiz: { ...quiz, correct, pins, area_hits: areas.map((a) => pins.filter((p) => contains(a, p)).length) } };
      }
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
    case 'matrix': {
      const matrix = opts.map((o, i) => {
        const x = Math.min(9, n(i, 8) + 0.5);
        const y = Math.min(9, n(i + 5, 8) + 0.5);
        return { id: o.id, label: o.label || o.alt || '…', image: o.image, alt: o.alt, x, y, count: 24, x_q1: x - 1, x_q3: x + 1, y_q1: y - 1.5, y_q3: y + 1 };
      });
      const dots = matrix.flatMap((m, i) => [-1, 0, 1].map((d) => ({ item: m.id, x: Math.max(0, Math.min(10, m.x + d)), y: Math.max(0, Math.min(10, m.y - d * 0.5 + (i % 2))) })));
      const quadrants = [0, 0, 0, 0];
      for (const d of dots) quadrants[(d.y >= 5 ? 0 : 2) + (d.x >= 5 ? 1 : 0)]++;
      return { ...base, matrix, plane: { dots, quadrants } };
    }
    case 'quadrant_notes': {
      const notes = [['Friendly team', 'Clear goals'], ['Slow releases'], ['New market', 'Partnerships', 'Automation'], ['Budget cuts']];
      const areas = cats.map((c, i) => ({ id: c.id, label: c.label || '…', count: notes[i % 4].length }));
      const entries = cats.flatMap((c, i) => notes[i % 4].map((b, k) => ({ id: `e${i}${k}`, body: b, created_at: 0, status: 'visible', area: c.id })));
      return { ...base, areas, entries };
    }
    case 'prediction': {
      const pred = { format: s.format === 'number' ? ('number' as const) : ('choice' as const), phase: 'reflect' as const, count: 24, right: 9, reflections: 2 };
      const entries = ['I expected it to be higher.', 'Surprising!'].map((b, i) => ({ id: 'r' + i, body: b, created_at: 0, status: 'visible' }));
      if (s.format === 'number') {
        const lo = s.min_value ?? 0;
        const hi = s.max_value ?? 100;
        const step = (hi - lo) / 8;
        const bins = Array.from({ length: 8 }, (_, i) => ({ from: lo + i * step, to: lo + (i + 1) * step, count: [1, 2, 4, 6, 5, 3, 2, 1][i] }));
        return { ...base, entries, prediction: { ...pred, number: { count: 24, mean: lo + (hi - lo) * 0.48, median: lo + (hi - lo) / 2, min: lo, max: hi, bins, correct: s.correct_value } } };
      }
      const counts = opts.map((_, i) => n(i, 10));
      const total = counts.reduce((a, b) => a + b, 0) || 1;
      const options = opts.map((o, i) => ({ id: o.id, label: o.label || o.alt || '…', count: counts[i], percent: Math.round((counts[i] / total) * 1000) / 10, correct: s.correct?.includes(o.id) }));
      return { ...base, entries, prediction: { ...pred, count: total, options } };
    }
    case 'before_after': {
      const k = s.format === 'choice' ? opts.length : (s.scale_max ?? 5) - (s.scale_min ?? 1) + 1;
      const before = Array.from({ length: k }, (_, i) => [5, 8, 6, 3, 2, 1, 1, 1, 1, 1, 1][i] ?? 1);
      const after = Array.from({ length: k }, (_, i) => [1, 3, 5, 8, 7, 2, 1, 1, 1, 1, 1][i] ?? 1);
      const sum = (a: number[]) => a.reduce((x, y) => x + y, 0);
      const mean = (a: number[]) => Math.round((a.reduce((x, y, i) => x + y * ((s.scale_min ?? 1) + i), 0) / sum(a)) * 10) / 10;
      const choice = s.format === 'choice';
      return {
        ...base,
        shift: {
          format: s.format ?? 'scale', phase: 'after', paired: 22, min_group: 5,
          before: { count: sum(before), counts: before, mean: choice ? undefined : mean(before) },
          after: { count: sum(after), counts: after, mean: choice ? undefined : mean(after) },
          changed: 15, up: 13, same: 7, down: 2, mean_shift: choice ? undefined : 1.1,
        },
      };
    }
    case 'best_worst':
      return {
        ...base,
        best_worst: opts
          .map((o, i) => {
            const best = n(i, 9);
            const worst = n(i + 3, 9);
            return { id: o.id, label: o.label || o.alt || '…', image: o.image, alt: o.alt, shown: 20, best, worst, score: (best - worst) / 20 };
          })
          .sort((a, b) => b.score - a.score),
      };
    case 'pairwise': {
      const rows = opts.map((o, i) => ({ id: o.id, label: o.label || o.alt || '…', image: o.image, alt: o.alt, wins: n(i, 12), comparisons: 14 }));
      const total = rows.reduce((a, r) => a + r.wins + 1, 0) || 1;
      return {
        ...base,
        pairwise: rows
          .map((r) => ({ ...r, win_rate: Math.round((r.wins / r.comparisons) * 1000) / 10, strength: Math.round(((r.wins + 1) / total) * 1000) / 10 }))
          .sort((a, b) => b.strength - a.strength),
      };
    }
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
    case 'crossword': {
      // The grid of an unsaved slide is laid out by the server: none yet.
      const parts = opts.map((o, i) => ({ id: o.id, label: o.label || '…', count: n(i, 24), shown: i % 3 !== 2 }));
      const shown = new Set(parts.filter((p) => p.shown).map((p) => p.id));
      const g = s.crossword;
      const crossword = g ? { ...g, entries: g.entries.map((e) => (shown.has(e.id) ? e : { ...e, answer: '' })) } : undefined;
      for (const p of parts) (p as { value?: string }).value = p.shown ? g?.entries.find((e) => e.id === p.id)?.answer : undefined;
      return { ...base, puzzle: { players: 24, need: 1, completed: 5, parts, crossword, finishers: sampleFinishers } };
    }
    case 'word_search': {
      const parts = opts.map((o, i) => ({ id: o.id, label: o.label || '…', count: n(i, 24), shown: i % 3 !== 2 }));
      const g = s.word_grid;
      const word_grid = g ? { ...g, words: (g.words ?? []).filter((w) => parts.find((p) => p.id === w.id)?.shown) } : undefined;
      return { ...base, puzzle: { players: 24, need: 1, completed: 4, parts, word_grid, finishers: sampleFinishers } };
    }
    case 'sudoku': {
      const g = s.sudoku;
      if (!g) return { ...base, puzzle: { players: 24, need: 1, completed: 0, parts: [] } };
      const cells = [...g.puzzle];
      const parts: { id: string; label: string; count: number; shown: boolean }[] = [];
      cells.forEach((d, i) => {
        if (d !== '0') return;
        const shown = (i * 7) % 3 === 0 && !!g.solution;
        if (shown) cells[i] = g.solution![i];
        parts.push({ id: String(i), label: `${Math.floor(i / g.size) + 1},${(i % g.size) + 1}`, count: n(i, 24), shown });
      });
      return { ...base, puzzle: { players: 24, need: 1, completed: 3, parts, sudoku: { ...g, puzzle: cells.join(''), solution: undefined }, finishers: sampleFinishers } };
    }
    case 'nonogram': {
      const g = s.nonogram;
      const pic = s.nono_cells ?? g?.cells ?? '';
      if (!g || !pic) return { ...base, puzzle: { players: 24, need: 1, completed: 0, parts: [] } };
      const parts: { id: string; label: string; count: number; shown: boolean }[] = [];
      let mask = '';
      [...pic].forEach((v, i) => {
        const shown = v === '1' && (i * 7) % 3 !== 0;
        mask += shown ? '1' : '0';
        if (v === '1') parts.push({ id: String(i), label: `${Math.floor(i / g.cols) + 1},${(i % g.cols) + 1}`, count: n(i, 24), shown });
      });
      return { ...base, puzzle: { players: 24, need: 1, completed: 2, parts, nonogram: { ...g, cells: mask, colors: undefined, stuck: undefined }, finishers: sampleFinishers } };
    }
    case 'jigsaw': {
      const k = s.jigsaw_size ?? 4;
      const parts = Array.from({ length: k * k }, (_, i) => ({ id: String(i), label: String(i), count: n(i, 24), shown: (i * 7) % 5 !== 0 }));
      return { ...base, puzzle: { players: 24, need: 1, completed: 6, parts, size: k, finishers: sampleFinishers } };
    }
    case 'bingo': {
      const called = s.bingo_mode === 'buzzword' ? [] : opts.filter((_, i) => i % 3 === 0).map((o) => o.id);
      const parts = opts.map((o, i) => ({ id: o.id, label: o.label || '…', count: n(i, 24), called: called.includes(o.id) }));
      return { ...base, puzzle: { players: 24, need: 0, completed: 3, parts, card_size: s.card_size ?? 4, free_center: s.free_center, mode: s.bingo_mode ?? 'classic', win: s.bingo_win ?? 'line', called, finishers: sampleFinishers.slice(0, 3) } };
    }
    case 'leaderboard':
      return { ...base, leaderboard: ['Swift Otter', 'Brave Lynx', 'Calm Puffin', 'Lucky Moose', 'Witty Fox'].map((nm, i) => ({ rank: i + 1, nickname: nm, score: 4200 - i * 650 })) };
    default:
      return base;
  }
}
