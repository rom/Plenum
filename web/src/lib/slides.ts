// Editor helpers for slides.
import type { FieldKind, FormField, Option, QuizKind, Slide, SlideType } from './types';
import { chartProblems } from './datachart';
import { mediaProblems } from './media';
import { soundProblems } from './sound';
import { DEFAULT_BREAK_MINUTES, specialProblems } from './special';
import { startProblems } from './soundstart';
import { checkSudoku, newSudokuSeed, SUDOKU_SIZES } from './sudoku';
import { MAX_NONO_SIDE, MIN_NONO_SIDE, nonoPicture } from './nonogram';
import { bingoCells, JIGSAW_SIZES, MAX_PUZZLE_POINTS, MAX_BINGO_TERMS, MAX_SEARCH_WORDS, MAX_WORD_GRID, MIN_WORD_GRID, MAX_CROSSWORD_LETTERS, MAX_CROSSWORD_WORDS, MIN_CROSSWORD_WORDS, puzzleLetters } from './puzzles';

export const slideTypes: SlideType[] = [
  'multiple_choice', 'image_choice', 'yes_no', 'word_cloud', 'open_text', 'fill_blanks', 'scale', 'nps', 'ranking', 'points', 'number', 'slider', 'matrix',
  'categorize', 'pin', 'form', 'quadrant_notes', 'prediction', 'before_after', 'best_worst', 'pairwise', 'crossword', 'bingo', 'word_search', 'jigsaw', 'sudoku', 'nonogram', 'quiz', 'leaderboard',
  'qa', 'content', 'start', 'pause', 'end',
];

/** Limits of the exercise types (internal/model/exercises.go). */
export const MAX_EXERCISE_ITEMS = 20;
export const MAX_BW_SET = 8;
export const MAX_BW_ROUNDS = 15;
export const MAX_PAIR_ROUNDS = 40;
export const MAX_MATRIX_STEPS = 11;

/** Quiz variants in the order the editor offers them ('' is the classic choice quiz). */
export const quizKinds: QuizKind[] = ['', 'true_false', 'type_answer', 'order', 'number', 'match', 'categorize', 'graded', 'pin'];

export const fieldKinds: FieldKind[] = ['short_text', 'long_text', 'number', 'email', 'single_choice', 'multi_choice', 'checkbox', 'date', 'rating'];

export const typeIcon: Record<SlideType, string> = {
  multiple_choice: 'bars',
  image_choice: 'image',
  word_cloud: 'cloud',
  open_text: 'chat',
  scale: 'sliders',
  ranking: 'list',
  points: 'coins',
  number: 'hash',
  slider: 'slider',
  matrix: 'grid',
  pin: 'pin',
  form: 'clipboard',
  yes_no: 'check',
  nps: 'heart',
  fill_blanks: 'edit',
  categorize: 'folder',
  quadrant_notes: 'quadrants',
  prediction: 'forecast',
  before_after: 'shift',
  best_worst: 'updown',
  pairwise: 'versus',
  crossword: 'crossword',
  bingo: 'bingo',
  word_search: 'wordsearch',
  jigsaw: 'jigsaw',
  sudoku: 'sudoku',
  nonogram: 'nonogram',
  quiz: 'trophy',
  leaderboard: 'podium',
  qa: 'question',
  content: 'text',
  start: 'flag',
  pause: 'coffee',
  end: 'finish',
};

export function isInteractive(t: SlideType | undefined): boolean {
  return (
    t === 'multiple_choice' || t === 'word_cloud' || t === 'open_text' || t === 'scale' || t === 'ranking' || t === 'quiz' ||
    t === 'points' || t === 'number' || t === 'matrix' || t === 'pin' || t === 'form' || t === 'image_choice' || t === 'slider' ||
    t === 'yes_no' || t === 'nps' || t === 'fill_blanks' || t === 'categorize' || t === 'quadrant_notes' || t === 'prediction' ||
    t === 'before_after' || t === 'best_worst' || t === 'pairwise' || t === 'crossword' || t === 'bingo' || t === 'word_search' ||
    t === 'jigsaw' || t === 'sudoku' || t === 'nonogram'
  );
}

/**
 * Whether the slide image is the board participants pin on (pin poll and
 * pin quiz) or the picture of a jigsaw: it is then part of the question,
 * not a decoration.
 */
export function pinBoard(s: Slide | undefined): boolean {
  return !!s && (s.type === 'pin' || (s.type === 'quiz' && s.quiz_kind === 'pin') || s.type === 'jigsaw');
}

/** Slide types whose options are edited as a list in the editor. */
export function hasOptionList(t: SlideType, kind: QuizKind = ''): boolean {
  if (t === 'quiz') return kind === '' || kind === 'order';
  return t === 'multiple_choice' || t === 'ranking' || t === 'scale' || t === 'points' || t === 'matrix' || t === 'best_worst' || t === 'pairwise';
}

/** Whether the slide's options are edited as a list (including choice predictions and before/after questions). */
export function editsOptions(s: Slide): boolean {
  if ((s.type === 'prediction' || s.type === 'before_after') && s.format === 'choice') return true;
  return hasOptionList(s.type, s.quiz_kind);
}

/** Whether a quiz kind (or choice slide) offers per-participant option shuffling. */
export function canShuffle(s: Slide): boolean {
  return s.type === 'multiple_choice' || s.type === 'image_choice' || (s.type === 'quiz' && !s.quiz_kind);
}

/**
 * The options of a slide in the order one participant sees them. With
 * shuffling on, the order is a seeded Fisher–Yates shuffle keyed on the
 * participant and the slide, so it stays the same across reloads; answers
 * still carry the canonical option ids.
 */
export function optionsFor<T>(s: Slide, list: T[], participant: string): T[] {
  if (!s.shuffle || !canShuffle(s) || !participant || list.length < 2) return list;
  return seededShuffle(list, `${participant}\0${s.id}`);
}

/**
 * A deterministic Fisher–Yates shuffle of list keyed on key (FNV-1a seed,
 * mulberry32 generator): the same key always gives the same order.
 */
export function seededShuffle<T>(list: T[], key: string): T[] {
  let x = 0x811c9dc5;
  for (const ch of key) x = Math.imul(x ^ ch.codePointAt(0)!, 0x01000193) >>> 0;
  // mulberry32
  const rand = () => {
    x = (x + 0x6d2b79f5) >>> 0;
    let t = x;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
  const out = [...list];
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(rand() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

/** Fixed option ids of yes/no polls and true/false quizzes. */
export const YES = 'yes';
export const NO = 'no';
export const UNSURE = 'unsure';

/** Number of blanks (runs of three or more underscores) in a cloze text. */
export function countBlanks(cloze: string | undefined): number {
  return (cloze ?? '').match(/_{3,}/g)?.length ?? 0;
}

/** Splits a cloze text at its blanks: n blanks give n + 1 parts. */
export function clozeParts(cloze: string | undefined): string[] {
  return (cloze ?? '').split(/_{3,}/);
}

/** Options of a yes/no poll with localised labels. */
export function yesNoOptions(t: (k: string) => string, dontKnow: boolean, prev: Option[] = []): Option[] {
  const label = (id: string, key: string) => prev.find((o) => o.id === id)?.label || t(key);
  const out = [
    { id: YES, label: label(YES, 'yesno.yes') },
    { id: NO, label: label(NO, 'yesno.no') },
  ];
  if (dontKnow) out.push({ id: UNSURE, label: label(UNSURE, 'yesno.unsure') });
  return out;
}

/** A quiz slide of the given kind, keeping id, title and media of base. */
export function quizOfKind(base: Slide, kind: QuizKind, t: (k: string) => string): Slide {
  const opt = (n: number, key = 'editor.option'): Option[] => Array.from({ length: n }, (_, i) => ({ id: localID('o'), label: `${t(key)} ${i + 1}` }));
  const out: Slide = {
    id: base.id, type: 'quiz', title: base.title, image: base.image, image_alt: base.image_alt, notes: base.notes, video: base.video, explanation: base.explanation,
    time_limit: kind === 'graded' ? 60 : base.time_limit && base.time_limit <= 300 ? base.time_limit : 20, points: base.points ?? 1000,
  };
  if (kind) out.quiz_kind = kind;
  switch (kind) {
    case '': {
      const o = base.options && base.options.length >= 2 && !base.quiz_kind ? base.options : opt(4);
      return { ...out, options: o, correct: base.correct?.length ? base.correct : [o[0].id] };
    }
    case 'true_false':
      return { ...out, options: [{ id: 'true', label: t('quiz.true') }, { id: 'false', label: t('quiz.false') }], correct: ['true'] };
    case 'type_answer':
      return { ...out, accepted: [''], max_length: 100 };
    case 'graded':
      return { ...out, accepted: [], max_length: 500 };
    case 'order':
      return { ...out, options: opt(4, 'editor.step') };
    case 'number':
      return { ...out, min_value: 0, max_value: 100, step: 1, correct_value: 50 };
    case 'match':
      return { ...out, options: opt(3, 'editor.pairLeft').map((o, i) => ({ ...o, match: `${t('editor.pairRight')} ${i + 1}` })) };
    case 'categorize': {
      const cats = opt(2, 'editor.category');
      return { ...out, categories: cats, options: opt(4, 'editor.item').map((o, i) => ({ ...o, match: cats[i % 2].id })) };
    }
    case 'pin':
      // The areas are added once the image is there (circles need its shape).
      return { ...out, image_alt: base.image_alt ?? '', areas: base.quiz_kind === 'pin' ? (base.areas ?? []) : [] };
  }
}

/** A new form field of a kind; choice fields get two options to start with. */
export function newField(kind: FieldKind, t: (k: string) => string): FormField {
  const f: FormField = { id: localID('f'), label: t('fieldKind.' + kind), kind };
  if (kind === 'single_choice' || kind === 'multi_choice') f.options = [1, 2].map((n) => ({ id: localID('o'), label: `${t('editor.option')} ${n}` }));
  return f;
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
    case 'start':
      return { ...base, title: t('special.title.start'), body: t('special.default.startBody'), agenda: [] };
    case 'pause':
      return { ...base, title: t('special.title.pause'), body: '', break_minutes: DEFAULT_BREAK_MINUTES, break_sound: 'library:chime' };
    case 'end':
      return { ...base, title: t('special.title.end'), body: '', show_summary: true };
    case 'points':
      return { ...base, title: t('editor.default.points'), options: opt(4), budget: 100 };
    case 'number':
      return { ...base, title: t('editor.default.number'), min_value: 0, max_value: 100, step: 1 };
    case 'image_choice':
      return { ...base, title: t('editor.default.imageChoice'), options: [1, 2].map(() => ({ id: localID('o'), label: '', alt: '' })), chart: 'bars' };
    case 'slider':
      return {
        ...base,
        title: t('editor.default.slider'),
        min_value: 0,
        max_value: 100,
        step: 1,
        min_label: t('editor.default.sliderMin'),
        max_label: t('editor.default.sliderMax'),
      };
    case 'matrix':
      return {
        ...base,
        title: t('editor.default.matrix'),
        options: opt(3),
        x_label: t('editor.default.xLabel'),
        y_label: t('editor.default.yLabel'),
        quadrants: ['editor.default.q1', 'editor.default.q2', 'editor.default.q3', 'editor.default.q4'].map(t),
      };
    case 'pin':
      return { ...base, title: t('editor.default.pin'), max_pins: 1 };
    case 'yes_no':
      return { ...base, title: t('editor.default.yesNo'), options: yesNoOptions(t, false) };
    case 'nps':
      return { ...base, title: t('editor.default.nps'), min_label: t('nps.minLabel'), max_label: t('nps.maxLabel') };
    case 'fill_blanks':
      return { ...base, title: t('editor.default.fillBlanks'), cloze: t('editor.default.cloze'), max_length: 40 };
    case 'categorize': {
      const cats = [1, 2].map((n) => ({ id: localID('c'), label: `${t('editor.category')} ${n}` }));
      return { ...base, title: t('editor.default.categorize'), categories: cats, options: opt(4).map((o, i) => ({ ...o, label: `${t('editor.item')} ${i + 1}` })) };
    }
    case 'quadrant_notes':
      return { ...base, title: t('editor.default.quadrantNotes'), preset: 'swot', categories: quadrantAreas('swot', t), max_entries: 5, max_length: 140 };
    case 'prediction': {
      const o = opt(3);
      return { ...base, title: t('editor.default.prediction'), format: 'choice', options: o, correct: [o[0].id], max_entries: 1, max_length: 280 };
    }
    case 'before_after':
      return { ...base, title: t('editor.default.beforeAfter'), format: 'confidence', scale_min: 1, scale_max: 5, min_label: t('confidence.scaleLow'), max_label: t('confidence.scaleHigh') };
    case 'best_worst':
      return {
        ...base, title: t('editor.default.bestWorst'), options: opt(5).map((o, i) => ({ ...o, label: `${t('editor.item')} ${i + 1}` })), set_size: 3, rounds: 4,
        max_label: t('bestWorst.most'), min_label: t('bestWorst.least'),
      };
    case 'crossword':
      return {
        ...base, title: t('editor.default.crossword'),
        options: [1, 2, 3].map((n) => ({ id: localID('o'), label: t(`editor.default.clue${n}`), match: t(`editor.default.answer${n}`) })),
      };
    case 'word_search':
      return {
        ...base, title: t('editor.default.wordSearch'), grid_size: 10,
        options: [1, 2, 3, 4, 5].map((n) => ({ id: localID('o'), label: t(`editor.default.searchWord${n}`) })),
      };
    case 'jigsaw':
      return { ...base, title: t('editor.default.jigsaw'), jigsaw_size: 4, image: '', image_alt: '' };
    case 'sudoku':
      return { ...base, title: t('editor.default.sudoku'), sudoku_size: 9, difficulty: 'medium', sudoku_seed: newSudokuSeed() };
    case 'nonogram': {
      const p = nonoPicture('heart')!;
      return { ...base, title: t('editor.default.nonogram'), nono_rows: p.rows, nono_cols: p.cols, nono_cells: p.cells, nono_picture: 'heart' };
    }
    case 'bingo':
      return {
        ...base, title: t('editor.default.bingo'), card_size: 3, bingo_mode: 'classic', bingo_win: 'line',
        options: Array.from({ length: 9 }, (_, i) => ({ id: localID('o'), label: `${t('bingo.term')} ${i + 1}` })),
      };
    case 'pairwise':
      return { ...base, title: t('editor.default.pairwise'), options: opt(4).map((o, i) => ({ ...o, label: `${t('editor.item')} ${i + 1}` })), rounds: 6 };
    case 'form':
      return {
        ...base,
        title: t('editor.default.form'),
        fields: [
          { ...newField('short_text', t), label: t('editor.default.formName'), required: true },
          { ...newField('rating', t), label: t('editor.default.formRating') },
          { ...newField('long_text', t), label: t('editor.default.formComment') },
        ],
      };
  }
}

/** The four named areas of a quadrant brainstorm preset (ids a1–a4 as on the server). */
export function quadrantAreas(preset: string, t: (k: string) => string): Option[] {
  return [1, 2, 3, 4].map((n) => ({ id: `a${n}`, label: preset ? t(`quadrantPreset.${preset}.${n}`) : `${t('editor.area')} ${n}` }));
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
  const out: Slide = { ...fresh, id: s.id, title: s.title || fresh.title, image: s.image, image_alt: s.image_alt, notes: s.notes, video: s.video };
  const numeric = (x: SlideType) => x === 'number' || x === 'slider';
  if (numeric(s.type) && numeric(type)) Object.assign(out, { min_value: s.min_value, max_value: s.max_value, step: s.step, unit: s.unit, correct_value: s.correct_value });
  if (keepOptions) out.options = s.options!.map((o) => ({ ...o }));
  if ((type === 'quiz' || type === 'prediction') && out.options && out.options.length > 0) out.correct = [out.options[0].id];
  if (type === 'yes_no') out.options = yesNoOptions(t, false);
  if (type === 'quiz' && out.options && out.options.length < 2) out.options.push({ id: localID('o'), label: t('editor.option') + ' 2' });
  return out;
}

/** Problems that would make the server reject the slide (shown inline). */
export function slideProblems(s: Slide): string[] {
  const p: string[] = [];
  if (!s.title.trim() && isInteractive(s.type)) p.push('editor.problem.title');
  const opts = s.options ?? [];
  if (editsOptions(s) || s.type === 'categorize' || s.quiz_kind === 'match' || s.quiz_kind === 'categorize') {
    const min = s.type === 'multiple_choice' || s.type === 'scale' || s.type === 'matrix' ? 1 : s.type === 'best_worst' || s.type === 'pairwise' ? 3 : 2;
    if (opts.length < min) p.push('editor.problem.options');
    if (opts.some((o) => !o.label.trim() && !o.image)) p.push('editor.problem.emptyOption');
    if (opts.some((o) => o.image && !o.label.trim() && !(o.alt ?? '').trim()) && (s.type === 'matrix' || s.type === 'best_worst' || s.type === 'pairwise')) p.push('editor.problem.optionAlt');
  }
  p.push(...exerciseProblems(s));
  p.push(...puzzleProblems(s));
  p.push(...specialProblems(s));
  if (s.type === 'content' && s.data_chart) p.push(...chartProblems(s.data_chart));
  const kind = s.type === 'quiz' ? (s.quiz_kind ?? '') : undefined;
  if ((kind === '' || kind === 'true_false') && !(s.correct && s.correct.some((c) => opts.some((o) => o.id === c)))) p.push('editor.problem.correct');
  if (kind === 'type_answer' && !(s.accepted ?? []).some((a) => a.trim())) p.push('editor.problem.accepted');
  if (kind === 'match') {
    const keys = opts.map((o) => (o.match ?? '').trim().toLowerCase() || (o.match_image ? 'image:' + o.match_image : ''));
    if (keys.some((k) => !k) || new Set(keys).size !== keys.length) p.push('editor.problem.pairs');
    if (opts.some((o) => o.match_image && !(o.match ?? '').trim() && !(o.match_alt ?? '').trim())) p.push('editor.problem.matchAlt');
  }
  if (kind === 'pin') {
    if (!s.image) p.push('editor.problem.pinImage');
    else if (!(s.image_alt ?? '').trim()) p.push('editor.problem.imageAlt');
    if (!(s.areas ?? []).length) p.push('editor.problem.pinAreas');
  }
  if (s.type === 'categorize' || kind === 'categorize') {
    const cats = s.categories ?? [];
    if (cats.length < 2 || cats.some((c) => !c.label.trim())) p.push('editor.problem.categories');
    if (kind === 'categorize' && opts.some((o) => !cats.some((c) => c.id === o.match))) p.push('editor.problem.itemCategory');
  }
  if (s.type === 'fill_blanks') {
    const n = countBlanks(s.cloze);
    if (n === 0 || n > 10) p.push('editor.problem.blanks');
  }
  if (s.type === 'number' || kind === 'number') {
    const lo = s.min_value ?? 0;
    const hi = s.max_value ?? 100;
    if (!(hi > lo) || !((s.step ?? 1) > 0) || (s.step ?? 1) > hi - lo) p.push('editor.problem.range');
    else if (s.correct_value !== undefined && (s.correct_value < lo || s.correct_value > hi)) p.push('editor.problem.correctValue');
    else if (kind === 'number' && s.correct_value === undefined) p.push('editor.problem.correctValue');
  }
  p.push(...mediaProblems(s));
  for (const x of [...soundProblems(s.sound?.open), ...soundProblems(s.sound?.track), ...startProblems(s.sound?.open?.start, s), ...startProblems(s.sound?.track?.start, s)]) if (!p.includes(x)) p.push(x);
  if (s.type === 'form') {
    const fields = s.fields ?? [];
    if (fields.length === 0) p.push('editor.problem.fields');
    if (fields.some((f) => !f.label.trim())) p.push('editor.problem.fieldLabel');
    if (fields.some((f) => (f.kind === 'single_choice' || f.kind === 'multi_choice') && ((f.options ?? []).length < 2 || f.options!.some((o) => !o.label.trim()))))
      p.push('editor.problem.fieldOptions');
  }
  return p;
}

/** Problems of the puzzle types (the server's rules in internal/model/puzzles.go). */
export function puzzleProblems(s: Slide): string[] {
  const p: string[] = [];
  const opts = s.options ?? [];
  const share = s.solve_share ?? 0;
  if (share < 0 || share > 100) p.push('editor.problem.solveShare');
  if ((s.points ?? 0) < 0 || (s.points ?? 0) > MAX_PUZZLE_POINTS) p.push('editor.problem.puzzlePoints');
  if (s.type === 'jigsaw') {
    if (!s.image) p.push('editor.problem.jigsawImage');
    else if (!(s.image_alt ?? '').trim()) p.push('editor.problem.imageAlt');
    if (!JIGSAW_SIZES.includes(s.jigsaw_size ?? 4)) p.push('editor.problem.jigsawSize');
  }
  if (s.type === 'sudoku') {
    const n = s.sudoku_size ?? 9;
    if (!SUDOKU_SIZES.includes(n)) p.push('editor.problem.sudokuSize');
    else if ((s.sudoku_givens ?? '').trim()) {
      if (checkSudoku(n, s.sudoku_givens!).problem) p.push('editor.problem.sudokuGivens');
    } else if (!['easy', 'medium', 'hard', '', undefined].includes(s.difficulty)) p.push('editor.problem.sudokuLevel');
  }
  if (s.type === 'nonogram') {
    const r = s.nono_rows ?? 10, c = s.nono_cols ?? 10;
    if (r < MIN_NONO_SIDE || r > MAX_NONO_SIDE || c < MIN_NONO_SIDE || c > MAX_NONO_SIDE) p.push('editor.problem.nonoSize');
    else if ((s.nono_cells ?? '').length !== r * c) p.push('editor.problem.nonoCells');
    else if (!(s.nono_cells ?? '').includes('1')) p.push('editor.problem.nonoEmpty');
  }
  if (s.type === 'crossword') {
    if (opts.length < MIN_CROSSWORD_WORDS || opts.length > MAX_CROSSWORD_WORDS) p.push('editor.problem.clues');
    if (opts.some((o) => !o.label.trim())) p.push('editor.problem.clueText');
    if (opts.some((o) => {
      const w = puzzleLetters(o.match ?? '');
      return w === null || [...w].length < 2 || [...w].length > MAX_CROSSWORD_LETTERS;
    })) p.push('editor.problem.clueAnswer');
  }
  if (s.type === 'word_search') {
    const size = s.grid_size ?? 10;
    if (size < MIN_WORD_GRID || size > MAX_WORD_GRID) p.push('editor.problem.gridSize');
    if (!s.pool_from && opts.length === 0) p.push('editor.problem.searchWords');
    if (opts.length > MAX_SEARCH_WORDS) p.push('editor.problem.tooManyWords');
    const words = opts.map((o) => puzzleLetters(o.label));
    if (words.some((w) => w === null || [...w].length < 2)) p.push('editor.problem.searchWord');
    else if (words.some((w) => [...w!].length > size)) p.push('editor.problem.wordTooLong');
    const keys = words.filter((w) => w);
    if (new Set(keys).size !== keys.length) p.push('editor.problem.duplicateTerms');
  }
  if (s.type === 'bingo') {
    if (!s.pool_from && opts.length < bingoCells(s)) p.push('editor.problem.bingoTerms');
    if (opts.length > MAX_BINGO_TERMS) p.push('editor.problem.tooManyTerms');
    if (opts.some((o) => !o.label.trim())) p.push('editor.problem.emptyOption');
    const keys = opts.map((o) => o.label.trim().toLowerCase()).filter((k) => k);
    if (new Set(keys).size !== keys.length) p.push('editor.problem.duplicateTerms');
  }
  return p;
}

/** Problems of the exercise types and of two-axis positioning. */
export function exerciseProblems(s: Slide): string[] {
  const p: string[] = [];
  const n = (s.options ?? []).length;
  switch (s.type) {
    case 'quadrant_notes': {
      const cats = s.categories ?? [];
      if (cats.length !== 4 || cats.some((c) => !c.label.trim())) p.push('editor.problem.areas');
      break;
    }
    case 'prediction':
      if (s.format === 'number') {
        const lo = s.min_value ?? 0;
        const hi = s.max_value ?? 100;
        if (!(hi > lo) || !((s.step ?? 1) > 0) || (s.step ?? 1) > hi - lo) p.push('editor.problem.range');
        else if (s.correct_value === undefined || s.correct_value < lo || s.correct_value > hi) p.push('editor.problem.correctValue');
      } else if ((s.correct ?? []).length !== 1 || !(s.options ?? []).some((o) => o.id === s.correct![0])) p.push('editor.problem.actual');
      break;
    case 'before_after':
      if (s.format === 'scale' && !((s.scale_min ?? 1) < (s.scale_max ?? 5))) p.push('editor.problem.range');
      break;
    case 'best_worst': {
      const k = s.set_size ?? 0;
      if (k < 3 || k > Math.min(n, MAX_BW_SET)) p.push('editor.problem.setSize');
      if ((s.rounds ?? 0) < 1 || (s.rounds ?? 0) > MAX_BW_ROUNDS) p.push('editor.problem.rounds');
      if (n > MAX_EXERCISE_ITEMS) p.push('editor.problem.tooManyItems');
      break;
    }
    case 'pairwise': {
      const r = s.rounds ?? 0;
      if (r < 1 || r > Math.min((n * (n - 1)) / 2, MAX_PAIR_ROUNDS)) p.push('editor.problem.rounds');
      if (n > MAX_EXERCISE_ITEMS) p.push('editor.problem.tooManyItems');
      break;
    }
    case 'matrix': {
      const st = s.steps ?? 0;
      if (st !== 0 && (st < 2 || st > MAX_MATRIX_STEPS)) p.push('editor.problem.steps');
      break;
    }
  }
  return p;
}

export function duplicateSlide(s: Slide): Slide {
  const copy: Slide = JSON.parse(JSON.stringify(s));
  copy.id = localID('s');
  if (copy.options && copy.type !== 'yes_no' && copy.quiz_kind !== 'true_false') {
    const ids = new Map<string, string>();
    copy.options = copy.options.map((o) => {
      const id = localID('o');
      ids.set(o.id, id);
      return { ...o, id };
    });
    if (copy.correct) copy.correct = copy.correct.map((c) => ids.get(c) ?? c);
  }
  if (copy.categories) {
    const cids = new Map<string, string>();
    copy.categories = copy.categories.map((c) => {
      const id = localID('c');
      cids.set(c.id, id);
      return { ...c, id };
    });
    if (copy.quiz_kind === 'categorize' && copy.options) copy.options = copy.options.map((o) => ({ ...o, match: o.match ? (cids.get(o.match) ?? o.match) : o.match }));
  }
  return copy;
}

/** Reads a number input; empty or invalid input gives undefined. */
export function parseNumber(raw: string): number | undefined {
  if (raw.trim() === '') return undefined;
  const v = Number(raw.replace(',', '.'));
  return Number.isFinite(v) ? v : undefined;
}
