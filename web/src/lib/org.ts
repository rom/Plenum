// Pure helpers for organisational units, groups and the participant access
// policy (exam mode). The server decides everything; these only shape the UI.

export interface UnitLike {
  id: string;
  parent_id: string;
  name: string;
}

export interface UnitNode<U extends UnitLike = UnitLike> {
  unit: U;
  level: number; // 1 for roots
  children: UnitNode<U>[];
}

/**
 * Builds the unit forest. Units whose parent is unknown (outside the
 * caller's scope) become roots; children are sorted by name.
 */
export function buildTree<U extends UnitLike>(units: U[]): UnitNode<U>[] {
  const ids = new Set(units.map((u) => u.id));
  const kids = new Map<string, U[]>();
  for (const u of units) {
    const p = u.parent_id && ids.has(u.parent_id) && u.parent_id !== u.id ? u.parent_id : '';
    kids.set(p, [...(kids.get(p) ?? []), u]);
  }
  const seen = new Set<string>();
  const make = (parent: string, level: number): UnitNode<U>[] =>
    (kids.get(parent) ?? [])
      .filter((u) => !seen.has(u.id) && seen.add(u.id))
      .sort((a, b) => a.name.localeCompare(b.name))
      .map((u) => ({ unit: u, level, children: make(u.id, level + 1) }));
  return make('', 1);
}

/** The tree items in display order, skipping children of collapsed nodes. */
export function visibleNodes<U extends UnitLike>(tree: UnitNode<U>[], expanded: Set<string>): UnitNode<U>[] {
  const out: UnitNode<U>[] = [];
  const walk = (nodes: UnitNode<U>[]) => {
    for (const n of nodes) {
      out.push(n);
      if (n.children.length && expanded.has(n.unit.id)) walk(n.children);
    }
  };
  walk(tree);
  return out;
}

/** The parent node of id in the visible list, if any. */
function parentOf<U extends UnitLike>(nodes: UnitNode<U>[], i: number): number {
  for (let k = i - 1; k >= 0; k--) if (nodes[k].level < nodes[i].level) return k;
  return -1;
}

export interface TreeMove {
  focus: number; // index in the visible list
  expand?: string; // unit id to expand
  collapse?: string; // unit id to collapse
}

/**
 * Keyboard behaviour of the WAI-ARIA tree view pattern on the visible items:
 * Up/Down move, Right expands or enters, Left collapses or goes to the
 * parent, Home/End jump. Returns null for keys the tree does not handle.
 */
export function treeKey<U extends UnitLike>(nodes: UnitNode<U>[], i: number, key: string, expanded: Set<string>): TreeMove | null {
  if (!nodes.length) return null;
  const n = nodes[i];
  switch (key) {
    case 'ArrowDown':
      return { focus: Math.min(i + 1, nodes.length - 1) };
    case 'ArrowUp':
      return { focus: Math.max(i - 1, 0) };
    case 'Home':
      return { focus: 0 };
    case 'End':
      return { focus: nodes.length - 1 };
    case 'ArrowRight':
      if (!n?.children.length) return { focus: i };
      if (!expanded.has(n.unit.id)) return { focus: i, expand: n.unit.id };
      return { focus: i + 1 };
    case 'ArrowLeft': {
      if (n?.children.length && expanded.has(n.unit.id)) return { focus: i, collapse: n.unit.id };
      const p = parentOf(nodes, i);
      return { focus: p >= 0 ? p : i };
    }
  }
  return null;
}

/** "District › School A" for a unit id ("" when unknown). */
export function unitPath(units: UnitLike[], id: string | undefined, sep = ' › '): string {
  const byId = new Map(units.map((u) => [u.id, u]));
  const names: string[] = [];
  let cur = id ? byId.get(id) : undefined;
  for (let guard = 0; cur && guard < 10; guard++) {
    names.unshift(cur.name);
    cur = cur.parent_id ? byId.get(cur.parent_id) : undefined;
  }
  return names.join(sep);
}

/** Options for a unit picker: every unit with its indented path, in tree order. */
export function unitOptions<U extends UnitLike>(units: U[]): { id: string; label: string; level: number }[] {
  return visibleNodes(buildTree(units), new Set(units.map((u) => u.id))).map((n) => ({
    id: n.unit.id,
    label: '  '.repeat(n.level - 1) + n.unit.name,
    level: n.level,
  }));
}

/** The ids of id and all units below it. */
export function subtreeIds(units: UnitLike[], id: string): Set<string> {
  const out = new Set<string>([id]);
  let grew = true;
  while (grew) {
    grew = false;
    for (const u of units) {
      if (u.parent_id && out.has(u.parent_id) && !out.has(u.id)) {
        out.add(u.id);
        grew = true;
      }
    }
  }
  return out;
}

/** Splits a free-text list (commas, spaces, new lines) into unique entries. */
export function splitList(text: string, lower = false): string[] {
  const out: string[] = [];
  for (let part of text.split(/[\s,;]+/)) {
    part = part.trim().replace(/^@/, '');
    if (lower) part = part.toLowerCase();
    if (part && !out.includes(part)) out.push(part);
  }
  return out;
}

/** Splits group names, one per line (names may contain spaces). */
export function splitLines(text: string): string[] {
  const out: string[] = [];
  for (const line of text.split(/\r?\n/)) {
    const v = line.trim();
    if (v && !out.includes(v)) out.push(v);
  }
  return out;
}

const domainRe = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$/;

/** Domains that the server would refuse (for inline feedback). */
export function invalidDomains(domains: string[]): string[] {
  return domains.filter((d) => d.length > 253 || !domainRe.test(d));
}

/** Where the join page sends a participant to sign in. */
export function signInURL(code: string): string {
  return '/api/v1/participant/sso/start?code=' + encodeURIComponent(code);
}

/** Reads the ?sso= result the server appends after a participant sign-in. */
export function ssoResult(search: string): 'ok' | 'denied' | 'failed' | '' {
  const v = new URLSearchParams(search).get('sso');
  return v === 'ok' || v === 'denied' || v === 'failed' ? v : '';
}
