import { describe, expect, it } from 'vitest';
import {
  canShuffleQuestions,
  catalogueKinds,
  catalogueQuery,
  catalogueScopes,
  catalogueSorts,
  catalogueStatuses,
  insertAfter,
  insertIDs,
  newerApproved,
  otherLanguages,
  parseTags,
  pct,
  questionOrder,
  replaceSlide,
  seconds,
  statFlags,
  statusLine,
  versionFor,
} from '../src/lib/catalogue';
import { translate } from '../src/lib/i18n';
import { optionsFor, seededShuffle } from '../src/lib/slides';
import type { Slide } from '../src/lib/types';
import en from '../src/i18n/en.json';
import sv from '../src/i18n/sv.json';
import nb from '../src/i18n/nb.json';
import da from '../src/i18n/da.json';
import fi from '../src/i18n/fi.json';

const sl = (id: string, type: Slide['type'] = 'quiz', extra: Partial<Slide> = {}): Slide => ({ id, type, title: id, ...extra }) as Slide;

describe('catalogueQuery', () => {
  it('is empty without filters', () => {
    expect(catalogueQuery({})).toBe('');
    expect(catalogueQuery({ q: '   ', tags: [' ', ''], sort: 'relevance', difficulty: 0, offset: 0 })).toBe('');
  });
  it('encodes every filter', () => {
    const q = new URLSearchParams(
      catalogueQuery({ q: ' åsa & co ', kind: 'question', slideType: 'quiz', quizKind: 'true_false', language: 'sv', topic: ' Geo ', difficulty: 3, status: 'approved', scope: 'org', owner: 'me', tags: ['geo', ' capitals '], sort: 'used', offset: 40, limit: 20, usable: true }).slice(1),
    );
    expect(Object.fromEntries(q)).toEqual({
      q: 'åsa & co', kind: 'question', slide_type: 'quiz', quiz_kind: 'true_false', language: 'sv', topic: 'Geo', difficulty: '3', status: 'approved',
      scope: 'org', owner: 'me', tags: 'geo,capitals', sort: 'used', offset: '40', limit: '20', usable: '1',
    });
  });
  it('bounds the search text and ignores out of range values', () => {
    const q = new URLSearchParams(catalogueQuery({ q: 'x'.repeat(500), difficulty: 9, offset: -3, limit: -1 }).slice(1));
    expect(q.get('q')?.length).toBe(200);
    expect(q.has('difficulty') || q.has('offset') || q.has('limit')).toBe(false);
  });
});

describe('parseTags', () => {
  it('splits, trims, lowercases and dedupes', () => {
    expect(parseTags(' Geo,  capitals ;geo, ,North  Europe')).toEqual(['geo', 'capitals', 'north europe']);
    expect(parseTags('')).toEqual([]);
  });
});

describe('inserting catalogue slides', () => {
  const deck = [sl('a', 'content'), sl('b'), sl('c')];
  it('inserts after the current slide', () => {
    const r = insertAfter(deck, 0, [sl('x'), sl('y')]);
    expect(r.slides.map((s) => s.id)).toEqual(['a', 'x', 'y', 'b', 'c']);
    expect(r.index).toBe(1);
    expect(insertAfter(deck, 2, [sl('x')]).slides.map((s) => s.id)).toEqual(['a', 'b', 'c', 'x']);
    expect(insertAfter([], 5, [sl('x')]).index).toBe(0);
    expect(insertAfter(deck, -1, [sl('x')]).slides[0].id).toBe('x');
  });
  it('replaces a slide in place for updates', () => {
    const next = { ...sl('b'), title: 'B v2', source: { item: 'i', version: 2 } };
    const out = replaceSlide(deck, next);
    expect(out[1].title).toBe('B v2');
    expect(out).toHaveLength(3);
    expect(replaceSlide(deck, sl('zzz'))).toEqual(deck);
  });
  it('knows when a newer approved version exists', () => {
    expect(newerApproved({ approved_version: 3, status: 'draft' }, 2)).toBe(true);
    expect(newerApproved({ approved_version: 2, status: 'approved' }, 2)).toBe(false);
    expect(newerApproved({ approved_version: 3, status: 'retired' }, 2)).toBe(false);
  });
});

describe('question order in self-paced mode', () => {
  const slides = [sl('intro', 'content'), sl('q1'), sl('q2', 'multiple_choice'), sl('mid', 'content'), sl('q3', 'word_cloud'), sl('q4')];
  const path = slides.map((s) => s.id);
  it('keeps content slides in place and shuffles questions per participant', () => {
    const a = questionOrder(path, slides, 'alice');
    expect(a[0]).toBe('intro');
    expect(a[3]).toBe('mid');
    expect([...a].sort()).toEqual([...path].sort());
    // Stable across calls, different between participants.
    expect(questionOrder(path, slides, 'alice')).toEqual(a);
    const orders = new Set(['bob', 'carol', 'dave', 'erin', 'frank'].map((p) => questionOrder(path, slides, p).join()));
    expect(orders.size).toBeGreaterThan(1);
  });
  it('leaves short paths and anonymous callers alone', () => {
    expect(questionOrder(path, slides, '')).toEqual(path);
    expect(questionOrder(['q1'], slides, 'x')).toEqual(['q1']);
    expect(questionOrder(['intro', 'q1', 'mid'], slides, 'x')).toEqual(['intro', 'q1', 'mid']);
  });
  it('is off when the deck has skip logic', () => {
    expect(canShuffleQuestions(slides)).toBe(true);
    expect(canShuffleQuestions([...slides, sl('b', 'quiz', { branching: { otherwise: 'q1' } })])).toBe(false);
    expect(canShuffleQuestions([sl('b', 'quiz', { branching: { rules: [{ goto: 'x' }] } })])).toBe(false);
  });
  it('shares the seeded shuffle with option shuffling (canonical ids kept)', () => {
    const opts = [{ id: 'a' }, { id: 'b' }, { id: 'c' }, { id: 'd' }];
    const s = sl('q', 'quiz', { shuffle: true, options: opts.map((o) => ({ ...o, label: o.id })) });
    expect(optionsFor(s, opts, 'p1')).toEqual(seededShuffle(opts, 'p1\0q'));
    expect(seededShuffle(opts, 'k').map((o) => o.id).sort()).toEqual(['a', 'b', 'c', 'd']);
  });
});

describe('formatting', () => {
  it('formats shares and seconds', () => {
    expect(pct(83.33)).toBe('83 %');
    expect(pct(undefined)).toBe('–');
    expect(seconds(1530)).toBe('1.5');
    expect(seconds(undefined)).toBe('–');
  });
});

describe('catalogue translations', () => {
  const langs = { en, sv, nb, da, fi } as Record<string, Record<string, string>>;
  const keys = [
    ...catalogueKinds.map((k) => 'catalogue.kind.' + k),
    ...catalogueStatuses.map((k) => 'catalogue.status.' + k),
    ...catalogueScopes.map((k) => 'catalogue.scope.' + k),
    ...catalogueSorts.map((k) => 'catalogue.sort.' + k),
    ...statFlags.map((k) => 'catalogue.flag.' + k),
  ];
  it('labels every kind, status, scope, sort and flag in all languages', () => {
    for (const [lang, dict] of Object.entries(langs)) {
      for (const k of keys) expect(dict[k], `${lang}: ${k}`).toBeTruthy();
    }
  });
  it('has the same catalogue keys in all languages', () => {
    const cat = (d: Record<string, string>) => Object.keys(d).filter((k) => k.startsWith('catalogue.')).sort();
    for (const [lang, dict] of Object.entries(langs)) expect(cat(dict), lang).toEqual(cat(en as Record<string, string>));
  });
});

describe('statusLine', () => {
  const dicts = { en, sv, nb, da, fi } as unknown as Record<string, Record<string, string>>;
  const tr = (l: string) => (k: string, p?: Record<string, string | number>) => translate(dicts, l, k, p);
  it('reads naturally and mentions the approved version only when it is another one', () => {
    expect(statusLine({ status: 'approved', version: 1, approved_version: 1 }, tr('en'))).toBe('Approved · version 1');
    expect(statusLine({ status: 'draft', version: 2, approved_version: 0 }, tr('en'))).toBe('Draft · version 2');
    expect(statusLine({ status: 'review', version: 3, approved_version: 2 }, tr('en'))).toBe('In review · version 3 (version 2 is approved)');
    expect(statusLine({ status: 'approved', version: 3, approved_version: 2 }, tr('en'))).toBe('Approved · version 3 (version 2 is approved)');
  });
  it('is translated in every language, without the old "v1(v1 approved)"', () => {
    for (const l of ['en', 'sv', 'nb', 'da', 'fi']) {
      const one = statusLine({ status: 'approved', version: 1, approved_version: 1 }, tr(l));
      const two = statusLine({ status: 'review', version: 3, approved_version: 2 }, tr(l));
      expect(one, l).not.toMatch(/\(|catalogue\./);
      expect(two, l).toMatch(/ \(.*2.*\)$/);
      expect(two, l).not.toMatch(/catalogue\./);
    }
    expect(statusLine({ status: 'review', version: 3, approved_version: 2 }, tr('fi'))).toBe('Tarkistettavana · versio 3 (versio 2 on hyväksytty)'.replace('Tarkistettavana', (fi as Record<string, string>)['catalogue.status.review']));
  });
});

describe('language versions', () => {
  const tr = (id: string, language: string, can_use = true) => ({ id, language, title: id, can_use });
  const itEn = { id: 'en1', language: 'en', can_use: true, translations: [tr('sv1', 'sv'), tr('fi1', 'fi', false), tr('nb1', 'nb')] };
  const itSv = { id: 'sv1', language: 'sv', can_use: true, translations: [tr('en1', 'en'), tr('nb1', 'nb')] };
  const plain: { id: string; language: string; can_use: boolean; translations?: ReturnType<typeof tr>[] } = { id: 'p1', language: 'en', can_use: true };

  it('picks the usable version in the language', () => {
    expect(versionFor(itEn, 'sv')).toBe('sv1');
    expect(versionFor(itEn, 'en')).toBe('en1');
    expect(versionFor(itEn, '')).toBe('en1');
    // Not usable, or not there: the item itself.
    expect(versionFor(itEn, 'fi')).toBe('en1');
    expect(versionFor(itEn, 'da')).toBe('en1');
    expect(versionFor(plain, 'sv')).toBe('p1');
  });

  it('swaps selected items and inserts the same content once', () => {
    const known = new Map([[itEn.id, itEn], [itSv.id, itSv], [plain.id, plain]]);
    expect(insertIDs(['en1', 'sv1', 'p1', 'gone'], known, 'nb')).toEqual(['nb1', 'p1', 'gone']);
    expect(insertIDs(['en1', 'sv1'], known, 'sv')).toEqual(['sv1']);
    expect(insertIDs(['en1', 'sv1'], known)).toEqual(['en1', 'sv1']);
    expect(insertIDs(['p1', 'p1'], known, 'fi')).toEqual(['p1']);
  });

  it('lists the other languages in display order', () => {
    expect(otherLanguages(itEn, ['en', 'sv', 'nb', 'da', 'fi'])).toEqual(['sv', 'nb', 'fi']);
    expect(otherLanguages(plain, ['en', 'sv'])).toEqual([]);
  });

  it('has the new texts in every language', () => {
    for (const dict of [en, sv, nb, da, fi]) {
      for (const k of ['catalogue.alsoIn', 'catalogue.insertsVersion', 'catalogue.insertsVersionNote', 'catalogue.matchLanguage', 'catalogue.otherLanguages',
        'catalogue.starter', 'catalogue.starterHint', 'catalogue.removeStarter', 'catalogue.removeStarterConfirm', 'catalogue.starterRemoved']) {
        expect((dict as Record<string, string>)[k], k).toBeTruthy();
      }
    }
  });
});
