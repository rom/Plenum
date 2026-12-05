// The audience language: everything the audience sees (the big screen,
// phones, embeds, shared results) is in the presentation's language, not in
// the presenter's interface language. These tests guard that in three ways:
// audience components may not use the interface translator, every audience
// text exists in all five languages, and rendered audience views with an
// English interface and a Finnish or Swedish audience contain no English.
import { beforeAll, describe, expect, it } from 'vitest';
import type { Component } from 'svelte';
import { lineClue, NONO_PICTURES } from '../src/lib/nonogram';
import { render } from 'svelte/server';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join, normalize } from 'node:path';
import en from '../src/i18n/en.json';
import sv from '../src/i18n/sv.json';
import nb from '../src/i18n/nb.json';
import da from '../src/i18n/da.json';
import fi from '../src/i18n/fi.json';
import type { Breakdown } from '../src/lib/breakdown';
import type { Lang } from '../src/lib/i18n';
import type { QuestionView, Results, Settings, Slide, SlideType } from '../src/lib/types';

type Dict = Record<string, string>;
const dictsByLang: Record<Lang, Dict> = { en, sv, nb, da, fi };
const src = join(__dirname, '../src');

// The views whose whole content is for the audience. Everything they render
// (transitively) is an audience component.
const roots = ['views/Screen.svelte', 'views/Participant.svelte', 'views/Embed.svelte', 'views/SharedResults.svelte', 'views/QRJoin.svelte', 'components/SlideStage.svelte'];
// Files that also hold presenter-only controls, in the presenter's language
// (tPresenter): the big screen's full-screen and zoom tools, and the
// moderation buttons of the Q&A list.
const presenterAllowed = new Set(['views/Screen.svelte', 'components/QAList.svelte']);

function audienceFiles(): string[] {
  const seen = new Set<string>();
  const stack = [...roots];
  while (stack.length) {
    const f = stack.pop()!;
    if (seen.has(f)) continue;
    seen.add(f);
    const code = readFileSync(join(src, f), 'utf8');
    for (const m of code.matchAll(/from '(\.[^']*\.svelte)'/g)) {
      const p = normalize(join(dirname(f), m[1]));
      if (existsSync(join(src, p))) stack.push(p);
    }
  }
  return [...seen].sort();
}

/** Keys translated with ta() in the audience files (dynamic keys by prefix). */
function audienceKeys(files: string[]): string[] {
  const keys = new Set<string>();
  for (const f of files) {
    const code = readFileSync(join(src, f), 'utf8');
    for (const m of code.matchAll(/\bta\('([\w.]+)'(\s*\+)?/g)) {
      if (m[2]) for (const k of Object.keys(en)) k.startsWith(m[1]) && keys.add(k);
      else if (m[1] in en) keys.add(m[1]);
      else for (const form of ['one', 'other']) if (`${m[1]}.${form}` in en) keys.add(`${m[1]}.${form}`);
    }
  }
  return [...keys].sort();
}

describe('audience components', () => {
  const files = audienceFiles();

  it('finds the audience components', () => {
    for (const f of ['components/ResultsView.svelte', 'components/AnswerForm.svelte', 'components/ChoiceChart.svelte', 'components/JoinBar.svelte', 'components/ProgressMeter.svelte'])
      expect(files).toContain(f);
  });

  it('never use the interface translator or language', () => {
    const bad: string[] = [];
    for (const f of files) {
      const code = readFileSync(join(src, f), 'utf8');
      for (const m of code.matchAll(/import \{([^}]*)\} from '[./]*state\/i18n\.svelte'/g)) {
        const names = m[1].split(',').map((s) => s.trim());
        if (names.includes('t') || names.includes('lang')) bad.push(`${f}: ${m[0]}`);
      }
      if (/\btPresenter\(/.test(code) && !presenterAllowed.has(f)) bad.push(`${f}: tPresenter outside the allowed files`);
    }
    expect(bad).toEqual([]);
  });

  it('presenter-only texts stay rare and explicit', () => {
    for (const f of presenterAllowed) expect(readFileSync(join(src, f), 'utf8')).toMatch(/\btPresenter\(/);
  });

  it('have every audience text in all five languages', () => {
    const keys = audienceKeys(files);
    expect(keys.length).toBeGreaterThan(200);
    for (const l of Object.keys(dictsByLang) as Lang[]) {
      const missing = keys.filter((k) => !(dictsByLang[l][k] ?? '').trim());
      expect(missing, `${l} is missing audience texts`).toEqual([]);
      // Translated, not English copies (a few names and symbols are the same).
      if (l !== 'en') expect(keys.filter((k) => dictsByLang[l][k] === (en as Dict)[k]).length / keys.length, l).toBeLessThan(0.08);
    }
  });
});

// ---- Rendering: an English interface with a Finnish or Swedish audience. ----

const g = globalThis as Record<string, unknown>;
g.location ??= { pathname: '/', origin: 'https://plenum.test', search: '', hash: '', host: 'plenum.test' };
g.document ??= { documentElement: { lang: 'en' }, title: '', head: { appendChild() {} }, createElement: () => ({}) };
g.localStorage ??= { getItem: () => null, setItem() {}, removeItem() {} };
g.window ??= g;
g.addEventListener ??= () => {};
g.removeEventListener ??= () => {};
g.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

/** English interface texts that must not appear in a view for audience l. */
function englishPhrases(l: Lang): string[] {
  const keys = audienceKeys(audienceFiles());
  const own = Object.values(dictsByLang[l]).join('\n');
  const out = new Set<string>();
  for (const k of keys) {
    const e = (en as Dict)[k];
    if (!e || e === dictsByLang[l][k]) continue;
    for (const part of e.split(/\{\w+\}/)) {
      const p = part.trim().replace(/^[.,:;·–()]+|[.,:;·–()]+$/g, '').trim();
      // Short fragments (a unit, a symbol) and words the language shares are no evidence.
      if (p.length >= 5 && !own.includes(p)) out.add(p);
    }
  }
  return [...out];
}

/** The visible and spoken text of rendered HTML. */
function textOf(html: string): string {
  const attrs = [...html.matchAll(/\s(?:aria-label|alt|title|placeholder|label)="([^"]*)"/g)].map((m) => m[1]);
  const body = html.replace(/<!--[\s\S]*?-->/g, '').replace(/<style[\s\S]*?<\/style>/g, '').replace(/<[^>]+>/g, ' ');
  return [body, ...attrs].join(' ').replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/\s+/g, ' ');
}

function leaks(html: string, phrases: string[]): string[] {
  const text = textOf(html);
  return phrases.filter((p) => text.includes(p));
}

describe('rendered audience views follow the audience language', () => {
  // Loaded lazily so the browser globals above exist first.
  let mods: Record<string, { default: Component<any> }>;
  let tIn: (l: string, k: string, p?: Record<string, string | number>) => string;
  let newSlide: (type: SlideType, t: (k: string) => string) => Slide;
  let sampleResults: (s: Slide) => Results;

  beforeAll(async () => {
    const i18n = await import('../src/state/i18n.svelte');
    // The presenter's interface is English; the audience texts are bundled here.
    i18n.setLang('en');
    Object.assign(i18n.dicts, { sv, fi });
    tIn = i18n.tIn;
    ({ newSlide } = await import('../src/lib/slides'));
    ({ sampleResults } = await import('../src/lib/sample'));
    mods = {};
    for (const n of ['SlideStage', 'AnswerForm', 'ResultsView', 'QAList', 'RehearsalBanner', 'BreakdownBoard', 'JoinBar', 'ScheduleCountdown', 'Leaderboard', 'SlideTimer'])
      mods[n] = await import(`../src/components/${n}.svelte`);
    mods.InAudience = await import('./fixtures/InAudience.svelte');
  });

  // The grid the server lays out (a plain row of words is enough here).
  const crosswordOf = (s: Slide) => ({
    width: 20, height: 2 * (s.options ?? []).length,
    entries: (s.options ?? []).map((o, i) => ({ id: o.id, number: i + 1, down: false, row: 2 * i, col: 0, length: [...(o.match ?? '')].length, answer: (o.match ?? '').toUpperCase() })),
  });
  const settings = (language: string): Settings => ({ theme: 'light', font: 'inter', frame: 'none', layout: 'classic', pace: 'presenter', language, show_join_bar: true }) as unknown as Settings;
  const interactive: SlideType[] = [
    'multiple_choice', 'image_choice', 'yes_no', 'word_cloud', 'open_text', 'fill_blanks', 'scale', 'nps', 'ranking', 'points', 'number', 'slider', 'matrix',
    'categorize', 'pin', 'form', 'quadrant_notes', 'prediction', 'before_after', 'best_worst', 'pairwise', 'crossword', 'bingo', 'word_search', 'jigsaw', 'sudoku', 'nonogram', 'quiz',
  ];
  const slideIn = (l: Lang, type: SlideType): Slide => {
    const s = newSlide(type, (k) => tIn(l, k));
    if (type === 'multiple_choice') s.confidence = true;
    if (type === 'quiz') s.explanation = 'Selitys';
    if (type === 'crossword') s.crossword = crosswordOf(s);
    if (type === 'sudoku') s.sudoku = { size: 4, box_rows: 2, box_cols: 2, puzzle: '1234341221430000', solution: '1234341221434321', givens: 12 };
    if (type === 'nonogram') s.nonogram = { rows: 10, cols: 10, row_clues: NONO_PICTURES.heart.map((r) => lineClue([...r].map((c) => c === '#'))), col_clues: Array.from({ length: 10 }, (_, c) => lineClue(NONO_PICTURES.heart.map((r) => r[c] === '#'))), cells: s.nono_cells, colors: Array(100).fill('#aa0000') };
    if (type === 'jigsaw') Object.assign(s, { image: '/media/aaaaaaaaaaaaaaaa', image_alt: 'Vene' });
    if (type === 'word_search') s.word_grid = { size: 6, rows: ['KAHVIX', 'XXXXXX', 'XXXXXX', 'XXXXXX', 'XXXXXX', 'XXXXXX'], words: [{ id: s.options![0].id, row: 0, col: 0, row2: 0, col2: 4 }] };
    return s;
  };
  // The sample answers are English text; participants' own words are not interface texts.
  const sample = (s: Slide): Results => JSON.parse(JSON.stringify(sampleResults(s)).replace(/Count me in/g, 'Mukana'));
  const stage = (props: Record<string, unknown>) => render(mods.SlideStage.default, { props: props as never }).body;
  const inAudience = (l: Lang, component: string, props: Record<string, unknown>) =>
    render(mods.InAudience.default, { props: { lang: l, component: mods[component].default, props } as never }).body;

  for (const l of ['fi', 'sv'] as Lang[]) {
    it(`big screen: states, footers and join texts (${l})`, () => {
      const phrases = englishPhrases(l);
      const mc = slideIn(l, 'multiple_choice');
      const quiz = slideIn(l, 'quiz');
      const html = [
        stage({ slide: mc, settings: settings(l), active: false, title: 'Kokous', code: '123456', publicURL: 'https://plenum.test' }),
        stage({ slide: undefined, settings: settings(l), active: true, title: 'Kokous' }),
        stage({ slide: mc, settings: settings(l), active: true, resultsVisible: false, respondents: 3 }),
        stage({ slide: mc, settings: settings(l), active: true, results: sampleResults(mc), resultsVisible: true, respondents: 24 }),
        stage({ slide: mc, settings: settings(l), active: true, results: { ...sampleResults(mc), respondents: 0, options: [] }, resultsVisible: true }),
        stage({ slide: quiz, settings: settings(l), active: true, resultsVisible: false, respondents: 5, quiz: { revealed: false, started_at: 0 } }),
        stage({ slide: mc, settings: settings(l), active: true, code: '123456', publicURL: 'https://plenum.test', showQR: true }),
        stage({ slide: mc, settings: settings(l), active: true, code: '', join: { qr_only: true, url: 'https://plenum.test/q#x' }, showQR: true }),
      ];
      for (const h of html) expect(leaks(h, phrases)).toEqual([]);
      // The footer counts votes in the audience language.
      expect(textOf(html[3])).toContain(tIn(l, 'screen.votes', { count: sampleResults(mc).respondents }));
      expect(textOf(html[2])).toContain(tIn(l, 'screen.resultsSoon'));
      expect(html[3]).toContain(`lang="${l}"`);
    });

    it(`big screen: results of every question type (${l})`, () => {
      const phrases = englishPhrases(l);
      const bad: Record<string, string[]> = {};
      for (const type of [...interactive, 'leaderboard' as SlideType]) {
        const s = slideIn(l, type);
        const h = stage({ slide: s, settings: settings(l), active: true, results: sample(s), resultsVisible: true, revealed: true, respondents: 24 });
        const found = leaks(h, phrases);
        if (found.length) bad[type] = found;
      }
      expect(bad).toEqual({});
    });

    it(`phone: answer forms of every question type (${l})`, () => {
      const phrases = englishPhrases(l);
      const bad: Record<string, string[]> = {};
      for (const type of interactive) {
        const s = slideIn(l, type);
        const h = inAudience(l, 'AnswerForm', { slide: s, lang: l, onsubmit: () => {} });
        const found = leaks(h, phrases);
        if (found.length) bad[type] = found;
      }
      expect(bad).toEqual({});
    });

    it(`phone and screen extras: results, Q&A, banners, countdown, breakdown (${l})`, () => {
      const phrases = englishPhrases(l);
      const mc = slideIn(l, 'multiple_choice');
      const qs: QuestionView[] = [
        { id: 'q1', body: 'Kysymys?', votes: 2, status: 'answered', created_at: 0, followup: 'in_progress', replies: [{ id: 'r', body: 'Vastaus', created_at: 0, visibility: 'public' }] },
        { id: 'q2', body: 'Toinen?', votes: 0, status: 'pending', created_at: 0 },
      ] as QuestionView[];
      const bd = {
        session_id: 's', session_label: '', kind: 'choice', min_group: 5, source_only: 0, target_only: 0, suppressed: true,
        source: { id: 'a', title: 'Ryhmä' }, target: { id: 'b', title: 'Valinta' },
        columns: [{ id: 'o1', label: 'Yksi' }], rows: [{ key: 'g1', label: 'A', kind: 'option', n: 6, counts: [6] }], total: { key: 't', label: '', kind: 'total', n: 6, counts: [6] },
      } as unknown as Breakdown;
      const html = [
        inAudience(l, 'ResultsView', { slide: mc, results: sampleResults(mc), size: 'sm', lang: l }),
        inAudience(l, 'QAList', { questions: qs, myVotes: new Set(['q1']), onvote: () => {}, followup: true }),
        inAudience(l, 'QAList', { questions: [] }),
        inAudience(l, 'RehearsalBanner', { mode: 'rehearsal', variant: 'phone' }),
        inAudience(l, 'RehearsalBanner', { mode: 'demo', variant: 'screen' }),
        inAudience(l, 'JoinBar', { code: '123456', publicURL: 'https://plenum.test', qr: false }),
        inAudience(l, 'ScheduleCountdown', { code: 'ABC', headers: () => ({}), initial: { status: 'upcoming', starts_at: Date.now() + 3_600_000, server_now: Date.now() } }),
        inAudience(l, 'BreakdownBoard', { bd, lang: l }),
        inAudience(l, 'Leaderboard', { entries: [{ rank: 1, nickname: 'Kettu', score: 10 }], teams: [{ id: 't', name: 'Sininen', color: '#00f', score: 5, members: 2 }], myTeam: 't', lang: l }),
      ];
      html.forEach((h, i) => expect(leaks(h, phrases), `view ${i}`).toEqual([]));
      expect(textOf(html[3])).toContain(tIn(l, 'rehearsal.phone'));
    });

    it(`pin quiz: the phone and the big screen before and after the reveal (${l})`, () => {
      const phrases = englishPhrases(l);
      const pq: Slide = { ...slideIn(l, 'quiz'), quiz_kind: 'pin', options: undefined, correct: undefined, image: '/media/map', image_alt: 'Kartta',
        areas: [{ shape: 'circle', x: 0.5, y: 0.5, w: 0.2, h: 0.2 }, { shape: 'rect', x: 0.2, y: 0.2, w: 0.1, h: 0.1 }] };
      const hidden: Slide = { ...pq, areas: undefined };
      const revealed = sampleResults(pq);
      const phone = inAudience(l, 'AnswerForm', { slide: hidden, lang: l, onsubmit: () => {} });
      const during = stage({ slide: hidden, settings: settings(l), active: true, results: { ...revealed, quiz: { kind: 'pin' } }, resultsVisible: true, respondents: 24, quiz: { revealed: false, started_at: 0 } });
      const after = stage({ slide: pq, settings: settings(l), active: true, results: revealed, resultsVisible: true, revealed: true, respondents: 24 });
      for (const h of [phone, during, after]) expect(leaks(h, phrases)).toEqual([]);
      // The phone: the image named by its alt text, one pin and a confirm button.
      expect(phone).toContain('alt="Kartta"');
      expect(textOf(phone)).toContain(tIn(l, 'part.pinConfirm'));
      expect(textOf(phone)).toContain(tIn(l, 'part.pinQuizHint'));
      // During the question: the image only, no areas, pins or counts.
      expect(during).toContain('alt="Kartta"');
      expect(during).not.toMatch(/class="area|class="mark/);
      expect(textOf(during)).toContain(tIn(l, 'results.pinHidden'));
      // After the reveal: areas, marks by shape, and a table with the counts.
      expect(after.match(/class="area/g)).toHaveLength(2);
      expect(after).toMatch(/class="mark correct/);
      expect(textOf(after)).toContain(tIn(l, 'results.pinOutside'));
      expect(textOf(after)).toContain(tIn(l, 'results.pinCorrect', { count: revealed.quiz!.correct! }));
    });
  }

  for (const l of ['fi', 'sv'] as Lang[]) {
    it(`countdowns: running, paused, locked and show-only, on the screen and phones (${l})`, () => {
      const phrases = englishPhrases(l);
      const now = Date.now();
      const views = [
        { duration: 300, running: true, deadline: now + 125_000, remaining: 125_000, auto: true },
        { duration: 60, running: false, remaining: 42_000 },
        { duration: 60, running: false, remaining: 0, expired: true, lock: true },
        { duration: 300, running: false, remaining: 0, expired: true },
      ];
      const html = views.map((timer) => inAudience(l, 'SlideTimer', { timer, serverTime: now }));
      html.forEach((h, i) => expect(leaks(h, phrases), `timer ${i}`).toEqual([]));
      expect(html[0]).toContain('role="timer"');
      expect(html[0]).toContain(tIn(l, 'timer.left', { time: '2:05' }));
      expect(html[1]).toContain(tIn(l, 'timer.paused', { time: '0:42' }));
      expect(html[2]).toContain(tIn(l, 'timer.up'));
      expect(html[3]).toContain(tIn(l, 'timer.upShow'));
      expect(html[3]).toContain('0:00');
      // A content slide (a break) shows its countdown on the big screen,
      // unless it is for phones only.
      const brk = { ...slideIn(l, 'multiple_choice'), type: 'content', title: 'Tauko', timer: 300, timer_start: 'auto' } as Slide;
      const shown = stage({ slide: brk, settings: settings(l), active: true, timer: views[0], serverTime: now });
      expect(shown).toContain('role="timer"');
      expect(leaks(shown, phrases)).toEqual([]);
      const phonesOnly = stage({ slide: { ...brk, timer_show: 'phones' }, settings: settings(l), active: true, timer: views[0], serverTime: now });
      expect(phonesOnly).not.toContain('role="timer"');
    });
  }

  it('an English audience still gets English (the check is not vacuous)', () => {
    const mc = newSlide('multiple_choice', (k) => tIn('en', k));
    const h = stage({ slide: mc, settings: settings('en'), active: true, results: sampleResults(mc), resultsVisible: true, respondents: 24 });
    expect(leaks(h, englishPhrases('fi')).length).toBeGreaterThan(0);
    expect(textOf(h)).toContain(`${sampleResults(mc).respondents} votes`);
  });

  it('without a declared audience language, components follow the current language', () => {
    const h = render(mods.RehearsalBanner.default, { props: { mode: 'rehearsal', variant: 'phone' } as never }).body;
    expect(textOf(h)).toContain(tIn('en', 'rehearsal.phone'));
  });
});
