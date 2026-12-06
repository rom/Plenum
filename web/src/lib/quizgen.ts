// The quiz generator (client side): the plain text quiz format (the same
// parser as internal/quizgen/text.go, for instant per-line feedback while
// typing; the server parses again and decides), the requests of the
// wizard and small helpers for editing the preview. Generated questions
// are untrusted: they are shown as plain text and the server validates
// them again when the quiz is built.
import type { AIMeta } from './ai';
import type { Slide, SlideType, TeamSettings } from './types';

export const MAX_QUESTIONS = 50;
export const MAX_TEXT_BYTES = 64 << 10;
export const MAX_TOPICS = 10;
export const MAX_TITLE = 300;
export const MAX_LABEL = 200;
export const MAX_ACCEPTED = 20;
export const MAX_ORDER_ITEMS = 10;
export const MAX_CHOICE_OPTIONS = 8;
export const MIN_TIME_LIMIT = 5;
export const MAX_TIME_LIMIT = 300;
export const MIN_POINTS = 10;
export const MAX_POINTS = 10000;
export const MAX_ISSUES = 200;

/** Quiz kinds the generator offers when picking from the bank (model.QuizKinds). */
export const bankKinds = ['choice', 'true_false', 'type_answer', 'order', 'number', 'match', 'categorize', 'graded', 'pin'] as const;
/** Kinds chosen by default: the ones that need nothing but text and score themselves. */
export const defaultKinds = ['choice', 'true_false', 'type_answer', 'order', 'number', 'match', 'categorize'];

export type Source = 'bank' | 'text' | 'ai';
export type TextFormat = 'text' | 'csv';

export interface Origin {
  kind: 'catalogue' | 'bank' | 'text' | 'ai';
  item?: string;
  version?: number;
  index?: number;
  bank?: string;
  topic?: string;
  difficulty?: number;
  line?: number;
}

export interface GenQuestion {
  key: string;
  slide: Slide;
  origin: Origin;
}

export interface Issue {
  line?: number;
  code?: string;
  n?: number;
  message?: string;
}

export interface Preview {
  questions: GenQuestion[];
  available: number;
  issues: Issue[];
  /** The AI source: suggestions the server's checks left out, and where the result came from. */
  dropped?: number;
  ai?: AIMeta;
}

export interface Topic {
  name: string;
  count: number;
}

export interface BankSpec {
  topics: string[];
  tags: string[];
  language: string;
  min_difficulty: number;
  max_difficulty: number;
  count: number;
  kinds: string[];
  shuffle: boolean;
  exclude?: string[];
}

export interface GenOptions {
  time_limit: number;
  points: number;
  leaderboard_every: number;
  teams: number;
  title_slide: boolean;
  podium: boolean;
}

export const defaultOptions = (): GenOptions => ({ time_limit: 20, points: 1000, leaderboard_every: 5, teams: 0, title_slide: true, podium: true });

// ---- the plain text format ----

/** The answer key of internal/textutil.AnswerKey: case, accents and punctuation do not matter. */
const letterFold: Record<string, string> = { ø: 'o', æ: 'ae', œ: 'oe', ß: 'ss', đ: 'd', ð: 'd', ł: 'l', þ: 'th', ı: 'i' };
export function answerKey(s: string): string {
  let out = '';
  for (const ch of s.normalize('NFD')) {
    if (/\p{Mn}/u.test(ch)) continue;
    const r = ch.toLowerCase();
    if (letterFold[r]) out += letterFold[r];
    else if (/[\p{L}\p{N}]/u.test(r)) out += r;
    else if (/\s/u.test(r) || r === '-' || r === '_' || r === '/') out += ' ';
  }
  return out.split(/\s+/).filter(Boolean).join(' ');
}

const runes = (s: string) => [...s].length;
const questionPrefix = /^[qfsk]\s*:\s*/i;
const orderPrefix = /^(\d{1,2})[.)](\s+|$)/;
const trueWords = new Set(['true', 'sant', 'sandt', 'tosi']);
const falseWords = new Set(['false', 'falskt', 'falsk', 'usant', 'epatosi']);
// Invisible and bidi control characters (internal/textutil removes them).
const invisible = /[\u0000-\u0008\u000b-\u001f\u007f-\u009f­​-‏‪-‮⁠-⁤⁦-⁯﻿]/g;

export interface ParsedQuestion {
  line: number;
  slide: Slide;
}

interface Draft {
  line: number;
  title: string;
  options: { id: string; label: string }[];
  correct: string[];
  accepted: string[];
  order: string[];
  explain: string;
  bad: boolean;
}

const letter = (i: number) => (i < 26 ? String.fromCharCode(97 + i) : 'o' + i);

function hasPipe(s: string): boolean {
  return s.replaceAll('\\|', '').includes('|');
}

function splitPipe(s: string): string[] {
  const out: string[] = [];
  let cur = '';
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '\\' && s[i + 1] === '|') {
      cur += '|';
      i++;
    } else if (s[i] === '|') {
      out.push(cur.trim());
      cur = '';
    } else cur += s[i];
  }
  out.push(cur.trim());
  return out;
}

/** The problem of a finished question, or the quiz slide it makes. */
function build(d: Draft): { slide?: Slide; code?: string; n?: number } {
  const slide: Slide = { id: '', type: 'quiz' as SlideType, title: d.title };
  if (d.explain) slide.explanation = d.explain;
  if (runes(d.title) > MAX_TITLE) return { code: 'titleTooLong', n: MAX_TITLE };
  const used = [d.options.length > 0, d.accepted.length > 0, d.order.length > 0].filter(Boolean).length;
  if (used === 0) return { code: 'noAnswers' };
  if (used > 1) return { code: 'mixed' };
  const seen = new Set<string>();
  for (const l of [...d.accepted, ...d.order, ...d.options.map((o) => o.label)]) {
    if (runes(l) > MAX_LABEL) return { code: 'optionTooLong', n: MAX_LABEL };
    const k = answerKey(l);
    if (seen.has(k)) return { code: 'duplicateOption' };
    seen.add(k);
  }
  if (d.accepted.length) {
    if (d.accepted.length > MAX_ACCEPTED) return { code: 'tooManyAccepted', n: MAX_ACCEPTED };
    return { slide: { ...slide, quiz_kind: 'type_answer', accepted: d.accepted } };
  }
  if (d.order.length) {
    if (d.order.length < 2) return { code: 'tooFewItems', n: 2 };
    if (d.order.length > MAX_ORDER_ITEMS) return { code: 'tooManyItems', n: MAX_ORDER_ITEMS };
    return { slide: { ...slide, quiz_kind: 'order', options: d.order.map((label, i) => ({ id: letter(i), label })) } };
  }
  if (d.options.length < 2) return { code: 'tooFewOptions', n: 2 };
  if (d.options.length > MAX_CHOICE_OPTIONS) return { code: 'tooManyOptions', n: MAX_CHOICE_OPTIONS };
  if (!d.correct.length) return { code: 'noCorrect' };
  if (d.options.length === 2 && d.correct.length === 1) {
    const ids = d.options.map((o) => (trueWords.has(answerKey(o.label)) ? 'true' : falseWords.has(answerKey(o.label)) ? 'false' : ''));
    if (ids[0] && ids[1] && ids[0] !== ids[1]) {
      const right = ids[d.options.findIndex((o) => o.id === d.correct[0])];
      return { slide: { ...slide, quiz_kind: 'true_false', correct: [right] } };
    }
  }
  return { slide: { ...slide, options: d.options, correct: d.correct } };
}

/**
 * Parses the plain text quiz format (see the dialog's example and
 * internal/quizgen/text.go). Questions with a problem are skipped and
 * reported with their line; the others are returned as quiz slides.
 */
export function parseQuizText(text: string): { questions: ParsedQuestion[]; issues: Issue[] } {
  const questions: ParsedQuestion[] = [];
  const issues: Issue[] = [];
  let cur: Draft | null = null;
  let full = false;
  const issue = (line: number, code: string, n = 0) => {
    if (issues.length < MAX_ISSUES) issues.push(n ? { line, code, n } : { line, code });
  };
  const finish = () => {
    const d = cur;
    cur = null;
    if (!d || d.bad) return;
    const r = build(d);
    if (!r.slide) {
      issue(d.line, r.code!, r.n ?? 0);
      return;
    }
    if (questions.length >= MAX_QUESTIONS) {
      if (!full) issue(d.line, 'tooMany', MAX_QUESTIONS);
      full = true;
      return;
    }
    questions.push({ line: d.line, slide: r.slide });
  };
  const draft = (line: number, title: string): Draft => ({ line, title, options: [], correct: [], accepted: [], order: [], explain: '', bad: false });
  const pipe = (n: number, line: string) => {
    const parts = splitPipe(line);
    if (parts.some((p) => p === '')) {
      issue(n, 'emptyField');
      return;
    }
    const d = draft(n, parts[0]);
    if (parts.length === 2) d.accepted = [parts[1]];
    else {
      d.options = parts.slice(1).map((label, i) => ({ id: letter(i), label }));
      d.correct = [d.options[0].id];
    }
    cur = d;
    finish();
  };
  const lines = text.replaceAll('\r\n', '\n').split('\n');
  lines.forEach((raw, i) => {
    const n = i + 1;
    const line = raw.replace(invisible, '').replace(/\s+/g, ' ').trim();
    if (line === '') return finish();
    if (line.startsWith('#')) return;
    if (questionPrefix.test(line)) {
      finish();
      cur = draft(n, line.replace(questionPrefix, ''));
      if (!cur.title) {
        issue(n, 'emptyQuestion');
        cur.bad = true;
      }
      return;
    }
    if (hasPipe(line) && (cur === null || (!'*+-=>'.includes(line[0]) && !orderPrefix.test(line)))) {
      finish();
      pipe(n, line);
      return;
    }
    if (cur === null) return issue(n, 'noQuestion');
    const d: Draft = cur;
    const rest = line.slice(1).trim();
    if ('*+-'.includes(line[0])) {
      if (!rest) {
        issue(n, 'emptyField');
        d.bad = true;
        return;
      }
      const o = { id: letter(d.options.length), label: rest };
      d.options.push(o);
      if (line[0] !== '-') d.correct.push(o.id);
      return;
    }
    if (line[0] === '=') {
      if (!rest) {
        issue(n, 'emptyField');
        d.bad = true;
        return;
      }
      d.accepted.push(rest);
      return;
    }
    if (line[0] === '>') {
      d.explain = (d.explain + ' ' + rest).trim();
      return;
    }
    const m = orderPrefix.exec(line);
    if (m) {
      const item = line.slice(m[0].length).trim();
      if (!item) {
        issue(n, 'emptyField');
        d.bad = true;
        return;
      }
      d.order.push(item);
      return;
    }
    issue(n, 'unknownLine');
    d.bad = true;
  });
  finish();
  return { questions, issues };
}

type Tr = (key: string, params?: Record<string, string | number>) => string;

/** The message of an issue: "Line 4: …" (codes are translated, other messages shown as sent). */
export function issueText(i: Issue, tr: Tr): string {
  const msg = i.code ? tr('quizgen.issue.' + i.code, { n: i.n ?? 0 }) + (i.code === 'notQuiz' && i.message ? ' (' + i.message + ')' : '') : (i.message ?? '');
  return i.line ? tr('quizgen.line', { line: i.line, message: msg }) : msg;
}

/** The example shown in the dialog for a format. */
export function example(format: TextFormat, tr: Tr): string {
  return tr(format === 'csv' ? 'quizgen.exampleCsv' : 'quizgen.exampleText');
}

// ---- requests ----

/** Keys and titles of the questions in the preview, so a swap picks another one. */
export function excludeList(qs: GenQuestion[], also: GenQuestion[] = []): string[] {
  const out = new Set<string>();
  for (const q of [...qs, ...also]) {
    out.add(q.key);
    if (q.slide.title) out.add(q.slide.title.slice(0, MAX_TITLE));
  }
  return [...out].slice(0, 200);
}

const clampInt = (v: unknown, lo: number, hi: number, def: number) => {
  const n = Math.round(Number(v));
  return Number.isFinite(n) ? Math.min(hi, Math.max(lo, n)) : def;
};

/** The bank request, clamped to what the server accepts. */
export function bankRequest(sp: BankSpec): BankSpec & { source: 'bank' } {
  let lo = clampInt(sp.min_difficulty, 1, 5, 1);
  let hi = clampInt(sp.max_difficulty, 1, 5, 5);
  if (lo > hi) [lo, hi] = [hi, lo];
  const out: BankSpec & { source: 'bank' } = {
    source: 'bank',
    language: sp.language,
    topics: sp.topics.slice(0, MAX_TOPICS),
    tags: sp.tags.map((x) => x.trim()).filter(Boolean).slice(0, 5),
    min_difficulty: lo,
    max_difficulty: hi,
    count: clampInt(sp.count, 1, MAX_QUESTIONS, 10),
    kinds: sp.kinds,
    shuffle: sp.shuffle,
  };
  if (sp.exclude?.length) out.exclude = sp.exclude;
  return out;
}

/** The kinds the AI source drafts, and the longest topic it takes. */
export const aiKinds = ['choice', 'true_false', 'type_answer', 'order'] as const;
export const MAX_AI_TOPIC = 200;

export interface AISpec {
  topic: string;
  text: string;
  language: string;
  count: number;
  kinds: string[];
  /** 0 is mixed, else 1 (very easy) to 5 (very hard). */
  difficulty: number;
}

/** The AI source's request, with the values clamped as the server expects. */
export function aiRequest(sp: AISpec): AISpec & { source: 'ai' } {
  return {
    source: 'ai',
    language: sp.language,
    topic: sp.topic.trim().slice(0, MAX_AI_TOPIC),
    text: sp.text.trim(),
    count: clampInt(sp.count, 1, MAX_QUESTIONS, 10),
    kinds: sp.kinds.filter((k) => (aiKinds as readonly string[]).includes(k)),
    difficulty: clampInt(sp.difficulty, 0, 5, 0),
  };
}

/**
 * Why the AI source cannot be used ('' when it can): AI is off on the
 * server, or the presentation has opted out. The server checks again.
 */
export function aiBlocked(enabled: boolean, optedOut: boolean): string {
  if (!enabled) return 'quizgen.ai.off';
  return optedOut ? 'quizgen.ai.optedOut' : '';
}

/** The i18n key that explains an AI result that could not be used. */
export function aiReasonKey(m: AIMeta | undefined): string {
  return 'quizgen.ai.reason.' + (m?.reason || 'unavailable');
}

/** The common options as sent: an empty or invalid number means "keep each question's own". */
export function cleanOptions(o: GenOptions): GenOptions {
  const opt = (v: number, lo: number, hi: number) => (Number.isFinite(v) && v >= lo && v <= hi ? Math.round(v) : 0);
  return {
    time_limit: opt(o.time_limit, MIN_TIME_LIMIT, MAX_TIME_LIMIT),
    points: opt(o.points, MIN_POINTS, MAX_POINTS),
    leaderboard_every: opt(o.leaderboard_every, 1, MAX_QUESTIONS),
    teams: opt(o.teams, 2, 12),
    title_slide: !!o.title_slide,
    podium: !!o.podium,
  };
}

/** The slides a quiz will have (questions, leaderboards, start and podium), for the summary. */
export function slideCount(questions: number, o: GenOptions): number {
  const c = cleanOptions(o);
  const boards = c.leaderboard_every > 0 && questions > 0 ? Math.floor((questions - 1) / c.leaderboard_every) : 0;
  return questions + boards + (c.title_slide ? 1 : 0) + (c.podium ? 1 : 0);
}

// ---- editing the preview ----

export function kindOf(s: Slide): string {
  return s.quiz_kind || 'choice';
}

/** Moves the question at i by delta places (no-op at the ends). */
export function move<T>(list: T[], i: number, delta: number): T[] {
  const j = i + delta;
  if (i < 0 || i >= list.length || j < 0 || j >= list.length) return list;
  const out = list.slice();
  [out[i], out[j]] = [out[j], out[i]];
  return out;
}

/** Problems of an edited question that the server would refuse, as i18n keys. */
export function questionProblems(s: Slide): string[] {
  const out: string[] = [];
  if (!s.title?.trim()) out.push('quizgen.problem.title');
  const k = kindOf(s);
  if (k === 'choice' || k === 'order') {
    const labels = (s.options ?? []).map((o) => o.label.trim());
    if (labels.some((l) => !l)) out.push('quizgen.problem.emptyOption');
    if (new Set(labels.map(answerKey)).size !== labels.length) out.push('quizgen.problem.duplicate');
    if (k === 'choice' && !(s.correct ?? []).some((c) => (s.options ?? []).some((o) => o.id === c))) out.push('quizgen.problem.correct');
  }
  if (k === 'type_answer' && !(s.accepted ?? []).some((a) => a.trim())) out.push('quizgen.problem.accepted');
  return out;
}

/** Turns the choice question's correct answer on or off (at least one stays correct on the server's terms). */
export function toggleCorrect(s: Slide, id: string, on: boolean): Slide {
  const cur = new Set(s.correct ?? []);
  if (on) cur.add(id);
  else cur.delete(id);
  return { ...s, correct: (s.options ?? []).map((o) => o.id).filter((x) => cur.has(x)) };
}

/** Accepted answers typed one per line. */
export function parseAccepted(text: string): string[] {
  return text
    .split('\n')
    .map((x) => x.trim())
    .filter(Boolean)
    .slice(0, MAX_ACCEPTED);
}

/** Questions of a build request: the slide and its origin. */
export function buildQuestions(qs: GenQuestion[]): { slide: Slide; origin: Origin }[] {
  return qs.map((q) => ({ slide: q.slide, origin: q.origin }));
}

/** The result of inserting a generated quiz into a deck. */
export interface InsertResult {
  slides: Slide[];
  teams: TeamSettings | null;
}
