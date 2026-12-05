import { describe, expect, it } from 'vitest';
import type { CrosswordGrid, Slide } from '../src/lib/types';
import { bingoCard, bingoCells, bingoLines, bingoLineSquares, bingoWon, clueOrder, crosswordCells, duration, isPuzzle, lineCells, lineText, puzzleLetters, spelledWord } from '../src/lib/puzzles';
import { isInteractive, newSlide, puzzleProblems, slideProblems, slideTypes, typeIcon } from '../src/lib/slides';
import { sampleResults } from '../src/lib/sample';

const tr = (k: string) => k;
const terms = (n: number) => Array.from({ length: n }, (_, i) => ({ id: 't' + String.fromCharCode(97 + i), label: 'Term ' + i }));
const bingo = (over: Partial<Slide> = {}): Slide => ({ id: 'fixed', type: 'bingo', title: 'B', card_size: 3, options: terms(9), ...over }) as Slide;

describe('puzzle letters', () => {
  it('keeps letters in upper case and leaves out spaces, hyphens and apostrophes', () => {
    expect(puzzleLetters('New York')).toBe('NEWYORK');
    expect(puzzleLetters('jack-in-the-box')).toBe('JACKINTHEBOX');
    expect(puzzleLetters("o'clock")).toBe('OCLOCK');
    expect(puzzleLetters('smörgåsbord')).toBe('SMÖRGÅSBORD');
    expect(puzzleLetters('ærø')).toBe('ÆRØ');
    // NFD input is composed first
    expect(puzzleLetters('å')).toBe('Å');
    expect(puzzleLetters('R2D2')).toBeNull();
    expect(puzzleLetters('')).toBe('');
  });
});

describe('bingo cards', () => {
  it('match the server shuffle exactly (internal/model/puzzles_test.go)', () => {
    expect(bingoCard(bingo(), 'pid').join(',')).toBe('tg,tc,tf,th,ti,te,ta,td,tb');
  });
  it('are stable, differ between players and use each term once', () => {
    const s = bingo({ card_size: 4, options: terms(20) });
    const a = bingoCard(s, 'p1');
    expect(bingoCard(s, 'p1')).toEqual(a);
    expect(bingoCard(s, 'p2')).not.toEqual(a);
    expect(a).toHaveLength(16);
    expect(new Set(a).size).toBe(16);
  });
  it('have a free centre and free squares when terms run out', () => {
    const s = bingo({ card_size: 5, free_center: true, options: terms(24) });
    expect(bingoCells(s)).toBe(24);
    const c = bingoCard(s, 'x');
    expect(c[12]).toBe('');
    expect(c.filter((x) => x === '')).toHaveLength(1);
    const few = bingoCard(bingo({ options: terms(5) }), 'x');
    expect(few.filter((x) => x === '')).toHaveLength(4);
    expect(bingoCells({})).toBe(16);
  });
  it('are empty for other slides', () => {
    expect(bingoCard({ ...bingo(), type: 'crossword' }, 'x')).toEqual([]);
    expect(bingoCard(bingo({ card_size: 0 }), 'x')).toEqual([]);
  });
  it('find lines and wins like the server', () => {
    expect(bingoLines(3)).toHaveLength(8);
    expect(bingoLines(3)).toContainEqual([0, 4, 8]);
    expect(bingoLines(3)).toContainEqual([2, 4, 6]);
    const s = bingo();
    const card = bingoCard(s, 'pid');
    const row = new Set(card.slice(0, 3));
    expect(bingoWon(s, card, row, new Set())).toBe(false);
    expect(bingoWon(s, card, row, row)).toBe(true);
    expect(bingoWon({ ...s, bingo_mode: 'buzzword' }, card, row, new Set())).toBe(true);
    expect(bingoWon({ ...s, bingo_win: 'full' }, card, row, row)).toBe(false);
    const all = new Set(card);
    expect(bingoWon({ ...s, bingo_win: 'full' }, card, all, all)).toBe(true);
    expect(bingoWon(s, [], all, all)).toBe(false);
    expect([...bingoLineSquares(s, card, row)].sort()).toEqual([0, 1, 2]);
    expect(bingoLineSquares(s, card, new Set()).size).toBe(0);
    // a free centre counts on its own
    const f = bingo({ free_center: true, options: terms(8) });
    const fc = bingoCard(f, 'q');
    const diag = new Set([fc[0], fc[8]]);
    expect(bingoWon({ ...f, bingo_mode: 'buzzword' }, fc, diag, new Set())).toBe(true);
  });
});

describe('crossword grids', () => {
  const g: CrosswordGrid = {
    width: 5, height: 4,
    entries: [
      { id: 'a', number: 1, down: false, row: 0, col: 0, length: 5, answer: 'EARTH' },
      { id: 'b', number: 2, down: true, row: 0, col: 1, length: 4, answer: 'ABLE' },
      { id: 'c', number: 1, down: true, row: 0, col: 0, length: 3, answer: 'ELF' },
    ],
  };
  it('places letters and numbers by cell', () => {
    const cells = crosswordCells(g);
    expect(cells.get('0,0')).toMatchObject({ letter: 'E', number: 1, words: ['a', 'c'] });
    expect(cells.get('3,1')).toMatchObject({ letter: 'E', words: ['b'] });
    expect(cells.size).toBe(5 + 3 + 2);
    const some = crosswordCells(g, new Set(['b']));
    expect(some.get('0,0')?.letter).toBeUndefined();
    expect(some.get('0,1')?.letter).toBe('A');
    const hidden = crosswordCells({ ...g, entries: g.entries.map((e) => ({ ...e, answer: '' })) });
    expect(hidden.get('0,1')?.letter).toBeUndefined();
    expect(crosswordCells(undefined).size).toBe(0);
  });
  it('orders clues across first, then down, by number', () => {
    const o = clueOrder(g);
    expect(o.across.map((e) => e.id)).toEqual(['a']);
    expect(o.down.map((e) => e.id)).toEqual(['c', 'b']);
    expect(clueOrder(undefined)).toEqual({ across: [], down: [] });
  });
  it('formats durations and recognises puzzles', () => {
    expect(duration(75_000)).toBe('1:15');
    expect(duration(-5)).toBe('0:00');
    expect(isPuzzle('crossword') && isPuzzle('bingo')).toBe(true);
    expect(isPuzzle('quiz') || isPuzzle(undefined)).toBe(false);
  });
});

describe('puzzle slides in the editor', () => {
  it('are in the add-slide menu with icons and count as interactive', () => {
    for (const t of ['crossword', 'bingo'] as const) {
      expect(slideTypes).toContain(t);
      expect(typeIcon[t]).toBe(t);
      expect(isInteractive(t)).toBe(true);
    }
  });
  it('start valid', () => {
    for (const t of ['crossword', 'bingo'] as const) {
      const s = newSlide(t, (k: string) => (k.startsWith('editor.default.answer') ? 'Word' + k.slice(-1).replace(/\d/, (d) => 'abc'[+d - 1]) : k));
      expect(puzzleProblems(s)).toEqual([]);
      expect(slideProblems(s)).toEqual([]);
    }
  });
  it('report crossword problems', () => {
    const s = newSlide('crossword', tr);
    s.options = [{ id: 'a', label: '', match: 'A1' }];
    s.solve_share = 120;
    expect(puzzleProblems(s)).toEqual(['editor.problem.solveShare', 'editor.problem.clues', 'editor.problem.clueText', 'editor.problem.clueAnswer']);
    s.options = [{ id: 'a', label: 'x', match: 'ab' }, { id: 'b', label: 'y', match: 'a'.repeat(21) }];
    s.solve_share = 50;
    expect(puzzleProblems(s)).toEqual(['editor.problem.clueAnswer']);
  });
  it('report bingo problems', () => {
    const s = bingo({ options: [...terms(3), { id: 'x', label: 'term 0' }, { id: 'y', label: ' ' }] });
    expect(puzzleProblems(s)).toEqual(['editor.problem.bingoTerms', 'editor.problem.emptyOption', 'editor.problem.duplicateTerms']);
    expect(puzzleProblems({ ...s, pool_from: 'w', options: [] })).toEqual([]);
    expect(puzzleProblems(bingo({ options: terms(26).concat(Array.from({ length: 50 }, (_, i) => ({ id: 'z' + i, label: 'z' + i }))) }))).toEqual(['editor.problem.tooManyTerms']);
  });
});

describe('puzzle sample results', () => {
  it('fill a crossword board and a bingo heat map', () => {
    const cw = newSlide('crossword', tr);
    cw.crossword = { width: 9, height: 1, entries: (cw.options ?? []).map((o, i) => ({ id: o.id, number: i + 1, down: false, row: 0, col: i * 3, length: 2, answer: 'AB' })) };
    const r = sampleResults(cw).puzzle!;
    expect(r.parts).toHaveLength(3);
    expect(r.parts[2].shown).toBe(false);
    expect(r.crossword?.entries[2].answer).toBe('');
    expect(r.parts[0].value).toBe('AB');
    expect(sampleResults(newSlide('crossword', tr)).puzzle?.crossword).toBeUndefined();
    const b = sampleResults(bingo()).puzzle!;
    expect(b.called).toEqual(['ta', 'td', 'tg']);
    expect(b.finishers).toHaveLength(3);
    expect(sampleResults(bingo({ bingo_mode: 'buzzword' })).puzzle?.called).toEqual([]);
  });
});

describe('word search', () => {
  const rows = ['CATX', 'XOXX', 'XXWX', 'DOGX'];
  const ws = (over: Partial<Slide> = {}): Slide =>
    ({ id: 'w', type: 'word_search', title: 'W', grid_size: 8, options: [{ id: 'a', label: 'cat' }, { id: 'b', label: 'Cow' }, { id: 'c', label: 'dog' }], ...over }) as Slide;
  it('finds straight lines and the words they spell', () => {
    expect(lineCells(0, 0, 0, 2)).toEqual([[0, 0], [0, 1], [0, 2]]);
    expect(lineCells(2, 2, 0, 0)).toEqual([[2, 2], [1, 1], [0, 0]]);
    expect(lineCells(0, 0, 1, 2)).toBeNull();
    expect(lineCells(1, 1, 1, 1)).toBeNull();
    expect(lineText(rows, 0, 0, 2, 2)).toBe('COW');
    expect(lineText(rows, 3, 2, 3, 0)).toBe('GOD');
    expect(lineText(rows, 0, 0, 1, 2)).toBe('');
    expect(spelledWord(ws(), 'COW')).toBe('b');
    expect(spelledWord(ws(), 'GOD')).toBe('c');
    expect(spelledWord(ws(), 'XYZ')).toBe('');
    expect(isPuzzle('word_search')).toBe(true);
  });
  it('is in the editor and reports problems', () => {
    expect(slideTypes).toContain('word_search');
    expect(typeIcon.word_search).toBe('wordsearch');
    expect(puzzleProblems(newSlide('word_search', (k: string) => (k.startsWith('editor.default.searchWord') ? 'word' + 'abcde'[+k.slice(-1) - 1] : k)))).toEqual([]);
    expect(puzzleProblems(ws({ grid_size: 5, options: [] }))).toEqual(['editor.problem.gridSize', 'editor.problem.searchWords']);
    expect(puzzleProblems(ws({ options: [{ id: 'a', label: 'r2d2' }] }))).toEqual(['editor.problem.searchWord']);
    expect(puzzleProblems(ws({ grid_size: 6, options: [{ id: 'a', label: 'abcdefg' }, { id: 'b', label: 'ab' }, { id: 'c', label: 'a-b' }] }))).toEqual(['editor.problem.wordTooLong', 'editor.problem.duplicateTerms']);
    expect(puzzleProblems(ws({ options: Array.from({ length: 21 }, (_, i) => ({ id: 'x' + i, label: 'word' + 'abcdefghijklmnopqrstu'[i] })) }))).toEqual(['editor.problem.tooManyWords']);
    expect(puzzleProblems(ws({ pool_from: 'p', options: [], grid_size: undefined }))).toEqual([]);
  });
  it('has sample results', () => {
    const s = ws({ word_grid: { size: 4, rows, words: [{ id: 'a', row: 0, col: 0, row2: 0, col2: 2 }, { id: 'c', row: 3, col: 2, row2: 3, col2: 0 }] } });
    const r = sampleResults(s).puzzle!;
    expect(r.parts).toHaveLength(3);
    expect(r.word_grid?.words?.map((w) => w.id)).toEqual(['a']);
    expect(sampleResults(ws()).puzzle?.word_grid).toBeUndefined();
  });
});
