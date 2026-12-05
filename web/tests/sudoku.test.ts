import { describe, expect, it } from 'vitest';
import type { Slide } from '../src/lib/types';
import { checkSudoku, countSudoku, newSudokuSeed, sudokuBox, sudokuCells, sudokuConflicts, sudokuFits, sudokuUnits } from '../src/lib/sudoku';
import { isInteractive, newSlide, puzzleProblems, slideTypes, typeIcon } from '../src/lib/slides';
import { isPuzzle } from '../src/lib/puzzles';
import { sampleResults } from '../src/lib/sample';

const tr = (k: string) => k;
const solved4 = '1234341221434321';

describe('sudoku helpers', () => {
  it('know the boxes and units of each size', () => {
    expect(sudokuBox(4)).toEqual([2, 2]);
    expect(sudokuBox(6)).toEqual([2, 3]);
    expect(sudokuBox(9)).toEqual([3, 3]);
    const u6 = sudokuUnits(6);
    expect(u6).toHaveLength(18);
    expect(u6[12]).toEqual([0, 1, 2, 6, 7, 8]);
    expect(u6[13]).toEqual([3, 4, 5, 9, 10, 11]);
    expect(sudokuUnits(9).every((u) => u.length === 9)).toBe(true);
  });
  it('find conflicts from the rules only', () => {
    const cells = sudokuCells(solved4);
    expect(sudokuConflicts(cells, 4).size).toBe(0);
    cells[1] = 1; // row 1 and box 1 now have two 1s; column 2 too
    expect([...sudokuConflicts(cells, 4)].sort((a, b) => a - b)).toEqual([0, 1, 9]);
    expect(sudokuConflicts([0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0], 4).size).toBe(0);
    expect(sudokuCells(undefined)).toEqual([]);
    expect(sudokuCells('10x2')).toEqual([1, 0, 0, 2]);
  });
  it('count solutions', () => {
    expect(countSudoku(sudokuCells('1234341221430000'), 4)).toBe(1);
    expect(countSudoku(new Array(16).fill(0), 4)).toBe(2);
    expect(countSudoku(new Array(16).fill(0), 4, 5)).toBe(5);
    expect(countSudoku(sudokuCells('0230000000010004'), 4)).toBe(0);
  });
  it('read typed puzzles like the server (internal/model/sudoku_test.go)', () => {
    expect(checkSudoku(4, '12|34\n34|12\n----\n21|43\n43|2_').problem).toBeNull();
    expect(checkSudoku(4, '1,2,3,4,3,4,1,2,2,1,4,3,4,3,2,1').problem).toBeNull();
    const cases: [string, string, Record<string, string | number>?][] = [
      ['12', 'sudoku.problem.count', { size: 4, cells: 16, found: 2 }],
      ['1234341221434x21', 'sudoku.problem.char', { char: 'x', max: 4 }],
      ['0000000000000005', 'sudoku.problem.char', { char: '5', max: 4 }],
      ['1100000000000000', 'sudoku.problem.row', { number: 1, digit: 1 }],
      ['1000100000000000', 'sudoku.problem.column', { number: 1, digit: 1 }],
      ['1000010000000000', 'sudoku.problem.box', { number: 1, digit: 1 }],
      ['1234341221434312', 'sudoku.problem.column', { number: 3, digit: 1 }],
      ['0000000000000000', 'sudoku.problem.many'],
      ['.23. .... ...1 ...4', 'sudoku.problem.none'],
    ];
    for (const [text, key, params] of cases) expect(checkSudoku(4, text).problem, text).toEqual(params ? { key, params } : { key });
    // A known 9×9 puzzle with one solution.
    const p = '53..7....6..195....98....6.8...6...34..8.3..17...2...6.6....28....419..5....8..79';
    const r = checkSudoku(9, p);
    expect(r.problem).toBeNull();
    expect(r.cells.filter((v) => v)).toHaveLength(30);
  });
  it('make random seeds and check grids', () => {
    expect(newSudokuSeed()).toBeGreaterThan(0);
    const g = { size: 4, box_rows: 2, box_cols: 2, puzzle: '1234341221430000', givens: 12 };
    expect(sudokuFits(g, 4)).toBe(true);
    expect(sudokuFits(g, 9) || sudokuFits(undefined, 4)).toBe(false);
  });
});

describe('sudoku slides', () => {
  const sd = (over: Partial<Slide> = {}): Slide => ({ id: 's', type: 'sudoku', title: 'S', sudoku_size: 4, difficulty: 'easy', sudoku_seed: 3, ...over }) as Slide;
  it('are in the editor and report problems', () => {
    expect(slideTypes).toContain('sudoku');
    expect(typeIcon.sudoku).toBe('sudoku');
    expect(isInteractive('sudoku') && isPuzzle('sudoku')).toBe(true);
    const s = newSlide('sudoku', tr);
    expect(s.sudoku_size).toBe(9);
    expect(s.difficulty).toBe('medium');
    expect(s.sudoku_seed).toBeGreaterThan(0);
    expect(puzzleProblems(s)).toEqual([]);
    expect(puzzleProblems(sd({ sudoku_size: 5 }))).toEqual(['editor.problem.sudokuSize']);
    expect(puzzleProblems(sd({ difficulty: 'insane' as never }))).toEqual(['editor.problem.sudokuLevel']);
    expect(puzzleProblems(sd({ sudoku_givens: '1100' }))).toEqual(['editor.problem.sudokuGivens']);
    expect(puzzleProblems(sd({ sudoku_givens: '1234341221430000', difficulty: 'insane' as never }))).toEqual([]);
  });
  it('has sample results that fill some cells and never send the solution', () => {
    const g = { size: 4, box_rows: 2, box_cols: 2, puzzle: '1234341221430000', solution: solved4, givens: 12 };
    const r = sampleResults(sd({ sudoku: g })).puzzle!;
    expect(r.parts).toHaveLength(4);
    expect(r.sudoku?.solution).toBeUndefined();
    const shown = r.parts.filter((p) => p.shown).map((p) => Number(p.id));
    expect(shown.length).toBeGreaterThan(0);
    for (const i of shown) expect(r.sudoku!.puzzle[i]).toBe(solved4[i]);
    expect(sampleResults(sd()).puzzle?.parts).toEqual([]);
  });
});
