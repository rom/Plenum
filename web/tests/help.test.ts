import { describe, expect, it } from 'vitest';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { ENGLISH_ONLY, HELP_TABS, isHelpKey, isHelpTab, normalize, parseFaq, searchFaq, tabFromKey } from '../src/lib/help';
import { appShortcutHelp, shortcutHelp } from '../src/lib/keys';
import { parseMarkdown, tableOfContents } from '../src/lib/markdown';
import { LANGUAGE_CHUNK } from '../src/lib/swpolicy';
import { supported } from '../src/lib/i18n';
import en from '../src/i18n/en.json';

const docs = join(__dirname, '../../docs');
const faqFile = (l: string) => join(docs, l === 'en' ? 'FAQ.md' : `faq/FAQ.${l}.md`);
const tutorialFile = (l: string) => join(docs, l === 'en' ? 'TUTORIAL.md' : `tutorial/TUTORIAL.${l}.md`);

describe('the ? key', () => {
  it('opens the help with or without Shift', () => {
    expect(isHelpKey({ key: '?' })).toBe(true);
    expect(isHelpKey({ key: '?', shiftKey: true, target: { tagName: 'BODY' } })).toBe(true);
    expect(isHelpKey({ key: '?', target: { tagName: 'BUTTON' } })).toBe(true);
    expect(isHelpKey({ key: '?', target: { tagName: 'INPUT', type: 'checkbox' } })).toBe(true);
  });
  it('does not fire while typing or with other modifiers', () => {
    for (const target of [{ tagName: 'INPUT' }, { tagName: 'input', type: 'search' }, { tagName: 'TEXTAREA' }, { tagName: 'SELECT' }, { tagName: 'DIV', isContentEditable: true }])
      expect(isHelpKey({ key: '?', target }), JSON.stringify(target)).toBe(false);
    expect(isHelpKey({ key: '?', ctrlKey: true })).toBe(false);
    expect(isHelpKey({ key: '?', metaKey: true })).toBe(false);
    expect(isHelpKey({ key: '?', altKey: true })).toBe(false);
    expect(isHelpKey({ key: '?', defaultPrevented: true })).toBe(false);
    expect(isHelpKey({ key: '?', isComposing: true })).toBe(false);
    for (const key of ['/', 'h', 'F1', 'Escape']) expect(isHelpKey({ key })).toBe(false);
  });
});

describe('help tabs', () => {
  it('moves between tabs with the arrow keys, Home and End', () => {
    expect(HELP_TABS[0]).toBe('shortcuts');
    expect(tabFromKey('shortcuts', 'ArrowRight')).toBe('tutorial');
    expect(tabFromKey('shortcuts', 'ArrowDown')).toBe('tutorial');
    expect(tabFromKey('shortcuts', 'ArrowLeft')).toBe('changelog');
    expect(tabFromKey('faq', 'ArrowUp')).toBe('usage');
    expect(tabFromKey('changelog', 'ArrowRight')).toBe('shortcuts');
    expect(tabFromKey('faq', 'Home')).toBe('shortcuts');
    expect(tabFromKey('faq', 'End')).toBe('changelog');
    expect(tabFromKey('faq', 'Enter')).toBeNull();
    expect(isHelpTab('faq')).toBe(true);
    expect(isHelpTab('admin')).toBe(false);
    expect(isHelpTab(3)).toBe(false);
    expect(ENGLISH_ONLY).toEqual(['usage', 'changelog']);
  });
  it('labels every tab and shortcut in English', () => {
    for (const tab of HELP_TABS) expect(en).toHaveProperty(['help.tab.' + tab]);
    for (const [, k] of [...shortcutHelp, ...appShortcutHelp]) expect(en, k).toHaveProperty([k]);
    expect(appShortcutHelp[0]).toEqual(['?', 'shortcut.openHelp']);
    // One list of the console's shortcuts, in keys.ts only.
    expect(shortcutHelp.some(([k]) => k === '?')).toBe(true);
  });
  it("loads documents in chunks the participants' offline copy does not precache", () => {
    for (const f of ['FAQ.sv-a1B2c3.js', 'FAQ-a1B2c3.js', 'TUTORIAL.fi-x_Y.js', 'USAGE-abc.js', 'CHANGELOG-abc.js', 'HelpDialog-abc.js']) expect(LANGUAGE_CHUNK.test(f), f).toBe(false);
    expect(LANGUAGE_CHUNK.test('sv-abc.js')).toBe(true);
  });
});

const sample = `# Questions

Intro text with a [link](USAGE.md#quiz).

## First category
<!-- category: first -->

### How do I start?
<!-- id: start -->

Open the **dashboard** and choose *New*.

### Can I use ### in code?
<!-- id: code -->

\`\`\`
### not a question
<!-- id: nope -->
\`\`\`

## Second category
<!-- category: second -->

### Où est la fête?
<!-- id: party -->

Over there, with æbleskiver and smørrebrød.

## Not a category

### Not a question either
`;

describe('FAQ', () => {
  const faq = parseFaq(sample);

  it('reads categories, entries and the introduction', () => {
    expect(faq.title).toBe('Questions');
    expect(faq.categories).toEqual([
      { id: 'first', title: 'First category' },
      { id: 'second', title: 'Second category' },
    ]);
    expect(faq.entries.map((e) => [e.category, e.id, e.q])).toEqual([
      ['first', 'start', 'How do I start?'],
      ['first', 'code', 'Can I use ### in code?'],
      ['second', 'party', 'Où est la fête?'],
    ]);
    expect(faq.intro).toEqual(parseMarkdown('Intro text with a [link](USAGE.md#quiz).'));
    expect(faq.entries[1].a).toEqual([{ t: 'code', lang: '', v: '### not a question\n<!-- id: nope -->' }]);
    // A heading without a marker stays in the last answer.
    expect(faq.entries[2].an).toContain('not a category');
    expect(parseFaq('\r\n').entries).toEqual([]);
  });

  it('normalises case, accents and Nordic letters', () => {
    expect(normalize('  Où   ÉTÉ  ')).toBe('ou ete');
    expect(normalize('Æbleskiver på Smørrebrød')).toBe('aebleskiver pa smorrebrod');
    expect(normalize('Fråga Straße')).toBe('fraga strasse');
  });

  it('filters by text and by category, question matches first', () => {
    expect(searchFaq(faq.entries, '').map((e) => e.id)).toEqual(['start', 'code', 'party']);
    expect(searchFaq(faq.entries, '   ', 'second').map((e) => e.id)).toEqual(['party']);
    expect(searchFaq(faq.entries, 'DASHBOARD').map((e) => e.id)).toEqual(['start']);
    expect(searchFaq(faq.entries, 'smorrebrod').map((e) => e.id)).toEqual(['party']);
    expect(searchFaq(faq.entries, 'fete').map((e) => e.id)).toEqual(['party']);
    expect(searchFaq(faq.entries, 'open new').map((e) => e.id)).toEqual(['start']);
    expect(searchFaq(faq.entries, 'open party')).toEqual([]);
    expect(searchFaq(faq.entries, 'dashboard', 'second')).toEqual([]);
    // A match in the question ranks before a match in the answer.
    const two = parseFaq('## C\n<!-- category: c -->\n### Alpha\n<!-- id: a -->\nThe beta answer.\n### Beta\n<!-- id: b -->\nText.\n');
    expect(searchFaq(two.entries, 'beta').map((e) => e.id)).toEqual(['b', 'a']);
  });
});

describe('the FAQ files', () => {
  const faqs = Object.fromEntries(supported.map((l) => [l, parseFaq(readFileSync(faqFile(l), 'utf8'))]));

  it('have at least 200 questions in every language', () => {
    for (const l of supported) expect(faqs[l].entries.length, l).toBeGreaterThanOrEqual(200);
  });

  it('have the same ids and categories, in the same order, in every language', () => {
    const shape = (l: string) => faqs[l].entries.map((e) => `${e.category}/${e.id}`);
    for (const l of supported) {
      expect(faqs[l].categories.map((c) => c.id), l).toEqual(faqs.en.categories.map((c) => c.id));
      expect(shape(l), l).toEqual(shape('en'));
    }
  });

  it('have unique ids, titles and an answer for every question', () => {
    for (const l of supported) {
      const f = faqs[l];
      expect(f.title, l).not.toBe('');
      expect(new Set(f.entries.map((e) => e.id)).size, l).toBe(f.entries.length);
      expect(new Set(f.categories.map((c) => c.id)).size, l).toBe(f.categories.length);
      expect(f.categories.length, l).toBeGreaterThanOrEqual(15);
      for (const c of f.categories) expect(c.title.trim(), `${l} ${c.id}`).not.toBe('');
      for (const e of f.entries) {
        expect(e.q.trim(), `${l} ${e.id}`).not.toBe('');
        expect(e.an.length, `${l} ${e.id} answer`).toBeGreaterThan(20);
        expect(e.q, `${l} ${e.id}`).toMatch(/[?？]$|\?$/);
      }
      for (const c of f.categories) expect(f.entries.some((e) => e.category === c.id), `${l} ${c.id} empty`).toBe(true);
    }
  });

  it('are found by a search in the reader\'s language', () => {
    expect(searchFaq(faqs.en.entries, 'password').length).toBeGreaterThan(2);
    expect(searchFaq(faqs.sv.entries, 'lösenord').length).toBeGreaterThan(2);
    expect(searchFaq(faqs.fi.entries, 'salasana').length).toBeGreaterThan(2);
    expect(searchFaq(faqs.en.entries, 'zzqxj')).toEqual([]);
  });
});

describe('the tutorial', () => {
  it('exists in every language with the same steps', () => {
    const steps = (l: string) => {
      const b = parseMarkdown(readFileSync(tutorialFile(l), 'utf8'));
      expect(b[0], l).toMatchObject({ t: 'h', level: 1 });
      return tableOfContents(b, 2, 2).length;
    };
    for (const l of supported) expect(existsSync(tutorialFile(l)), l).toBe(true);
    const n = steps('en');
    expect(n).toBeGreaterThanOrEqual(8);
    for (const l of supported) expect(steps(l), l).toBe(n);
  });
});
