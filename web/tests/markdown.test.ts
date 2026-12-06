import { beforeAll, describe, expect, it } from 'vitest';
import type { Component } from 'svelte';
import { render } from 'svelte/server';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { blockText, classifyHref, inlineText, parseInline, parseMarkdown, slugify, tableOfContents, type Block, type DocId, type Inline } from '../src/lib/markdown';

const docs = join(__dirname, '../../docs');
const read = (f: string) => readFileSync(join(docs, f), 'utf8');

/** Every node of a tree, blocks and inlines, depth first. */
function walk(blocks: Block[], out: (Block | Inline)[] = []): (Block | Inline)[] {
  const inl = (nodes: Inline[]) => {
    for (const n of nodes) {
      out.push(n);
      if (n.t !== 'text' && n.t !== 'code') inl(n.c);
    }
  };
  for (const b of blocks) {
    out.push(b);
    if (b.t === 'h' || b.t === 'p') inl(b.c);
    else if (b.t === 'list') for (const it of b.items) walk(it, out);
    else if (b.t === 'quote') walk(b.c, out);
    else if (b.t === 'table') for (const row of [b.head, ...b.rows]) for (const c of row) inl(c);
  }
  return out;
}

describe('inline Markdown', () => {
  it('parses emphasis, strong, code and escapes', () => {
    expect(parseInline('a *b* c')).toEqual([{ t: 'text', v: 'a ' }, { t: 'em', c: [{ t: 'text', v: 'b' }] }, { t: 'text', v: ' c' }]);
    expect(parseInline('**bold** and __also__')).toEqual([
      { t: 'strong', c: [{ t: 'text', v: 'bold' }] },
      { t: 'text', v: ' and ' },
      { t: 'strong', c: [{ t: 'text', v: 'also' }] },
    ]);
    expect(parseInline('***both***')).toEqual([{ t: 'strong', c: [{ t: 'em', c: [{ t: 'text', v: 'both' }] }] }]);
    expect(parseInline('use `a*b*c` here')).toEqual([{ t: 'text', v: 'use ' }, { t: 'code', v: 'a*b*c' }, { t: 'text', v: ' here' }]);
    expect(parseInline('``a ` b``')).toEqual([{ t: 'code', v: 'a ` b' }]);
    expect(parseInline('\\*not em\\* \\[x\\]')).toEqual([{ t: 'text', v: '*not em* [x]' }]);
    expect(parseInline('snake_case_name and 2 * 3 * 4')).toEqual([{ t: 'text', v: 'snake_case_name and 2 * 3 * 4' }]);
    expect(parseInline('an *unclosed star')).toEqual([{ t: 'text', v: 'an *unclosed star' }]);
    expect(parseInline('a `lonely tick')).toEqual([{ t: 'text', v: 'a `lonely tick' }]);
    expect(parseInline('line\nbreak')).toEqual([{ t: 'text', v: 'line break' }]);
    expect(parseInline('**`code` in bold**')).toEqual([{ t: 'strong', c: [{ t: 'code', v: 'code' }, { t: 'text', v: ' in bold' }] }]);
    expect(parseInline('*a `*` b*')).toEqual([{ t: 'em', c: [{ t: 'text', v: 'a ' }, { t: 'code', v: '*' }, { t: 'text', v: ' b' }] }]);
    expect(parseInline('_x_y')).toEqual([{ t: 'text', v: '_x_y' }]);
  });

  it('keeps web links, follows help links and drops other targets', () => {
    expect(parseInline('[site](https://example.org/a?b=c)')).toEqual([{ t: 'link', href: 'https://example.org/a?b=c', c: [{ t: 'text', v: 'site' }] }]);
    expect(parseInline('[mail](mailto:help@example.org "Write")')).toEqual([{ t: 'link', href: 'mailto:help@example.org', c: [{ t: 'text', v: 'mail' }] }]);
    expect(parseInline('see [Quiz](#quiz)')).toEqual([{ t: 'text', v: 'see ' }, { t: 'doclink', doc: null, anchor: 'quiz', c: [{ t: 'text', v: 'Quiz' }] }]);
    expect(parseInline('[guide](USAGE.md#sound)')).toEqual([{ t: 'doclink', doc: 'usage', anchor: 'sound', c: [{ t: 'text', v: 'guide' }] }]);
    expect(parseInline('[log](../docs/CHANGELOG.md)')).toEqual([{ t: 'doclink', doc: 'changelog', anchor: '', c: [{ t: 'text', v: 'log' }] }]);
    expect(parseInline('[cfg](CONFIG.md#ai)')).toEqual([{ t: 'text', v: 'cfg' }]);
    expect(parseInline('[file](../examples/nginx/plenum.conf)')).toEqual([{ t: 'text', v: 'file' }]);
    expect(parseInline('<https://example.org>')).toEqual([{ t: 'link', href: 'https://example.org', c: [{ t: 'text', v: 'https://example.org' }] }]);
    expect(parseInline('<mailto:a@b.org>')).toEqual([{ t: 'link', href: 'mailto:a@b.org', c: [{ t: 'text', v: 'a@b.org' }] }]);
    expect(parseInline('[a [nested] label](https://x.org)')).toEqual([{ t: 'link', href: 'https://x.org', c: [{ t: 'text', v: 'a [nested] label' }] }]);
    expect(parseInline('[no target] here')).toEqual([{ t: 'text', v: '[no target] here' }]);
    expect(parseInline('[open](https://x.org')).toEqual([{ t: 'text', v: '[open](https://x.org' }]);
  });

  it('omits pictures', () => {
    expect(parseInline('before ![A screenshot](screenshots/a.png) after')).toEqual([{ t: 'text', v: 'before ' }, { t: 'text', v: ' after' }]);
  });

  it('classifies link targets', () => {
    expect(classifyHref('https://a.org/x')).toEqual({ kind: 'web', href: 'https://a.org/x' });
    expect(classifyHref('HTTP://A.ORG')).toEqual({ kind: 'web', href: 'HTTP://A.ORG' });
    expect(classifyHref('#caf%C3%A9')).toEqual({ kind: 'doc', doc: null, anchor: 'café' });
    expect(classifyHref('#bad%E0%A4%A')).toEqual({ kind: 'doc', doc: null, anchor: 'bad%E0%A4%A' });
    expect(classifyHref('./FAQ.md#x')).toEqual({ kind: 'doc', doc: 'faq', anchor: 'x' });
    expect(classifyHref('docs/TUTORIAL.md')).toEqual({ kind: 'doc', doc: 'tutorial', anchor: '' });
    expect(classifyHref('README.md')).toEqual({ kind: 'none' });
    expect(classifyHref('/dashboard')).toEqual({ kind: 'none' });
    expect(classifyHref('ftp://x.org')).toEqual({ kind: 'none' });
  });
});

describe('Markdown cannot inject markup or scripts', () => {
  const evil = [
    '[x](javascript:alert(1))',
    '[x](JAVASCRIPT:alert(1))',
    '[x]( javascript:alert(1))',
    '[x](java\tscript:alert(1))',
    '[x](vbscript:msgbox(1))',
    '[x](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)',
    '[x](//evil.example/a)',
    '[x](https://ok.example/" onclick="alert(1))',
    '[x](https://ok.example/"><script>alert(1)</script>)',
    '[x](https://ok.example/\u0000)',
    '<javascript:alert(1)>',
    '![x](javascript:alert(1))',
  ];
  it('drops dangerous link targets', () => {
    for (const s of evil) {
      const nodes = walk(parseMarkdown(s));
      const links = nodes.filter((n) => n.t === 'link') as Extract<Inline, { t: 'link' }>[];
      for (const l of links) expect(l.href, s).toMatch(/^(https?:\/\/|mailto:)[^\s"'<>`]+$/i);
      expect(nodes.some((n) => n.t === 'link'), s).toBe(false);
    }
  });

  it('skips raw HTML blocks and keeps inline tags as text', () => {
    expect(parseMarkdown('<script>alert(1)</script>\n\nafter')).toEqual([{ t: 'p', c: [{ t: 'text', v: 'after' }] }]);
    expect(parseMarkdown('<p>\n<img src=x onerror=alert(1)>\n</p>')).toEqual([]);
    expect(parseMarkdown('<!-- a comment -->\ntext')).toEqual([]);
    expect(parseMarkdown('a <img src=x onerror=alert(1)> b')).toEqual([{ t: 'p', c: [{ t: 'text', v: 'a <img src=x onerror=alert(1)> b' }] }]);
  });

  let Markdown: Component<any>;
  beforeAll(async () => {
    const g = globalThis as Record<string, unknown>;
    g.document ??= { documentElement: { lang: 'en' } };
    g.localStorage ??= { getItem: () => null, setItem() {}, removeItem() {} };
    Markdown = (await import('../src/components/Markdown.svelte')).default;
  });
  const html = (src: string) => render(Markdown, { props: { blocks: parseMarkdown(src), prefix: 'help-t-', ondoc: () => {} } as never }).body;

  it('renders text escaped, never as HTML', () => {
    const out = html(
      [
        'a <img src=x onerror=alert(1)> b <script>alert(2)</script>',
        '',
        '# <b>Heading</b> "quoted"',
        '',
        '| <i>x</i> | y |',
        '|---|---|',
        '| `<svg onload=alert(3)>` | [z](javascript:alert(4)) |',
        '',
        '```html',
        '<iframe src="https://evil.example"></iframe>',
        '```',
        ...evil,
      ].join('\n'),
    );
    expect(out).not.toMatch(/<(img|script|b|i|svg|iframe)[\s>]/i);
    expect(out).not.toMatch(/href="(javascript|vbscript|data):/i);
    expect(out).not.toMatch(/<[a-z][^<>]*\son\w+=/i);
    expect(out).toContain('&lt;img src=x onerror=alert(1)>');
    expect(out).toContain('&lt;iframe');
    for (const m of out.matchAll(/href="([^"]*)"/g)) expect(m[1]).toMatch(/^(https?:\/\/|mailto:|#help-t-)/);
  });

  it('renders headings with prefixed ids, links and tables', () => {
    const out = html('## Getting started\n\nSee [the quiz](#quiz) and [docs](https://example.org).\n\n| A | B |\n|:-:|--:|\n| 1 | 2 |');
    expect(out).toMatch(/<h4[^>]*id="help-t-getting-started"/);
    expect(out).toContain('href="#help-t-quiz"');
    expect(out).toContain('<a href="https://example.org" target="_blank" rel="noopener noreferrer">');
    expect(out).toContain('<th scope="col" style="text-align: center;">');
    expect(out).toContain('role="region"');
  });
});

describe('block Markdown', () => {
  it('parses headings with GitHub anchors, unique per document', () => {
    const b = parseMarkdown('# Title\n## Q&A and moderation\n## Self-paced surveys (audience pace)\n## Q&A and moderation\n### `code` *em* #\n####### seven');
    expect(b.filter((x) => x.t === 'h').map((x) => (x as { id: string }).id)).toEqual(['title', 'qa-and-moderation', 'self-paced-surveys-audience-pace', 'qa-and-moderation-1', 'code-em']);
    expect(b[b.length - 1]).toEqual({ t: 'p', c: [{ t: 'text', v: '####### seven' }] });
    expect(slugify('Vad är 2 + 2?')).toBe('vad-är-2--2');
    expect(slugify('Break down by…')).toBe('break-down-by');
    expect(parseMarkdown('## ***')[0]).toMatchObject({ t: 'h', id: 'section' });
  });

  it('parses lists, nested lists and ordered starts', () => {
    const b = parseMarkdown('* one\n* two\n  * two a\n  * two b\n\n    more of two b\n* three\n\n3. c\n4. d');
    expect(b).toHaveLength(2);
    const ul = b[0] as Extract<Block, { t: 'list' }>;
    expect(ul.ordered).toBe(false);
    expect(ul.items).toHaveLength(3);
    const nested = ul.items[1][1] as Extract<Block, { t: 'list' }>;
    expect(nested.t).toBe('list');
    expect(nested.items[1]).toEqual([
      { t: 'p', c: [{ t: 'text', v: 'two b' }] },
      { t: 'p', c: [{ t: 'text', v: 'more of two b' }] },
    ]);
    expect(b[1]).toMatchObject({ t: 'list', ordered: true, start: 3 });
    // A lazy continuation line, and a list right after a paragraph.
    expect(parseMarkdown('- item\ncontinued\n\npara\n- next')).toEqual([
      { t: 'list', ordered: false, start: 1, items: [[{ t: 'p', c: [{ t: 'text', v: 'item continued' }] }]] },
      { t: 'p', c: [{ t: 'text', v: 'para' }] },
      { t: 'list', ordered: false, start: 1, items: [[{ t: 'p', c: [{ t: 'text', v: 'next' }] }]] },
    ]);
    // Different markers end a list; an empty item is allowed.
    expect(parseMarkdown('1. a\n- b\n-').map((x) => x.t)).toEqual(['list', 'list']);
  });

  it('parses code fences (Mermaid is skipped), quotes, rules and tables', () => {
    const b = parseMarkdown('```yaml\nkey: 1\n  # not a heading\n```\n\n~~~\nplain\n~~~\n\n```mermaid\nflowchart LR\n```\n\n> quoted *text*\n> more\n\n---\n\n| a | b \\| c | `x|y` |\n|:--|--:|---|\n| 1 |\n');
    expect(b[0]).toEqual({ t: 'code', lang: 'yaml', v: 'key: 1\n  # not a heading' });
    expect(b[1]).toEqual({ t: 'code', lang: '', v: 'plain' });
    expect(b[2]).toEqual({ t: 'quote', c: [{ t: 'p', c: [{ t: 'text', v: 'quoted ' }, { t: 'em', c: [{ t: 'text', v: 'text' }] }, { t: 'text', v: ' more' }] }] });
    expect(b[3]).toEqual({ t: 'hr' });
    const tb = b[4] as Extract<Block, { t: 'table' }>;
    expect(tb.align).toEqual(['left', 'right', null]);
    expect(tb.head.map(inlineText)).toEqual(['a', 'b | c', 'x|y']);
    expect(tb.rows[0].map(inlineText)).toEqual(['1', '', '']);
    // An indented fence inside a list item.
    const li = parseMarkdown('* text\n\n  ```bash\n  make\n  ```') as Extract<Block, { t: 'list' }>[];
    expect(li[0].items[0][1]).toEqual({ t: 'code', lang: 'bash', v: 'make' });
  });

  it('extracts the contents and plain text', () => {
    const b = parseMarkdown('# T\n## A\n### A1\n#### deep\n## B\n\n* x\n\n> q\n\n```\nc\n```\n\n| h |\n|---|\n| r |');
    expect(tableOfContents(b)).toEqual([
      { level: 2, id: 'a', text: 'A' },
      { level: 3, id: 'a1', text: 'A1' },
      { level: 2, id: 'b', text: 'B' },
    ]);
    expect(tableOfContents(b, 2, 2).map((e) => e.id)).toEqual(['a', 'b']);
    expect(blockText(b)).toBe('T\nA\nA1\ndeep\nB\nx\nq\nc\nh\nr');
    expect(blockText([{ t: 'hr' }])).toBe('');
  });

  it('stops at a safe depth for deeply nested input', () => {
    const deep = '>'.repeat(50) + ' x';
    expect(() => parseMarkdown(deep)).not.toThrow();
    expect(() => parseMarkdown('*'.repeat(10) + '[' .repeat(30) + 'x')).not.toThrow();
    expect(() => parseInline('['.repeat(20) + 'a' + '](https://a.org)'.repeat(20))).not.toThrow();
    const list = Array.from({ length: 20 }, (_, i) => ' '.repeat(i * 2) + '- x').join('\n');
    expect(() => parseMarkdown(list)).not.toThrow();
  });
});

describe('the documentation shown in the help', () => {
  const files: Record<DocId, string> = { usage: 'USAGE.md', changelog: 'CHANGELOG.md', faq: 'FAQ.md', tutorial: 'TUTORIAL.md' };
  const parsed = Object.fromEntries(Object.entries(files).map(([k, f]) => [k, parseMarkdown(read(f))])) as Record<DocId, Block[]>;
  const ids = (b: Block[]) => new Set(walk(b).filter((n) => n.t === 'h').map((n) => (n as { id: string }).id));

  it('parses every document', () => {
    expect(tableOfContents(parsed.usage).length).toBeGreaterThan(50);
    expect(tableOfContents(parsed.changelog).length).toBeGreaterThan(3);
    expect(ids(parsed.usage)).toContain('exam-mode-participant-sign-in');
    expect(ids(parsed.usage)).toContain('self-paced-surveys-audience-pace');
    expect(ids(parsed.usage)).toContain('qa-and-moderation');
  });

  it('has working links between the help documents', () => {
    const broken: string[] = [];
    for (const [doc, blocks] of Object.entries(parsed) as [DocId, Block[]][]) {
      for (const n of walk(blocks)) {
        if (n.t !== 'doclink') continue;
        const target = n.doc ?? doc;
        if (n.anchor && !ids(parsed[target]).has(n.anchor)) broken.push(`${doc} → ${target}#${n.anchor}`);
      }
    }
    expect(broken).toEqual([]);
  });

  it('has working links from the translated FAQ and tutorial', () => {
    const broken: string[] = [];
    for (const l of ['sv', 'nb', 'da', 'fi']) {
      const own: Partial<Record<DocId, Block[]>> = {
        faq: parseMarkdown(read(`faq/FAQ.${l}.md`)),
        tutorial: parseMarkdown(read(`tutorial/TUTORIAL.${l}.md`)),
      };
      for (const [doc, blocks] of Object.entries(own) as [DocId, Block[]][]) {
        let links = 0;
        for (const n of walk(blocks)) {
          if (n.t !== 'doclink') continue;
          links++;
          const target = n.doc ?? doc;
          if (n.anchor && !ids(own[target] ?? parsed[target]).has(n.anchor)) broken.push(`${l} ${doc} → ${target}#${n.anchor}`);
        }
        expect(links, `${l} ${doc}`).toBeGreaterThan(0);
      }
    }
    expect(broken).toEqual([]);
  });
});
