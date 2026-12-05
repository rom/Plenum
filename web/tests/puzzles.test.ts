import { describe, expect, it } from 'vitest';
import type { CrosswordGrid, Slide } from '../src/lib/types';
import { bingoCard, bingoCells, bingoLines, bingoLineSquares, bingoWon, clueOrder, crosswordCells, duration, isPuzzle, puzzleLetters } from '../src/lib/puzzles';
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
