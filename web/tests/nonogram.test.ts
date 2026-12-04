import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import type { Slide } from '../src/lib/types';
import {
  imageToNonogram, lineClue, lineDone, MAX_NONO_SIDE, MIN_NONO_SIDE, NONO_FILLED, NONO_MARKED, NONO_PICTURES, NONO_UNKNOWN, nonoClues, nonoMatches, nonoPicture, resizeNonogram,
} from '../src/lib/nonogram';
import { isInteractive, newSlide, puzzleProblems, slideTypes, typeIcon } from '../src/lib/slides';
import { isPuzzle } from '../src/lib/puzzles';
import { sampleResults } from '../src/lib/sample';
import NonogramBoard from '../src/components/NonogramBoard.svelte';

const tr = (k: string) => k;

describe('nonogram clues', () => {
  it('are the runs of filled cells', () => {
    expect(lineClue([])).toEqual([]);
    expect(lineClue([false, false])).toEqual([]);
    expect(lineClue([true, true, false, true])).toEqual([2, 1]);
    expect(lineClue([false, true, true, true])).toEqual([3]);
    const c = nonoClues(2, 3, (i) => '110011'[i] === '1');
    expect(c.rowClues).toEqual([[2], [2]]);
    expect(c.colClues).toEqual([[1], [2], [1]]);
  });
  it('tell a matching answer and finished lines', () => {
    const { rowClues, colClues } = nonoClues(2, 2, (i) => i === 0 || i === 3);
    expect(nonoMatches(rowClues, colClues, [1, 2, 0, 1])).toBe(true);
    expect(nonoMatches(rowClues, colClues, [1, 1, 0, 1])).toBe(false);
    // Any grid that gives the clues counts: the mirrored diagonal too.
    expect(nonoMatches(rowClues, colClues, [0, 1, 1, 0])).toBe(true);
    expect(lineDone([2], [NONO_FILLED, NONO_FILLED, NONO_MARKED])).toBe(true);
    expect(lineDone([2], [NONO_FILLED, NONO_UNKNOWN, NONO_FILLED])).toBe(false);
    expect(lineDone([], [NONO_MARKED, NONO_UNKNOWN])).toBe(true);
  });
});

describe('built-in pictures', () => {
  it('are rectangular, within the limits and read as cells', () => {
    expect(Object.keys(NONO_PICTURES)).toEqual(['heart', 'star', 'house', 'tree', 'cat', 'smiley', 'boat', 'snowflake']);
    for (const [name, rows] of Object.entries(NONO_PICTURES)) {
      const p = nonoPicture(name)!;
      expect(p.rows, name).toBe(rows.length);
      expect(rows.every((r) => r.length === p.cols), name).toBe(true);
      expect(p.rows >= MIN_NONO_SIDE && p.rows <= MAX_NONO_SIDE && p.cols >= MIN_NONO_SIDE && p.cols <= MAX_NONO_SIDE).toBe(true);
      expect(p.cells).toMatch(/^[01]+$/);
      expect(p.cells).toHaveLength(p.rows * p.cols);
    }
    expect(nonoPicture('dragon')).toBeNull();
  });
  it('resize keeping the top-left corner', () => {
    expect(resizeNonogram('1001', 2, 2, 3, 3)).toBe('100010000');
    expect(resizeNonogram('100010000', 3, 3, 2, 2)).toBe('1001');
  });
});

describe('image conversion', () => {
  // A 4 × 2 image: left half black, right half white; one transparent pixel.
  const px = (rgba: number[][]) => Uint8ClampedArray.from(rgba.flat());
  const K = [0, 0, 0, 255], W = [255, 255, 255, 255], RED = [200, 0, 0, 255], CLEAR = [0, 0, 0, 0];
  it('fills cells darker than the threshold, with their colours', () => {
    const data = px([K, K, W, W, K, K, W, CLEAR]);
    expect(imageToNonogram(data, 4, 2, 1, 2, 128)).toEqual({ cells: '10', colors: ['#000000', ''] });
    expect(imageToNonogram(data, 4, 2, 1, 2, 128, true)).toEqual({ cells: '01', colors: ['', '#ffffff'] });
    expect(imageToNonogram(data, 4, 2, 2, 4, 128).cells).toBe('11001100');
  });
  it('averages blocks and handles more cells than pixels', () => {
    const data = px([RED, W]);
    // Red is dark enough (brightness 60): filled in its own colour.
    const r = imageToNonogram(data, 2, 1, 1, 2, 128);
    expect(r).toEqual({ cells: '10', colors: ['#c80000', ''] });
    // Averaged with white (brightness ~157) it is light.
    expect(imageToNonogram(data, 2, 1, 1, 1, 128).cells).toBe('0');
    expect(imageToNonogram(px([K]), 1, 1, 2, 2, 128).cells).toBe('1111');
  });
});

describe('nonogram slides', () => {
  const ng = (over: Partial<Slide> = {}): Slide => ({ id: 'n', type: 'nonogram', title: 'N', nono_rows: 5, nono_cols: 5, nono_cells: '1'.repeat(5) + '0'.repeat(20), ...over }) as Slide;
  it('are in the editor and report problems', () => {
    expect(slideTypes).toContain('nonogram');
    expect(typeIcon.nonogram).toBe('nonogram');
    expect(isInteractive('nonogram') && isPuzzle('nonogram')).toBe(true);
    const s = newSlide('nonogram', tr);
    expect(s.nono_picture).toBe('heart');
    expect(s.nono_cells).toBe(nonoPicture('heart')!.cells);
    expect(puzzleProblems(s)).toEqual([]);
    expect(puzzleProblems(ng({ nono_rows: 4 }))).toEqual(['editor.problem.nonoSize']);
    expect(puzzleProblems(ng({ nono_cols: 16 }))).toEqual(['editor.problem.nonoSize']);
    expect(puzzleProblems(ng({ nono_cells: '1' }))).toEqual(['editor.problem.nonoCells']);
    expect(puzzleProblems(ng({ nono_cells: '0'.repeat(25) }))).toEqual(['editor.problem.nonoEmpty']);
    expect(puzzleProblems(ng({ nono_rows: undefined, nono_cols: undefined, nono_cells: '1'.repeat(100) }))).toEqual([]);
  });
  it('has sample results that show some filled cells only', () => {
    const s = ng();
    const { rowClues, colClues } = nonoClues(5, 5, (i) => s.nono_cells![i] === '1');
    s.nonogram = { rows: 5, cols: 5, row_clues: rowClues, col_clues: colClues, cells: s.nono_cells, colors: ['#ff0000'], stuck: [3] };
    const r = sampleResults(s).puzzle!;
    expect(r.parts).toHaveLength(5);
    expect(r.nonogram?.colors).toBeUndefined();
    expect(r.nonogram?.stuck).toBeUndefined();
    const shown = r.parts.filter((p) => p.shown).map((p) => Number(p.id));
    expect(shown.length).toBeGreaterThan(0);
    expect(shown.length).toBeLessThan(5);
    for (let i = 0; i < 25; i++) expect(r.nonogram!.cells![i] === '1').toBe(shown.includes(i));
    expect(sampleResults(ng()).puzzle?.parts).toEqual([]);
  });
  it('board shows clues as headers, colours and hatched cells', () => {
    const grid = { rows: 5, cols: 5, row_clues: [[5], [], [], [], [1, 1]], col_clues: [[1], [1], [1], [1], [1]] };
    const html = render(NonogramBoard, {
      props: { grid, cells: '11111' + '0'.repeat(15) + '10001', colors: ['#123456'], stuck: new Set([24]), label: 'Board', filledText: 'filled', emptyText: 'empty', stuckText: 'guess' },
    }).body;
    expect(html).toContain('<caption class="sr-only">Board</caption>');
    expect(html).toMatch(/<th scope="row"[^>]*>5<\/th>/);
    expect(html).toMatch(/<th scope="row"[^>]*>0<\/th>/);
    expect(html).toMatch(/<th scope="row"[^>]*>1 1<\/th>/);
    expect(html).toContain('--color: #123456');
    expect(html).toContain('filled, guess');
    expect((html.match(/>filled</g) ?? []).length).toBe(6);
  });
});
