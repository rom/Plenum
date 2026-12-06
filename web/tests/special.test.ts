import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
  agendaOf, cleanAgendaItem, sameAgenda, MAX_AGENDA_ITEM,
  backAt, breakEnded, clock, deckSlide, defaultTitleKey, feedbackLinkOK, isSpecial, parseMinutes, secondsUntil, specialKinds, specialProblems, viewOfSlide,
  DEFAULT_BREAK_MINUTES, MAX_AGENDA_ITEMS, MAX_BREAK_MINUTES,
} from '../src/lib/special';
import { shortcutFor, shortcutHelp } from '../src/lib/keys';
import { newSlide, slideProblems, slideTypes, typeIcon } from '../src/lib/slides';
import { timerAllowed } from '../src/lib/timer';
import { contentOf } from '../src/lib/templatefilter';
import type { Slide } from '../src/lib/types';

const slide = (s: Partial<Slide>): Slide => ({ id: 'x', type: 'content', title: '', ...s }) as Slide;

describe('special screens', () => {
  it('knows the kinds', () => {
    expect(specialKinds).toEqual(['start', 'pause', 'end']);
    for (const k of specialKinds) {
      expect(isSpecial(k)).toBe(true);
      expect(slideTypes).toContain(k);
      expect(typeIcon[k]).toBeTruthy();
      expect(defaultTitleKey(k)).toBe('special.title.' + k);
    }
    expect(isSpecial('content')).toBe(false);
    expect(isSpecial(undefined)).toBe(false);
  });

  it('counts down in server time', () => {
    expect(secondsUntil(undefined, 5)).toBe(0);
    expect(secondsUntil(10_000, 0)).toBe(10);
    expect(secondsUntil(10_000, 9_001)).toBe(1);
    expect(secondsUntil(10_000, 20_000)).toBe(0);
    expect(clock(0)).toBe('0:00');
    expect(clock(-4)).toBe('0:00');
    expect(clock(65.7)).toBe('1:05');
    expect(clock(3725)).toBe('1:02:05');
  });

  it('shows the local end time, corrected for clock skew', () => {
    const until = Date.UTC(2026, 0, 1, 10, 45, 10);
    expect(backAt(until, 0, 'en-GB', 'UTC')).toBe('10:45');
    // The server is two minutes ahead of this device.
    expect(backAt(until, 120_000, 'en-GB', 'UTC')).toBe('10:43');
    expect(backAt(until, 0, 'sv', 'UTC')).toBe('10:45');
    // A bad locale or zone falls back to English 24-hour time.
    expect(backAt(until, 0, 'en', 'Not/AZone')).toMatch(/^\d\d:\d\d$/);
  });

  it('parses break lengths', () => {
    expect(parseMinutes('15')).toBe(15);
    expect(parseMinutes(' 15 min ')).toBe(15);
    expect(parseMinutes('20 minuter')).toBe(20);
    expect(parseMinutes('1:30')).toBe(90);
    expect(parseMinutes('1 h')).toBe(60);
    expect(parseMinutes('1,5 h')).toBe(90);
    expect(parseMinutes('2 tuntia')).toBe(120);
    expect(parseMinutes('0')).toBeNull();
    expect(parseMinutes(String(MAX_BREAK_MINUTES + 1))).toBeNull();
    expect(parseMinutes('5 h')).toBeNull();
    expect(parseMinutes('soon')).toBeNull();
    expect(parseMinutes('')).toBeNull();
  });

  it('accepts only plain web links for feedback', () => {
    expect(feedbackLinkOK(undefined)).toBe(true);
    expect(feedbackLinkOK('  ')).toBe(true);
    expect(feedbackLinkOK('https://example.org/f?x=1')).toBe(true);
    expect(feedbackLinkOK('http://example.org')).toBe(true);
    for (const bad of ['javascript:alert(1)', 'example.org', 'https://u:p@example.org', 'https://example.org/a b', 'https://example.org/"x', 'ftp://example.org', 'https://' + 'a'.repeat(600)]) {
      expect(feedbackLinkOK(bad), bad).toBe(false);
    }
  });

  it('reports problems like the server', () => {
    expect(specialProblems(slide({ type: 'start', agenda: Array(MAX_AGENDA_ITEMS + 1).fill('x') }))).toEqual(['special.problem.agenda']);
    expect(specialProblems(slide({ type: 'start', agenda: [...Array(MAX_AGENDA_ITEMS).fill('x'), ' '] }))).toEqual([]);
    expect(specialProblems(slide({ type: 'pause' }))).toEqual([]);
    expect(specialProblems(slide({ type: 'pause', break_minutes: 0 }))).toEqual(['special.problem.minutes']);
    expect(specialProblems(slide({ type: 'pause', break_minutes: 2.5 }))).toEqual(['special.problem.minutes']);
    expect(specialProblems(slide({ type: 'end', feedback_url: 'javascript:x' }))).toEqual(['special.problem.link']);
    expect(slideProblems(slide({ type: 'end', feedback_url: 'javascript:x' }))).toContain('special.problem.link');
    expect(specialProblems(slide({ type: 'content' }))).toEqual([]);
  });

  it('previews a slide as the server would show it', () => {
    expect(viewOfSlide(slide({ type: 'content' }), 0)).toBeUndefined();
    const st = viewOfSlide(slide({ type: 'start', title: 'Hi', agenda: ['A', ' ', 'B'] }), 0)!;
    expect(st).toMatchObject({ kind: 'start', overlay: false, slide_id: 'x', title: 'Hi', agenda: ['A', 'B'] });
    const br = viewOfSlide(slide({ type: 'pause', break_sound: 'library:gong' }), 1000)!;
    expect(br).toMatchObject({ kind: 'pause', minutes: DEFAULT_BREAK_MINUTES, until: 1000 + DEFAULT_BREAK_MINUTES * 60_000, break_sound: 'library:gong' });
    expect(viewOfSlide(slide({ type: 'pause', break_minutes: 3 }), 0)!.until).toBe(180_000);
    const en = viewOfSlide(slide({ type: 'end', feedback_url: 'https://e.org', contact: 'Ann', show_summary: true }), 0)!;
    expect(en).toMatchObject({ kind: 'end', feedback_url: 'https://e.org', contact: 'Ann', summary: { participants: 0 } });
    expect(viewOfSlide(slide({ type: 'end' }), 0)!.summary).toBeUndefined();
  });

  it('finds the deck slide of a kind and the end of a break', () => {
    const slides = [slide({ id: 'a' }), slide({ id: 'b', type: 'pause' }), slide({ id: 'c', type: 'pause' })];
    expect(deckSlide(slides, 'pause')!.id).toBe('b');
    expect(deckSlide(slides, 'end')).toBeUndefined();
    expect(deckSlide(undefined, 'start')).toBeUndefined();
    expect(breakEnded(null, 0)).toBe(false);
    expect(breakEnded(3, 2)).toBe(false);
    expect(breakEnded(1, 0)).toBe(true);
    expect(breakEnded(0, 0)).toBe(false);
  });

  it('has defaults, shortcuts and a template content group', () => {
    expect(newSlide('pause', (k) => k)).toMatchObject({ type: 'pause', break_minutes: DEFAULT_BREAK_MINUTES, break_sound: 'library:chime' });
    expect(newSlide('end', (k) => k)).toMatchObject({ type: 'end', show_summary: true });
    expect(newSlide('start', (k) => k)).toMatchObject({ type: 'start', agenda: [] });
    for (const k of ['pause', 'end'] as const) expect(timerAllowed(k)).toBe(false);
    expect(timerAllowed('start')).toBe(true);
    expect(shortcutFor({ key: 'w' })).toBe('special_start');
    expect(shortcutFor({ key: 'B' })).toBe('special_pause');
    expect(shortcutFor({ key: 'e' })).toBe('special_end');
    expect(shortcutFor({ key: 'b', target: { tagName: 'INPUT' } })).toBeNull();
    const keys = shortcutHelp.map(([k]) => k);
    expect(keys).toEqual(expect.arrayContaining(['W', 'B', 'E']));
    expect(new Set(keys).size).toBe(keys.length);
    expect(contentOf(['pause'])).toEqual(['content']);
  });

  // Regression: the editor sent the agenda rows as typed, the server
  // dropped a new empty row (and trimmed spaces), and the editor rebuilt
  // its rows from the saved copy, so a new item vanished and the next text
  // went into the item above. The editor now saves what the server keeps.
  it('cleans agenda items exactly like the server', () => {
    const fixture = JSON.parse(readFileSync(resolve(__dirname, '../../internal/model/testdata/agenda_clean.json'), 'utf8')) as { cases: { in: string; out: string }[] };
    expect(fixture.cases.length).toBeGreaterThan(10);
    for (const c of fixture.cases) expect(cleanAgendaItem(c.in), JSON.stringify(c.in)).toBe(c.out);
    expect(MAX_AGENDA_ITEM).toBe(200);
  });

  it('saves the agenda without blank rows', () => {
    expect(agendaOf(['First item', ''])).toEqual(['First item']);
    expect(agendaOf(['  First   item ', ' ', 'Second '])).toEqual(['First item', 'Second']);
    expect(agendaOf([])).toEqual([]);
    expect(sameAgenda(agendaOf(['Intro', '']), ['Intro'])).toBe(true);
    expect(sameAgenda(undefined, [])).toBe(true);
    expect(sameAgenda(['a'], ['b'])).toBe(false);
    expect(sameAgenda(['a'], ['a', 'b'])).toBe(false);
  });
});
