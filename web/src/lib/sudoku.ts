// Sudoku helpers for the editor and the phone: the grid's boxes, reading
// a typed puzzle with the same rules as internal/model/sudoku.go
// (CheckSudoku), counting its solutions, and the conflicts a participant
// can see from the rules alone (never from the solution, which stays on
// the server until the reveal).
import type { SudokuGrid } from './types';

export const SUDOKU_SIZES = [4, 6, 9];
export const SUDOKU_LEVELS = ['easy', 'medium', 'hard'] as const;

/** Box rows and columns of a grid size (4: 2×2, 6: 2×3, 9: 3×3). */
export function sudokuBox(n: number): [number, number] {
  return n === 4 ? [2, 2] : n === 6 ? [2, 3] : [3, 3];
}

/** The rows, columns and boxes of an n×n grid as cell indexes. */
export function sudokuUnits(n: number): number[][] {
  const [br, bc] = sudokuBox(n);
  const units: number[][] = [];
  for (let r = 0; r < n; r++) units.push(Array.from({ length: n }, (_, c) => r * n + c));
  for (let c = 0; c < n; c++) units.push(Array.from({ length: n }, (_, r) => r * n + c));
  for (let r0 = 0; r0 < n; r0 += br)
    for (let c0 = 0; c0 < n; c0 += bc) {
      const u: number[] = [];
      for (let r = r0; r < r0 + br; r++) for (let c = c0; c < c0 + bc; c++) u.push(r * n + c);
      units.push(u);
    }
  return units;
}

/** Cells whose digit appears twice in a row, column or box. */
export function sudokuConflicts(cells: number[], n: number): Set<number> {
  const out = new Set<number>();
  for (const u of sudokuUnits(n)) {
    const at = new Map<number, number[]>();
    for (const i of u) if (cells[i]) at.set(cells[i], [...(at.get(cells[i]) ?? []), i]);
    for (const list of at.values()) if (list.length > 1) list.forEach((i) => out.add(i));
  }
  return out;
}

/** The digits of a grid string ("0" for empty) as numbers. */
export function sudokuCells(s: string | undefined): number[] {
  return [...(s ?? '')].map((ch) => Number(ch) || 0);
}

/** Counts the solutions of a grid (0 = empty), stopping at limit. */
export function countSudoku(cells: number[], n: number, limit = 2): number {
  const units = sudokuUnits(n);
  const peers = cells.map((_, i) => [...new Set(units.filter((u) => u.includes(i)).flat())].filter((j) => j !== i));
  const g = [...cells];
  let count = 0;
  const solve = (): boolean => {
    let best = -1;
    let bestOpts: number[] = [];
    for (let i = 0; i < g.length; i++) {
      if (g[i]) continue;
      const used = new Set(peers[i].map((j) => g[j]));
      const opts: number[] = [];
      for (let d = 1; d <= n; d++) if (!used.has(d)) opts.push(d);
      if (!opts.length) return false;
      if (best < 0 || opts.length < bestOpts.length) [best, bestOpts] = [i, opts];
      if (opts.length === 1) break;
    }
    if (best < 0) return ++count >= limit;
    for (const d of bestOpts) {
      g[best] = d;
      if (solve()) return true;
    }
    g[best] = 0;
    return false;
  };
  solve();
  return count;
}

/** A problem with a typed puzzle: an i18n key and its parameters, or null when it is a valid sudoku. */
export type SudokuProblem = { key: string; params?: Record<string, string | number> };

/** Reads a typed puzzle like the server does and says what is wrong with it. */
export function checkSudoku(n: number, text: string): { cells: number[]; problem: SudokuProblem | null } {
  const cells: number[] = [];
  for (const ch of text) {
    if (ch === '.' || ch === '_' || ch === '0') cells.push(0);
    else if (ch >= '1' && ch <= String(n)) cells.push(Number(ch));
    else if (!/[|\-+\s,]/.test(ch)) return { cells, problem: { key: 'sudoku.problem.char', params: { char: ch, max: n } } };
  }
  if (cells.length !== n * n) return { cells, problem: { key: 'sudoku.problem.count', params: { size: n, cells: n * n, found: cells.length } } };
  const units = sudokuUnits(n);
  const names = ['row', 'column', 'box'];
  for (let k = 0; k < units.length; k++) {
    const seen = new Set<number>();
    for (const i of units[k]) {
      const v = cells[i];
      if (!v) continue;
      if (seen.has(v)) return { cells, problem: { key: `sudoku.problem.${names[Math.floor(k / n)]}`, params: { number: (k % n) + 1, digit: v } } };
      seen.add(v);
    }
  }
  const sol = countSudoku(cells, n);
  if (sol === 0) return { cells, problem: { key: 'sudoku.problem.none' } };
  if (sol > 1) return { cells, problem: { key: 'sudoku.problem.many' } };
  return { cells, problem: null };
}

/** A new random seed for the generator ("New puzzle"). */
export function newSudokuSeed(): number {
  const a = new Uint32Array(1);
  crypto.getRandomValues(a);
  return a[0] || 1;
}

/** Whether a computed grid belongs to the given size (the editor shows it only then). */
export function sudokuFits(g: SudokuGrid | undefined, n: number): g is SudokuGrid {
  return !!g && g.size === n && g.puzzle.length === n * n;
}
