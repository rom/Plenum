// Nonogram helpers for the editor and the phone: the built-in pictures
// (the same as internal/model/nonogram_pictures.go, which a Go test
// checks), clues from a grid, and turning an image into a picture by
// brightness threshold. The picture itself never reaches phones before
// the reveal: they get the clues only.

export const MIN_NONO_SIDE = 5;
export const MAX_NONO_SIDE = 15;
export const NONO_PRESETS = [5, 10, 15];
export const MAX_NONO_CHECKS = 3;

/** Cell states of an answer. */
export const NONO_UNKNOWN = 0;
export const NONO_FILLED = 1;
export const NONO_MARKED = 2;

/** The built-in pictures, drawn for Plenum: '#' filled, '.' empty. */
export const NONO_PICTURES: Record<string, string[]> = {
  heart: ['.##....##.', '####..####', '##########', '##########', '##########', '.########.', '..######..', '...####...', '....##....', '..........'],
  star: ['....##....', '....##....', '...####...', '##########', '.########.', '..######..', '..######..', '.###..###.', '.##....##.', '##......##'],
  house: ['....##....', '...####...', '..######..', '.########.', '##########', '.########.', '.##.##.##.', '.##.##.##.', '.###..###.', '.###..###.'],
  tree: ['....##....', '...####...', '..######..', '...####...', '..######..', '.########.', '##########', '....##....', '....##....', '...####...'],
  cat: ['#........#', '##......##', '###....###', '##########', '#.##..##.#', '##########', '####..####', '###.##.###', '.########.', '..######..'],
  smiley: ['..######..', '.########.', '##########', '###.##.###', '###.##.###', '##########', '##.####.##', '###....###', '.########.', '..######..'],
  boat: ['....#.....', '....##....', '....###...', '....####..', '....#####.', '....#.....', '##########', '.########.', '..######..', '..........'],
  snowflake: ['....#....', '.#.###.#.', '..##.##..', '.##.#.##.', '####.####', '.##.#.##.', '..##.##..', '.#.###.#.', '....#....'],
};

/** A built-in picture as rows, cols and "1"/"0" cells. */
export function nonoPicture(name: string): { rows: number; cols: number; cells: string } | null {
  const p = NONO_PICTURES[name];
  if (!p) return null;
  return { rows: p.length, cols: p[0].length, cells: p.join('').replace(/#/g, '1').replace(/\./g, '0') };
}

/** The runs of filled cells in a line. */
export function lineClue(line: boolean[]): number[] {
  const out: number[] = [];
  let run = 0;
  for (const on of line) {
    if (on) run++;
    else if (run) {
      out.push(run);
      run = 0;
    }
  }
  if (run) out.push(run);
  return out;
}

/** Row and column clues of a grid of filled cells. */
export function nonoClues(rows: number, cols: number, filled: (i: number) => boolean): { rowClues: number[][]; colClues: number[][] } {
  const rowClues = Array.from({ length: rows }, (_, r) => lineClue(Array.from({ length: cols }, (_, c) => filled(r * cols + c))));
  const colClues = Array.from({ length: cols }, (_, c) => lineClue(Array.from({ length: rows }, (_, r) => filled(r * cols + c))));
  return { rowClues, colClues };
}

const same = (a: number[][], b: number[][]) => a.length === b.length && a.every((x, i) => x.length === b[i].length && x.every((v, j) => v === b[i][j]));

/** Whether an answer's filled cells give the clues (the server's completion rule). */
export function nonoMatches(rowClues: number[][], colClues: number[][], cells: number[]): boolean {
  const c = nonoClues(rowClues.length, colClues.length, (i) => cells[i] === NONO_FILLED);
  return same(c.rowClues, rowClues) && same(c.colClues, colClues);
}

/** Whether a line (row or column) of an answer already meets its clue. */
export function lineDone(clue: number[], line: number[]): boolean {
  const got = lineClue(line.map((v) => v === NONO_FILLED));
  return got.length === clue.length && got.every((v, i) => v === clue[i]);
}

/**
 * Turns an image (RGBA pixels, width × height) into a rows × cols
 * picture: each cell is filled when the average brightness of its block
 * is below the threshold (0–255; with invert, above it). Returns the
 * cells ("1"/"0") and each filled cell's average colour as #rrggbb.
 */
export function imageToNonogram(data: ArrayLike<number>, width: number, height: number, rows: number, cols: number, threshold: number, invert = false): { cells: string; colors: string[] } {
  let cells = '';
  const colors: string[] = [];
  const hex = (v: number) => Math.round(v).toString(16).padStart(2, '0');
  for (let r = 0; r < rows; r++) {
    const y0 = Math.floor((r * height) / rows), y1 = Math.max(y0 + 1, Math.floor(((r + 1) * height) / rows));
    for (let c = 0; c < cols; c++) {
      const x0 = Math.floor((c * width) / cols), x1 = Math.max(x0 + 1, Math.floor(((c + 1) * width) / cols));
      let sr = 0, sg = 0, sb = 0, n = 0;
      for (let y = y0; y < y1 && y < height; y++)
        for (let x = x0; x < x1 && x < width; x++) {
          const k = 4 * (y * width + x);
          const a = data[k + 3] / 255;
          // Transparent pixels count as white.
          sr += data[k] * a + 255 * (1 - a);
          sg += data[k + 1] * a + 255 * (1 - a);
          sb += data[k + 2] * a + 255 * (1 - a);
          n++;
        }
      n ||= 1;
      const [R, G, B] = [sr / n, sg / n, sb / n];
      const light = 0.299 * R + 0.587 * G + 0.114 * B;
      const on = invert ? light > threshold : light < threshold;
      cells += on ? '1' : '0';
      colors.push(on ? `#${hex(R)}${hex(G)}${hex(B)}` : '');
    }
  }
  return { cells, colors };
}

/** A picture resized to rows × cols, keeping the top-left cells. */
export function resizeNonogram(cells: string, rows: number, cols: number, toRows: number, toCols: number): string {
  let out = '';
  for (let r = 0; r < toRows; r++)
    for (let c = 0; c < toCols; c++) out += r < rows && c < cols && cells[r * cols + c] === '1' ? '1' : '0';
  return out;
}
