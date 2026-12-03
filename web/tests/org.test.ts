import { describe, expect, it } from 'vitest';
import {
  buildTree,
  invalidDomains,
  signInURL,
  splitLines,
  splitList,
  ssoResult,
  subtreeIds,
  treeKey,
  unitOptions,
  unitPath,
  visibleNodes,
} from '../src/lib/org';

const units = [
  { id: 'd', parent_id: '', name: 'District' },
  { id: 'b', parent_id: 'd', name: 'School B' },
  { id: 'a', parent_id: 'd', name: 'School A' },
  { id: 'a1', parent_id: 'a', name: 'Class A1' },
  { id: 'x', parent_id: 'outside', name: 'Zby' }, // parent out of scope
  { id: 'self', parent_id: 'self', name: 'Loop' },
];

describe('buildTree', () => {
  it('nests, sorts and promotes orphans to roots', () => {
    const tree = buildTree(units);
    expect(tree.map((n) => n.unit.id)).toEqual(['d', 'self', 'x']);
    expect(tree[0].children.map((n) => n.unit.id)).toEqual(['a', 'b']);
    expect(tree[0].children[0].children[0].level).toBe(3);
  });
  it('handles an empty list', () => {
    expect(buildTree([])).toEqual([]);
  });
});

describe('visibleNodes and treeKey', () => {
  const tree = buildTree(units);
  it('hides collapsed children', () => {
    expect(visibleNodes(tree, new Set()).map((n) => n.unit.id)).toEqual(['d', 'self', 'x']);
    expect(visibleNodes(tree, new Set(['d', 'a'])).map((n) => n.unit.id)).toEqual(['d', 'a', 'a1', 'b', 'self', 'x']);
  });
  it('follows the ARIA tree keyboard pattern', () => {
    const open = new Set(['d', 'a']);
    const vis = visibleNodes(tree, open);
    expect(treeKey(vis, 0, 'ArrowDown', open)).toEqual({ focus: 1 });
    expect(treeKey(vis, 5, 'ArrowDown', open)).toEqual({ focus: 5 });
    expect(treeKey(vis, 0, 'ArrowUp', open)).toEqual({ focus: 0 });
    expect(treeKey(vis, 3, 'ArrowUp', open)).toEqual({ focus: 2 });
    expect(treeKey(vis, 3, 'Home', open)).toEqual({ focus: 0 });
    expect(treeKey(vis, 0, 'End', open)).toEqual({ focus: 5 });
    // Right: expanded parent → first child; leaf → stays.
    expect(treeKey(vis, 0, 'ArrowRight', open)).toEqual({ focus: 1 });
    expect(treeKey(vis, 2, 'ArrowRight', open)).toEqual({ focus: 2 });
    // Left: expanded → collapse; child → parent; root leaf → stays.
    expect(treeKey(vis, 1, 'ArrowLeft', open)).toEqual({ focus: 1, collapse: 'a' });
    expect(treeKey(vis, 2, 'ArrowLeft', open)).toEqual({ focus: 1 });
    expect(treeKey(vis, 4, 'ArrowLeft', open)).toEqual({ focus: 4 });
    expect(treeKey(vis, 0, 'Enter', open)).toBeNull();
    const closed = new Set<string>();
    const vis2 = visibleNodes(tree, closed);
    expect(treeKey(vis2, 0, 'ArrowRight', closed)).toEqual({ focus: 0, expand: 'd' });
    expect(treeKey([], 0, 'ArrowDown', closed)).toBeNull();
  });
});

describe('unit helpers', () => {
  it('names paths', () => {
    expect(unitPath(units, 'a1')).toBe('District › School A › Class A1');
    expect(unitPath(units, 'x', '/')).toBe('Zby');
    expect(unitPath(units, '')).toBe('');
    expect(unitPath(units, undefined)).toBe('');
    expect(unitPath(units, 'nope')).toBe('');
  });
  it('lists picker options in tree order with indentation', () => {
    const opts = unitOptions(units.slice(0, 4));
    expect(opts.map((o) => o.id)).toEqual(['d', 'a', 'a1', 'b']);
    expect(opts[2].label).toBe('    Class A1');
    expect(opts[2].level).toBe(3);
  });
  it('collects subtrees', () => {
    expect([...subtreeIds(units, 'd')].sort()).toEqual(['a', 'a1', 'b', 'd']);
    expect([...subtreeIds(units, 'b')]).toEqual(['b']);
  });
});

describe('access policy helpers', () => {
  it('splits lists', () => {
    expect(splitList(' @School.se, elev.se\nschool.se;  ', true)).toEqual(['school.se', 'elev.se']);
    expect(splitList('A B a')).toEqual(['A', 'B', 'a']);
    expect(splitList('')).toEqual([]);
    expect(splitLines('Klass 7B\r\n\n Klass 7B \nExam')).toEqual(['Klass 7B', 'Exam']);
  });
  it('flags invalid domains', () => {
    expect(invalidDomains(['school.se', 'localhost', 'a b.se', '-x.se', 'x'.repeat(250) + '.se'])).toEqual([
      'localhost',
      'a b.se',
      '-x.se',
      'x'.repeat(250) + '.se',
    ]);
  });
  it('builds the sign-in link and reads the result', () => {
    expect(signInURL('123 456')).toBe('/api/v1/participant/sso/start?code=123%20456');
    expect(ssoResult('?sso=ok')).toBe('ok');
    expect(ssoResult('?sso=denied&x=1')).toBe('denied');
    expect(ssoResult('?sso=failed')).toBe('failed');
    expect(ssoResult('?sso=<script>')).toBe('');
    expect(ssoResult('')).toBe('');
  });
});
