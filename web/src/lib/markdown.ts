// A small, safe Markdown parser for the in-app help (pure).
//
// It turns the documentation files (docs/*.md) into a tree that a Svelte
// component renders with ordinary elements, so no HTML string is ever
// injected: raw HTML in the source is dropped (blocks) or shown as text
// (inline). Links are kept only when they are web or mail addresses or point
// at another part of the help; anything else (javascript:, data:, relative
// files that are not in the help) becomes plain text.
//
// Supported: ATX headings, paragraphs, emphasis, strong, inline code, links,
// autolinks, ordered and unordered (nested) lists, fenced code, block
// quotes, GitHub tables and horizontal rules. Images are omitted (the help
// does not serve the screenshots), and so are Mermaid diagrams, which the
// guides also describe in words.

export type DocId = 'usage' | 'changelog' | 'faq' | 'tutorial';

export type Inline =
  | { t: 'text'; v: string }
  | { t: 'code'; v: string }
  | { t: 'em'; c: Inline[] }
  | { t: 'strong'; c: Inline[] }
  | { t: 'link'; href: string; c: Inline[] }
  | { t: 'doclink'; doc: DocId | null; anchor: string; c: Inline[] };

export type Align = 'left' | 'right' | 'center' | null;

export type Block =
  | { t: 'h'; level: number; id: string; c: Inline[] }
  | { t: 'p'; c: Inline[] }
  | { t: 'list'; ordered: boolean; start: number; items: Block[][] }
  | { t: 'code'; lang: string; v: string }
  | { t: 'quote'; c: Block[] }
  | { t: 'table'; align: Align[]; head: Inline[][]; rows: Inline[][][] }
  | { t: 'hr' };

/** The documentation files shown in the help, by file name. */
export const DOC_FILES: Record<string, DocId> = {
  'USAGE.md': 'usage',
  'CHANGELOG.md': 'changelog',
  'FAQ.md': 'faq',
  'TUTORIAL.md': 'tutorial',
};

export type Href = { kind: 'web'; href: string } | { kind: 'doc'; doc: DocId | null; anchor: string } | { kind: 'none' };

/**
 * Classifies a link target. Web (http, https) and mail addresses are kept;
 * "#anchor" stays in the current document (doc null); "USAGE.md#x" and the
 * like go to another help document; everything else is dropped.
 */
export function classifyHref(raw: string): Href {
  const href = raw.trim();
  if (/^(https?:\/\/|mailto:)[^\s"'<>`]+$/i.test(href) && !/[\u0000-\u001f]/.test(href)) return { kind: 'web', href };
  if (href.startsWith('#')) return { kind: 'doc', doc: null, anchor: decodeAnchor(href.slice(1)) };
  const m = /^(?:\.\/)?(?:(?:\.\.\/)?docs\/)?([A-Z]+\.md)(?:#(.*))?$/.exec(href);
  if (m && DOC_FILES[m[1]]) return { kind: 'doc', doc: DOC_FILES[m[1]], anchor: decodeAnchor(m[2] ?? '') };
  return { kind: 'none' };
}

function decodeAnchor(a: string): string {
  try {
    return decodeURIComponent(a);
  } catch {
    return a;
  }
}

/** GitHub's heading anchors: lower case, punctuation dropped, spaces to hyphens. */
export function slugify(text: string): string {
  return text
    .toLowerCase()
    .replace(/[^\p{L}\p{M}\p{N}\p{Pc} -]/gu, '')
    .replace(/ /g, '-');
}

/** The plain text of inline nodes (for anchors, search and the contents). */
export function inlineText(nodes: Inline[]): string {
  let s = '';
  for (const n of nodes) s += n.t === 'text' || n.t === 'code' ? n.v : inlineText(n.c);
  return s;
}

/** The plain text of blocks (for search). */
export function blockText(blocks: Block[]): string {
  const out: string[] = [];
  for (const b of blocks) {
    switch (b.t) {
      case 'h':
      case 'p':
        out.push(inlineText(b.c));
        break;
      case 'list':
        for (const it of b.items) out.push(blockText(it));
        break;
      case 'code':
        out.push(b.v);
        break;
      case 'quote':
        out.push(blockText(b.c));
        break;
      case 'table':
        for (const row of [b.head, ...b.rows]) out.push(row.map(inlineText).join(' '));
        break;
    }
  }
  return out.filter(Boolean).join('\n');
}

// ---------- inline ----------

const ESCAPABLE = '\\`*_{}[]()#+-.!|<>~"\'';

function closeRun(s: string, from: number, marker: string, len: number): number {
  const run = marker.repeat(len);
  for (let i = from; i < s.length; i++) {
    if (s[i] === '\\') {
      i++;
      continue;
    }
    if (s[i] === '`') {
      // Skip code spans: emphasis never closes inside them.
      let n = 1;
      while (s[i + n] === '`') n++;
      const end = s.indexOf('`'.repeat(n), i + n);
      if (end > 0) i = end + n - 1;
      continue;
    }
    if (s.startsWith(run, i) && s[i + len] !== marker && s[i - 1] !== marker && s[i - 1] !== ' ' && i > from) {
      if (marker === '_' && /[\p{L}\p{N}]/u.test(s[i + len] ?? '')) continue;
      return i;
    }
  }
  return -1;
}

function matchBracket(s: string, i: number): number {
  let depth = 0;
  for (let j = i; j < s.length; j++) {
    if (s[j] === '\\') {
      j++;
      continue;
    }
    if (s[j] === '[') depth++;
    else if (s[j] === ']' && --depth === 0) return j;
  }
  return -1;
}

function matchParen(s: string, i: number): number {
  let depth = 0;
  for (let j = i; j < s.length; j++) {
    if (s[j] === '(') depth++;
    else if (s[j] === ')' && --depth === 0) return j;
    else if (s[j] === ' ' || s[j] === '\n') {
      // A title after the address ends the address part.
      if (depth === 1 && s[j + 1] === '"') {
        const q = s.indexOf('"', j + 2);
        if (q > 0 && s[q + 1] === ')') return q + 1;
      }
    }
  }
  return -1;
}

/** Parses inline Markdown into nodes. Text is never interpreted as HTML. */
export function parseInline(s: string, depth = 0): Inline[] {
  const out: Inline[] = [];
  let buf = '';
  const flush = () => {
    if (buf) out.push({ t: 'text', v: buf });
    buf = '';
  };
  if (depth > 8) return [{ t: 'text', v: s }];
  for (let i = 0; i < s.length; i++) {
    const ch = s[i];
    if (ch === '\\' && i + 1 < s.length && ESCAPABLE.includes(s[i + 1])) {
      buf += s[++i];
      continue;
    }
    if (ch === '\n') {
      buf += ' ';
      continue;
    }
    if (ch === '`') {
      let n = 1;
      while (s[i + n] === '`') n++;
      const end = s.indexOf('`'.repeat(n), i + n);
      if (end > 0 && s[end + n] !== '`') {
        flush();
        let v = s.slice(i + n, end).replace(/\n/g, ' ');
        if (/^ .* $/.test(v)) v = v.slice(1, -1);
        out.push({ t: 'code', v });
        i = end + n - 1;
        continue;
      }
      buf += '`'.repeat(n);
      i += n - 1;
      continue;
    }
    if (ch === '<') {
      const m = /^<((?:https?:\/\/|mailto:)[^\s<>]+)>/i.exec(s.slice(i));
      if (m) {
        flush();
        const h = classifyHref(m[1]);
        out.push(h.kind === 'web' ? { t: 'link', href: h.href, c: [{ t: 'text', v: m[1].replace(/^mailto:/i, '') }] } : { t: 'text', v: m[1] });
        i += m[0].length - 1;
        continue;
      }
    }
    if (ch === '[' || (ch === '!' && s[i + 1] === '[')) {
      const img = ch === '!';
      const open = img ? i + 1 : i;
      const close = matchBracket(s, open);
      if (close > 0 && s[close + 1] === '(') {
        const end = matchParen(s, close + 1);
        if (end > 0) {
          flush();
          if (!img) {
            const target = s.slice(close + 2, end).trim().replace(/\s+"[^"]*"$/, '').replace(/^<(.*)>$/, '$1');
            const label = parseInline(s.slice(open + 1, close), depth + 1);
            const h = classifyHref(target);
            if (h.kind === 'web') out.push({ t: 'link', href: h.href, c: label });
            else if (h.kind === 'doc') out.push({ t: 'doclink', doc: h.doc, anchor: h.anchor, c: label });
            else out.push(...label);
          }
          i = end;
          continue;
        }
      }
    }
    if (ch === '*' || ch === '_') {
      let n = 1;
      while (s[i + n] === ch) n++;
      const prev = s[i - 1] ?? ' ';
      const next = s[i + n] ?? ' ';
      const opens = next !== ' ' && next !== '\n' && !(ch === '_' && /[\p{L}\p{N}]/u.test(prev));
      if (opens && n <= 3) {
        const len = n === 3 ? 2 : n;
        const end = closeRun(s, i + n, ch, n);
        if (end > 0) {
          flush();
          const inner = parseInline(s.slice(i + n, end), depth + 1);
          if (n === 3) out.push({ t: 'strong', c: [{ t: 'em', c: inner }] });
          else out.push(len === 2 ? { t: 'strong', c: inner } : { t: 'em', c: inner });
          i = end + n - 1;
          continue;
        }
      }
      buf += ch.repeat(n);
      i += n - 1;
      continue;
    }
    buf += ch;
  }
  flush();
  return out;
}

// ---------- blocks ----------

const FENCE = /^(\s*)(`{3,}|~{3,})\s*([\w+-]*)/;
const HEADING = /^ {0,3}(#{1,6})\s+(.*?)\s*#*\s*$/;
const HR = /^ {0,3}(?:(?:\*\s*){3,}|(?:-\s*){3,}|(?:_\s*){3,})$/;
const LIST = /^(\s*)([*+-]|\d{1,9}[.)])(\s+|$)/;
const QUOTE = /^ {0,3}> ?/;
const HTML_BLOCK = /^ {0,3}<(?:[a-zA-Z][\w-]*|\/[a-zA-Z]|!--)/;
const TABLE_SEP = /^\s*\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?\s*$/;

function indentOf(line: string): number {
  let n = 0;
  for (const ch of line) {
    if (ch === ' ') n++;
    else if (ch === '\t') n += 4 - (n % 4);
    else break;
  }
  return n;
}

function dedent(line: string, n: number): string {
  let i = 0;
  let w = 0;
  while (i < line.length && w < n && (line[i] === ' ' || line[i] === '\t')) {
    w += line[i] === '\t' ? 4 - (w % 4) : 1;
    i++;
  }
  return line.slice(i);
}

function splitRow(line: string): string[] {
  let s = line.trim();
  if (s.startsWith('|')) s = s.slice(1);
  if (s.endsWith('|') && !s.endsWith('\\|')) s = s.slice(0, -1);
  const cells: string[] = [];
  let cur = '';
  let code = false;
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '\\' && s[i + 1] === '|') {
      cur += '|';
      i++;
    } else if (s[i] === '`') {
      code = !code;
      cur += '`';
    } else if (s[i] === '|' && !code) {
      cells.push(cur.trim());
      cur = '';
    } else cur += s[i];
  }
  cells.push(cur.trim());
  return cells;
}

function startsBlock(line: string, next: string | undefined): boolean {
  return FENCE.test(line) || HEADING.test(line) || HR.test(line) || QUOTE.test(line) || HTML_BLOCK.test(line) || LIST.test(line) || (line.includes('|') && next !== undefined && TABLE_SEP.test(next) && next.includes('-'));
}

function parseLines(lines: string[], depth: number): Block[] {
  const out: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (!line.trim()) {
      i++;
      continue;
    }
    const fence = FENCE.exec(line);
    if (fence) {
      const mark = fence[2];
      const ind = fence[1].length;
      const body: string[] = [];
      i++;
      while (i < lines.length && !(lines[i].trim().startsWith(mark[0].repeat(mark.length)) && lines[i].trim().replace(/[`~]/g, '') === '')) body.push(dedent(lines[i++], ind));
      i++;
      if (fence[3].toLowerCase() !== 'mermaid') out.push({ t: 'code', lang: fence[3], v: body.join('\n') });
      continue;
    }
    const h = HEADING.exec(line);
    if (h) {
      out.push({ t: 'h', level: h[1].length, id: '', c: parseInline(h[2], 0) });
      i++;
      continue;
    }
    if (HR.test(line)) {
      out.push({ t: 'hr' });
      i++;
      continue;
    }
    if (HTML_BLOCK.test(line)) {
      // Raw HTML (pictures, comments) is not rendered: skip to a blank line.
      while (i < lines.length && lines[i].trim()) i++;
      continue;
    }
    if (QUOTE.test(line)) {
      const body: string[] = [];
      while (i < lines.length && lines[i].trim() && (QUOTE.test(lines[i]) || !startsBlock(lines[i], lines[i + 1]))) body.push(lines[i++].replace(QUOTE, ''));
      out.push({ t: 'quote', c: depth < 8 ? parseLines(body, depth + 1) : [{ t: 'p', c: [{ t: 'text', v: body.join(' ') }] }] });
      continue;
    }
    if (line.includes('|') && i + 1 < lines.length && TABLE_SEP.test(lines[i + 1]) && lines[i + 1].includes('-')) {
      const head = splitRow(line);
      const align: Align[] = splitRow(lines[i + 1]).map((c) => (c.startsWith(':') && c.endsWith(':') ? 'center' : c.endsWith(':') ? 'right' : c.startsWith(':') ? 'left' : null));
      i += 2;
      const rows: Inline[][][] = [];
      while (i < lines.length && lines[i].trim() && lines[i].includes('|')) {
        const cells = splitRow(lines[i++]);
        rows.push(head.map((_, k) => parseInline(cells[k] ?? '')));
      }
      out.push({ t: 'table', align: head.map((_, k) => align[k] ?? null), head: head.map((c) => parseInline(c)), rows });
      continue;
    }
    const lm = LIST.exec(line);
    if (lm) {
      const base = indentOf(lm[1]);
      const ordered = /\d/.test(lm[2]);
      const start = ordered ? parseInt(lm[2], 10) : 1;
      const items: Block[][] = [];
      while (i < lines.length) {
        const m = LIST.exec(lines[i]);
        if (!m || indentOf(m[1]) !== base || /\d/.test(m[2]) !== ordered) break;
        const content = base + m[2].length + (m[3].length || 1);
        const body = [lines[i].slice(m[0].length)];
        i++;
        while (i < lines.length) {
          const l = lines[i];
          if (!l.trim()) {
            // A blank line continues the item only if indented text follows.
            let j = i + 1;
            while (j < lines.length && !lines[j].trim()) j++;
            if (j < lines.length && indentOf(lines[j]) > base && !(LIST.test(lines[j]) && indentOf(lines[j]) <= base)) {
              for (; i < j; i++) body.push('');
              continue;
            }
            break;
          }
          const ind = indentOf(l);
          if (ind > base) {
            body.push(dedent(l, Math.min(ind, content)));
            i++;
            continue;
          }
          // A lazy continuation line of the item's paragraph.
          if (!startsBlock(l, lines[i + 1]) && body[body.length - 1]?.trim()) {
            body.push(l);
            i++;
            continue;
          }
          break;
        }
        items.push(depth < 8 ? parseLines(body, depth + 1) : [{ t: 'p', c: [{ t: 'text', v: body.join(' ') }] }]);
        while (i < lines.length && !lines[i].trim()) {
          // Blank lines between items of the same list.
          let j = i;
          while (j < lines.length && !lines[j].trim()) j++;
          const nm = j < lines.length ? LIST.exec(lines[j]) : null;
          if (nm && indentOf(nm[1]) === base) i = j;
          else break;
        }
      }
      out.push({ t: 'list', ordered, start, items });
      continue;
    }
    const para: string[] = [];
    while (i < lines.length && lines[i].trim() && (para.length === 0 || !startsBlock(lines[i], lines[i + 1]))) para.push(lines[i++].trim());
    out.push({ t: 'p', c: parseInline(para.join('\n')) });
  }
  return out;
}

function assignIds(blocks: Block[], seen: Map<string, number>): void {
  for (const b of blocks) {
    if (b.t === 'h') {
      const base = slugify(inlineText(b.c)) || 'section';
      const n = seen.get(base) ?? 0;
      seen.set(base, n + 1);
      b.id = n ? `${base}-${n}` : base;
    } else if (b.t === 'quote') assignIds(b.c, seen);
    else if (b.t === 'list') for (const it of b.items) assignIds(it, seen);
  }
}

/** Parses a Markdown document. Headings get GitHub-style unique anchors. */
export function parseMarkdown(src: string): Block[] {
  const blocks = parseLines(src.replace(/\r\n?/g, '\n').split('\n'), 0);
  assignIds(blocks, new Map());
  return blocks;
}

export interface TocEntry {
  level: number;
  id: string;
  text: string;
}

/** The table of contents: headings of the given levels, in order. */
export function tableOfContents(blocks: Block[], min = 2, max = 3): TocEntry[] {
  return blocks.filter((b): b is Extract<Block, { t: 'h' }> => b.t === 'h' && b.level >= min && b.level <= max).map((b) => ({ level: b.level, id: b.id, text: inlineText(b.c) }));
}
