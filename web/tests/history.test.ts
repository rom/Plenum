import { describe, expect, it } from 'vitest';
import { History, undoShortcut } from '../src/lib/history';

function clock(start = 0) {
  let t = start;
  return { now: () => t, tick: (ms: number) => (t += ms) };
}

describe('History', () => {
  it('undoes and redoes discrete changes in order', () => {
    const h = new History('a');
    expect(h.canUndo).toBe(false);
    expect(h.undo()).toBeNull();
    expect(h.redo()).toBeNull();
    h.record('b', 'add');
    h.record('c', 'delete');
    expect(h.depth).toBe(2);
    expect(h.undoLabel).toBe('delete');
    expect(h.undo()).toEqual({ state: 'b', label: 'delete' });
    expect(h.redoLabel).toBe('delete');
    expect(h.undo()).toEqual({ state: 'a', label: 'add' });
    expect(h.canUndo).toBe(false);
    expect(h.redo()).toEqual({ state: 'b', label: 'add' });
    expect(h.redo()).toEqual({ state: 'c', label: 'delete' });
    expect(h.canRedo).toBe(false);
    expect(h.present).toBe('c');
  });

  it('ignores changes equal to the present state', () => {
    const h = new History({ n: 1 }, { equals: (a, b) => a.n === b.n });
    expect(h.record({ n: 1 }, 'edit')).toBe(false);
    expect(h.canUndo).toBe(false);
    expect(h.record({ n: 2 }, 'edit')).toBe(true);
  });

  it('coalesces typing in one field within the window', () => {
    const c = clock();
    const h = new History('', { now: c.now, coalesceMs: 1000 });
    h.record('h', 'edit', 'title');
    c.tick(300);
    h.record('he', 'edit', 'title');
    c.tick(999);
    h.record('hey', 'edit', 'title');
    expect(h.depth).toBe(1);
    c.tick(1001); // a pause starts a new step
    h.record('hey!', 'edit', 'title');
    expect(h.depth).toBe(2);
    c.tick(10);
    h.record('hey!?', 'edit', 'body'); // another field starts a new step
    expect(h.depth).toBe(3);
    h.record('hey!?.', 'edit'); // no key never merges
    h.record('hey!?..', 'edit');
    expect(h.depth).toBe(5);
    expect(h.undo()?.state).toBe('hey!?.');
    h.undo();
    h.undo();
    h.undo();
    expect(h.undo()?.state).toBe('');
  });

  it('does not merge into a step after undo', () => {
    const c = clock();
    const h = new History('', { now: c.now });
    h.record('a', 'edit', 'f');
    h.record('ab', 'edit', 'f');
    h.undo();
    h.record('x', 'edit', 'f');
    expect(h.depth).toBe(1);
    expect(h.canRedo).toBe(false);
    expect(h.undo()?.state).toBe('');
  });

  it('a new change clears the redo stack', () => {
    const h = new History(0);
    h.record(1, 'a');
    h.record(2, 'b');
    h.undo();
    h.record(3, 'c');
    expect(h.canRedo).toBe(false);
    expect(h.undo()?.state).toBe(1);
  });

  it('bounds the history and drops the oldest steps', () => {
    const h = new History(0, { limit: 100 });
    for (let i = 1; i <= 150; i++) h.record(i, 'edit');
    expect(h.depth).toBe(100);
    let last: number | undefined;
    while (h.canUndo) last = h.undo()?.state;
    expect(last).toBe(50);
    const tiny = new History(0, { limit: 0 });
    tiny.record(1, 'x');
    tiny.record(2, 'x');
    expect(tiny.depth).toBe(1);
  });

  it('resets to a new state', () => {
    const h = new History('a');
    h.record('b', 'x');
    h.undo();
    h.reset('z');
    expect(h.canUndo || h.canRedo).toBe(false);
    expect(h.present).toBe('z');
  });

  it('uses Date.now by default', () => {
    const h = new History('a');
    h.record('b', 'edit', 'k');
    h.record('c', 'edit', 'k');
    expect(h.depth).toBe(1);
  });
});

describe('undoShortcut', () => {
  it('maps Ctrl/Cmd+Z, Ctrl/Cmd+Shift+Z and Ctrl+Y', () => {
    expect(undoShortcut({ key: 'z', ctrlKey: true })).toBe('undo');
    expect(undoShortcut({ key: 'Z', metaKey: true })).toBe('undo');
    expect(undoShortcut({ key: 'Z', ctrlKey: true, shiftKey: true })).toBe('redo');
    expect(undoShortcut({ key: 'z', metaKey: true, shiftKey: true })).toBe('redo');
    expect(undoShortcut({ key: 'y', ctrlKey: true })).toBe('redo');
    expect(undoShortcut({ key: 'Y', metaKey: true })).toBe('redo');
  });
  it('ignores other combinations', () => {
    expect(undoShortcut({ key: 'z' })).toBeNull();
    expect(undoShortcut({ key: 'z', shiftKey: true })).toBeNull();
    expect(undoShortcut({ key: 'z', ctrlKey: true, altKey: true })).toBeNull();
    expect(undoShortcut({ key: 'y', ctrlKey: true, shiftKey: true })).toBeNull();
    expect(undoShortcut({ key: 'x', ctrlKey: true })).toBeNull();
  });
});
