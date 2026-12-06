// In-app help (pure): the tabs, the "?" key, and the FAQ's structure and search.
import { isTyping, type KeyLike } from './keys';
import { blockText, parseMarkdown, type Block } from './markdown';

export const HELP_TABS = ['shortcuts', 'tutorial', 'usage', 'faq', 'changelog'] as const;
export type HelpTab = (typeof HELP_TABS)[number];
export type HelpContext = 'app' | 'console';

export function isHelpTab(v: unknown): v is HelpTab {
  return typeof v === 'string' && (HELP_TABS as readonly string[]).includes(v);
}

/** Documents that exist only in English (the help then says so). */
export const ENGLISH_ONLY: readonly HelpTab[] = ['usage', 'changelog'];

/**
 * True when a key press should open the help: "?" without Ctrl, Cmd or
 * Alt, and not while typing in a field, a list box or editable text.
 */
export function isHelpKey(e: KeyLike & { defaultPrevented?: boolean; isComposing?: boolean }): boolean {
  if (e.key !== '?' || e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented || e.isComposing) return false;
  return !isTyping(e.target);
}

/** The next tab for the arrow keys, Home and End in the tab list (wraps). */
export function tabFromKey(current: HelpTab, key: string): HelpTab | null {
  const i = HELP_TABS.indexOf(current);
  const n = HELP_TABS.length;
  switch (key) {
    case 'ArrowRight':
    case 'ArrowDown':
      return HELP_TABS[(i + 1) % n];
    case 'ArrowLeft':
    case 'ArrowUp':
      return HELP_TABS[(i - 1 + n) % n];
    case 'Home':
      return HELP_TABS[0];
    case 'End':
      return HELP_TABS[n - 1];
  }
  return null;
}

// ---------- FAQ ----------

export interface FaqCategory {
  id: string;
  title: string;
}

export interface FaqEntry {
  id: string;
  category: string;
  q: string;
  a: Block[];
  /** Normalised question and answer text for searching. */
  qn: string;
  an: string;
}

export interface Faq {
  title: string;
  intro: Block[];
  categories: FaqCategory[];
  entries: FaqEntry[];
}

const CAT = /^<!--\s*category:\s*([a-z0-9-]+)\s*-->\s*$/;
const QID = /^<!--\s*id:\s*([a-z0-9-]+)\s*-->\s*$/;

/** Lower case without accents, so "Fråga" and "fraga" match (æ → ae, ø → o). */
export function normalize(s: string): string {
  return s
    .toLowerCase()
    .replace(/æ/g, 'ae')
    .replace(/ø/g, 'o')
    .replace(/ß/g, 'ss')
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .replace(/\s+/g, ' ')
    .trim();
}

/**
 * Reads the FAQ format: "## Category" followed by "<!-- category: id -->",
 * then for each entry "### Question" followed by "<!-- id: id -->" and the
 * answer in Markdown, up to the next question or category. The ids are the
 * same in every language.
 */
export function parseFaq(src: string): Faq {
  const lines = src.replace(/\r\n?/g, '\n').split('\n');
  const faq: Faq = { title: '', intro: [], categories: [], entries: [] };
  const intro: string[] = [];
  let cat: FaqCategory | null = null;
  let cur: { id: string; category: string; q: string; body: string[] } | null = null;
  const finish = () => {
    if (!cur) return;
    const a = parseMarkdown(cur.body.join('\n'));
    faq.entries.push({ id: cur.id, category: cur.category, q: cur.q, a, qn: normalize(cur.q), an: normalize(blockText(a)) });
    cur = null;
  };
  const nextMarker = (i: number, re: RegExp): string | null => {
    for (let j = i + 1; j < lines.length; j++) {
      if (!lines[j].trim()) continue;
      const m = re.exec(lines[j].trim());
      return m ? m[1] : null;
    }
    return null;
  };
  let fence = false;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (/^\s*(```|~~~)/.test(line)) fence = !fence;
    if (!fence) {
      if (!faq.title && /^# /.test(line)) {
        faq.title = line.slice(2).trim();
        continue;
      }
      if (/^## /.test(line)) {
        const id = nextMarker(i, CAT);
        if (id) {
          finish();
          cat = { id, title: line.slice(3).trim() };
          faq.categories.push(cat);
          continue;
        }
      }
      if (/^### /.test(line) && cat) {
        const id = nextMarker(i, QID);
        if (id) {
          finish();
          cur = { id, category: cat.id, q: line.slice(4).trim(), body: [] };
          continue;
        }
      }
      if (CAT.test(line.trim()) || QID.test(line.trim())) continue;
    }
    if (cur) cur.body.push(line);
    else if (!cat) intro.push(line);
  }
  finish();
  faq.intro = parseMarkdown(intro.join('\n'));
  return faq;
}

/**
 * Filters the FAQ: every word of the query must occur in the question or
 * the answer (accents and case ignored), within the category ('' for all).
 * Entries whose question matches come first; otherwise the order is kept.
 */
export function searchFaq(entries: readonly FaqEntry[], query: string, category = ''): FaqEntry[] {
  const words = normalize(query).split(' ').filter(Boolean);
  const inCat = category ? entries.filter((e) => e.category === category) : [...entries];
  if (!words.length) return inCat;
  const inQ: FaqEntry[] = [];
  const inA: FaqEntry[] = [];
  for (const e of inCat) {
    if (!words.every((w) => e.qn.includes(w) || e.an.includes(w))) continue;
    (words.some((w) => e.qn.includes(w)) ? inQ : inA).push(e);
  }
  return [...inQ, ...inA];
}
