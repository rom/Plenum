// Helpers of the puzzle types (crossword, bingo, word search, jigsaw). The
// bingo card and the jigsaw's starting arrangement mirror internal/model
// exactly: the server rejects marks that are not on the participant's own
// card.
import type { CrossEntry, CrosswordGrid, Slide } from './types';
import { rng } from './exercises';

/** Limits of the puzzle types (internal/model/puzzles.go). */
export const MIN_CROSSWORD_WORDS = 2;
export const MAX_CROSSWORD_WORDS = 30;
export const MAX_CROSSWORD_LETTERS = 20;
export const MAX_BINGO_TERMS = 75;
export const MAX_BINGO_RUNES = 60;
export const BINGO_SIZES = [3, 4, 5];
export const MIN_WORD_GRID = 6;
export const MAX_WORD_GRID = 16;
export const MAX_SEARCH_WORDS = 20;
/** Words one word search answer may mark at once. */
export const MAX_FINDS = 5;
export const JIGSAW_SIZES = [3, 4, 5, 6];
export const MAX_PUZZLE_POINTS = 10000;

/** Grid letters of an answer: upper case, NFC, spaces/hyphens/apostrophes left out; null if it holds anything else. */
export function puzzleLetters(s: string): string | null {
  let out = '';
  for (const ch of s.normalize('NFC')) {
    if (/\p{L}/u.test(ch)) out += ch.toUpperCase();
    else if (!/[\s\-‐‑'’]/u.test(ch)) return null;
  }
  return out;
}

/** Terms a bingo card holds (the free centre is not a term). */
export function bingoCells(s: Pick<Slide, 'card_size' | 'free_center'>): number {
  const n = s.card_size ?? 4;
  return n * n - (s.free_center ? 1 : 0);
}

/**
 * A participant's bingo card, row by row ("" is a free square): a seeded
 * Fisher–Yates shuffle of the slide's terms, the same as on the server.
 */
export function bingoCard(s: Slide, pid: string): string[] {
  const n = s.card_size ?? 0;
  if (s.type !== 'bingo' || n <= 0) return [];
  const ids = (s.options ?? []).map((o) => o.id);
  const next = rng(`${pid}\0${s.id}\0bingo`);
  for (let i = ids.length - 1; i > 0; i--) {
    const j = next() % (i + 1);
    [ids[i], ids[j]] = [ids[j], ids[i]];
  }
  const terms = ids.slice(0, bingoCells(s));
  const centre = s.free_center ? Math.floor((n * n) / 2) : -1;
  const card: string[] = [];
  let k = 0;
  for (let i = 0; i < n * n; i++) {
    if (i === centre || k >= terms.length) card.push('');
    else card.push(terms[k++]);
  }
  return card;
}

/** Square indexes of every line of an n×n card: rows, columns, both diagonals. */
export function bingoLines(n: number): number[][] {
  const out: number[][] = [];
  for (let r = 0; r < n; r++) {
    out.push(Array.from({ length: n }, (_, c) => r * n + c));
    out.push(Array.from({ length: n }, (_, c) => c * n + r));
  }
  out.push(Array.from({ length: n }, (_, i) => i * n + i));
  out.push(Array.from({ length: n }, (_, i) => i * n + n - 1 - i));
  return out;
}

/** Whether a card is a bingo (same rule as the server): free squares count, marked ones too once called (classic). */
export function bingoWon(s: Slide, card: string[], marked: Set<string>, called: Set<string>): boolean {
  const counts = (id: string) => id === '' || (marked.has(id) && (s.bingo_mode === 'buzzword' || called.has(id)));
  if (card.length === 0) return false;
  if (s.bingo_win === 'full') return card.every(counts);
  return bingoLines(s.card_size ?? 0).some((line) => line.every((i) => i < card.length && counts(card[i])));
}

/** The squares that make a line on the card (marked, not necessarily called), for highlighting. */
export function bingoLineSquares(s: Slide, card: string[], marked: Set<string>): Set<number> {
  const on = (i: number) => card[i] === '' || marked.has(card[i]);
  const out = new Set<number>();
  for (const line of bingoLines(s.card_size ?? 0)) if (line.every(on)) line.forEach((i) => out.add(i));
  return out;
}

/** One cell of a crossword grid. */
export interface CrossCell {
  row: number;
  col: number;
  /** The letter, when known (presenters, solved words, after the reveal). */
  letter?: string;
  /** Clue number shown in the corner, if a word starts here. */
  number?: number;
  /** The ids of the words through this cell. */
  words: string[];
}

/** Cells of a crossword grid by "row,col". shown limits letters to those words (all when undefined). */
export function crosswordCells(g: CrosswordGrid | undefined, shown?: Set<string>): Map<string, CrossCell> {
  const out = new Map<string, CrossCell>();
  for (const e of g?.entries ?? []) {
    const letters = e.answer ? Array.from(e.answer) : [];
    for (let k = 0; k < e.length; k++) {
      const row = e.down ? e.row + k : e.row;
      const col = e.down ? e.col : e.col + k;
      const key = `${row},${col}`;
      const c = out.get(key) ?? { row, col, words: [] };
      c.words.push(e.id);
      if (k === 0) c.number = e.number;
      if (letters[k] && (!shown || shown.has(e.id))) c.letter = letters[k];
      out.set(key, c);
    }
  }
  return out;
}

/** The entries of a crossword in clue-list order: across first, then down, by number. */
export function clueOrder(g: CrosswordGrid | undefined): { across: CrossEntry[]; down: CrossEntry[] } {
  const es = [...(g?.entries ?? [])].sort((a, b) => a.number - b.number);
  return { across: es.filter((e) => !e.down), down: es.filter((e) => e.down) };
}

/** Milliseconds as m:ss. */
export function duration(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

/** Whether a slide is one of the puzzle types (participants keep playing: the answer form stays open). */
export function isPuzzle(t: string | undefined): boolean {
  return t === 'crossword' || t === 'bingo' || t === 'word_search' || t === 'jigsaw' || t === 'sudoku' || t === 'nonogram';
}

/** The cells from (r, c) to (r2, c2) when they lie on a row, column or diagonal (else null). */
export function lineCells(r: number, c: number, r2: number, c2: number): [number, number][] | null {
  const dr = Math.sign(r2 - r);
  const dc = Math.sign(c2 - c);
  const n = Math.max(Math.abs(r2 - r), Math.abs(c2 - c));
  if (n === 0 || (r !== r2 && c !== c2 && Math.abs(r2 - r) !== Math.abs(c2 - c))) return null;
  return Array.from({ length: n + 1 }, (_, k) => [r + k * dr, c + k * dc] as [number, number]);
}

/** The letters of a word search grid from (r, c) to (r2, c2), or '' when that is not a straight line. */
export function lineText(rows: string[], r: number, c: number, r2: number, c2: number): string {
  const cells = lineCells(r, c, r2, c2);
  if (!cells) return '';
  const grid = rows.map((x) => Array.from(x));
  return cells.map(([y, x]) => grid[y]?.[x] ?? '').join('');
}

/** The word a straight line of letters spells (either way round), by option id, or ''. */
export function spelledWord(s: Slide, text: string): string {
  const back = Array.from(text).reverse().join('');
  for (const o of s.options ?? []) {
    const w = puzzleLetters(o.label);
    if (w && (w === text || w === back)) return o.id;
  }
  return '';
}

/**
 * A participant's starting jigsaw (model.JigsawStart): a seeded shuffle of
 * the pieces, never already solved, and with rotation a quarter-turn
 * count per slot.
 */
export function jigsawStart(s: Slide, pid: string): { pieces: number[]; turns?: number[] } {
  const k = s.jigsaw_size ?? 0;
  const n = k * k;
  if (s.type !== 'jigsaw' || n < 4) return { pieces: [] };
  const next = rng(`${pid}\0${s.id}\0jigsaw`);
  const pieces = Array.from({ length: n }, (_, i) => i);
  for (let i = n - 1; i > 0; i--) {
    const j = next() % (i + 1);
    [pieces[i], pieces[j]] = [pieces[j], pieces[i]];
  }
  if (pieces.every((p, i) => p === i)) [pieces[0], pieces[1]] = [pieces[1], pieces[0]];
  if (!s.rotation) return { pieces };
  return { pieces, turns: Array.from({ length: n }, () => next() % 4) };
}

/** Whether the piece in a slot is in place and upright. */
export function jigsawPlaced(pieces: number[], turns: number[] | undefined, slot: number): boolean {
  return pieces[slot] === slot && !(turns?.[slot] ?? 0);
}

/** CSS background of piece p of an n×n cut of an image. */
export function jigsawBackground(image: string, n: number, p: number): string {
  const r = Math.floor(p / n);
  const c = p % n;
  const at = (i: number) => (n > 1 ? (100 * i) / (n - 1) : 0);
  return `background-image: url("${image.replace(/["\\]/g, '')}"); background-size: ${n * 100}% ${n * 100}%; background-position: ${at(c)}% ${at(r)}%;`;
}
