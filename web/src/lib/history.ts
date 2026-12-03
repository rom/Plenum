// Undo/redo history for the editor.
//
// The history stores whole snapshots (the editor serialises the document to
// a string, so a snapshot is cheap to compare and immune to later
// mutation). Each recorded change carries a label (what was done, for the
// screen-reader announcement) and an optional coalescing key: consecutive
// changes with the same key within `coalesceMs` (typing in one field) merge
// into one undo step. The number of steps is bounded.

export interface HistoryOptions<T> {
  /** Maximum number of undo steps kept (default 100). */
  limit?: number;
  /** Changes with the same key closer than this merge (default 1000 ms). */
  coalesceMs?: number;
  /** Clock, injectable for tests. */
  now?: () => number;
  /** Snapshot equality; changes equal to the present state are ignored. */
  equals?: (a: T, b: T) => boolean;
}

export interface Step<T> {
  state: T;
  /** What the undone (or redone) change did. */
  label: string;
}

interface Entry<T> {
  state: T;
  label: string;
}

export class History<T> {
  private past: Entry<T>[] = [];
  private future: Entry<T>[] = [];
  private lastKey: string | undefined;
  private lastAt = 0;
  private readonly limit: number;
  private readonly coalesceMs: number;
  private readonly now: () => number;
  private readonly equals: (a: T, b: T) => boolean;

  constructor(
    private current: T,
    opts: HistoryOptions<T> = {},
  ) {
    this.limit = Math.max(1, Math.floor(opts.limit ?? 100));
    this.coalesceMs = Math.max(0, opts.coalesceMs ?? 1000);
    this.now = opts.now ?? (() => Date.now());
    this.equals = opts.equals ?? Object.is;
  }

  /** The state the history considers current. */
  get present(): T {
    return this.current;
  }
  get canUndo(): boolean {
    return this.past.length > 0;
  }
  get canRedo(): boolean {
    return this.future.length > 0;
  }
  /** Number of undo steps available. */
  get depth(): number {
    return this.past.length;
  }
  /** Label of the change the next undo would revert. */
  get undoLabel(): string | undefined {
    return this.past[this.past.length - 1]?.label;
  }
  /** Label of the change the next redo would re-apply. */
  get redoLabel(): string | undefined {
    return this.future[this.future.length - 1]?.label;
  }

  /**
   * Records `next` as the new present after a change described by `label`.
   * Returns false when nothing changed.
   */
  record(next: T, label: string, key?: string): boolean {
    if (this.equals(next, this.current)) return false;
    const t = this.now();
    const merge = key !== undefined && key === this.lastKey && t - this.lastAt <= this.coalesceMs && this.past.length > 0 && this.future.length === 0;
    if (!merge) {
      this.past.push({ state: this.current, label });
      if (this.past.length > this.limit) this.past.splice(0, this.past.length - this.limit);
    }
    this.current = next;
    this.future = [];
    this.lastKey = key;
    this.lastAt = t;
    return true;
  }

  /** Reverts the last change. */
  undo(): Step<T> | null {
    const e = this.past.pop();
    if (!e) return null;
    this.future.push({ state: this.current, label: e.label });
    this.current = e.state;
    this.lastKey = undefined;
    return { state: e.state, label: e.label };
  }

  /** Re-applies the last undone change. */
  redo(): Step<T> | null {
    const e = this.future.pop();
    if (!e) return null;
    this.past.push({ state: this.current, label: e.label });
    this.current = e.state;
    this.lastKey = undefined;
    return { state: e.state, label: e.label };
  }

  /**
   * Rewrites every stored state (past, present and future), e.g. to merge
   * another editor's saved changes into all undo steps, so undoing a local
   * change never reverts somebody else's work.
   */
  map(fn: (state: T) => T): void {
    this.past = this.past.map((e) => ({ state: fn(e.state), label: e.label }));
    this.future = this.future.map((e) => ({ state: fn(e.state), label: e.label }));
    this.current = fn(this.current);
    this.lastKey = undefined;
  }

  /** Starts over from `state` (e.g. after reloading the document). */
  reset(state: T): void {
    this.current = state;
    this.past = [];
    this.future = [];
    this.lastKey = undefined;
  }
}

export interface UndoKeyLike {
  key: string;
  ctrlKey?: boolean;
  metaKey?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
}

/**
 * Maps a key event to 'undo' or 'redo': Ctrl/Cmd+Z undoes, Ctrl/Cmd+Shift+Z
 * and Ctrl/Cmd+Y redo. Alt combinations are left alone (AltGr on some
 * keyboard layouts).
 */
export function undoShortcut(e: UndoKeyLike): 'undo' | 'redo' | null {
  if (!(e.ctrlKey || e.metaKey) || e.altKey) return null;
  const k = e.key.toLowerCase();
  if (k === 'z') return e.shiftKey ? 'redo' : 'undo';
  if (k === 'y' && !e.shiftKey) return 'redo';
  return null;
}
