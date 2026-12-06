import { describe, expect, it } from 'vitest';
import en from '../src/i18n/en.json';
import { placeCard, ring, tourDue, tourKey, tourSteps, visibleRect, DOCK_HEIGHT, DOCK_WIDTH } from '../src/lib/tour';

const admin = ['presentation.create', 'presentation.read.own', 'presentation.read.any', 'presentation.write.own', 'presentation.write.any', 'presentation.present.own', 'presentation.present.any', 'results.read.own', 'results.read.any', 'media.upload', 'users.manage', 'audit.read'];
const presenter = ['presentation.create', 'presentation.read.own', 'presentation.write.own', 'presentation.present.own', 'results.read.own', 'media.upload'];
const analyst = ['presentation.read.own', 'presentation.read.any', 'results.read.own', 'results.read.any'];
const ids = (p: string[], role: string) => tourSteps(p, role).map((s) => s.id);

describe('tourSteps', () => {
  it('shows presenters creating, editing, presenting and results', () => {
    expect(ids(presenter, 'presenter')).toEqual(['welcome', 'new', 'templates', 'folders', 'editor', 'present', 'results', 'account', 'done']);
  });
  it('adds Admin for administrators and unit administrators', () => {
    expect(ids(admin, 'admin')).toEqual(['welcome', 'new', 'templates', 'folders', 'editor', 'present', 'results', 'admin', 'account', 'done']);
    expect(ids([...presenter, 'users.manage.unit'], 'presenter')).toContain('admin');
  });
  it('shows analysts their lists and analytics instead of creating', () => {
    const s = tourSteps(analyst, 'analyst');
    expect(s.map((x) => x.id)).toEqual(['welcome', 'lists', 'folders', 'results', 'account', 'done']);
    expect(s.find((x) => x.id === 'results')?.body).toBe('tour.results.analystBody');
    expect(s.at(-1)?.body).toBe('tour.done.viewerBody');
    expect(tourSteps(presenter, 'presenter').find((x) => x.id === 'results')?.body).toBe('tour.results.body');
  });
  it('starts and ends without a highlighted element', () => {
    for (const p of [admin, presenter, analyst, []]) {
      const s = tourSteps(p, 'x');
      expect(s[0].target).toBeUndefined();
      expect(s.at(-1)?.target).toBeUndefined();
    }
  });
  it('has texts for every step', () => {
    const keys = new Set(Object.keys(en));
    for (const p of [admin, presenter, analyst]) {
      for (const s of tourSteps(p, p === analyst ? 'analyst' : 'presenter')) {
        expect(keys.has(s.title), s.title).toBe(true);
        expect(keys.has(s.body), s.body).toBe(true);
      }
    }
  });
});

describe('tourDue', () => {
  const base = { signedIn: true, mfaPending: false, tourDone: 0, later: false };
  it('starts for a signed-in user who has not finished it', () => {
    expect(tourDue(base)).toBe(true);
  });
  it('waits for sign-in and two-step verification, and respects done and later', () => {
    expect(tourDue({ ...base, signedIn: false })).toBe(false);
    expect(tourDue({ ...base, mfaPending: true })).toBe(false);
    expect(tourDue({ ...base, tourDone: 1 })).toBe(false);
    expect(tourDue({ ...base, later: true })).toBe(false);
  });
});

describe('tourKey', () => {
  it('moves with the arrow and page keys', () => {
    expect(tourKey('ArrowRight', false)).toBe('next');
    expect(tourKey('PageDown', false)).toBe('next');
    expect(tourKey('ArrowLeft', false)).toBe('back');
    expect(tourKey('PageUp', false)).toBe('back');
    expect(tourKey('Enter', false)).toBeNull();
  });
  it('leaves keys alone in fields', () => {
    expect(tourKey('ArrowRight', true)).toBeNull();
  });
});

describe('placeCard', () => {
  const view = { width: 1280, height: 900 };
  const card = { width: 400, height: 220 };
  it('centres a step without an element', () => {
    expect(placeCard(null, card, view).mode).toBe('center');
  });
  it('docks on phones and at high zoom', () => {
    const t = { top: 100, left: 10, width: 50, height: 40 };
    expect(placeCard(t, card, { width: DOCK_WIDTH - 1, height: 900 }).mode).toBe('dock');
    expect(placeCard(t, card, { width: 1280, height: DOCK_HEIGHT - 1 }).mode).toBe('dock');
  });
  it('goes below the element, centred on it', () => {
    expect(placeCard({ top: 100, left: 500, width: 200, height: 50 }, card, view)).toEqual({ mode: 'float', top: 164, left: 400 });
  });
  it('stays inside the viewport horizontally', () => {
    expect(placeCard({ top: 100, left: 0, width: 20, height: 20 }, card, view).left).toBe(12);
    expect(placeCard({ top: 100, left: 1270, width: 10, height: 20 }, card, view).left).toBe(1280 - 400 - 12);
    expect(placeCard({ top: 100, left: 10, width: 10, height: 20 }, { width: 2000, height: 100 }, view).left).toBe(12);
  });
  it('goes above when there is no room below', () => {
    expect(placeCard({ top: 700, left: 500, width: 200, height: 100 }, card, view)).toEqual({ mode: 'float', top: 700 - 14 - 220, left: 400 });
  });
  it('docks when it fits neither below nor above', () => {
    expect(placeCard({ top: 100, left: 500, width: 200, height: 700 }, card, view).mode).toBe('dock');
  });
});

describe('ring and visibleRect', () => {
  it('grows the box', () => {
    expect(ring({ top: 10, left: 20, width: 30, height: 40 })).toEqual({ top: 4, left: 14, width: 42, height: 52 });
    expect(ring({ top: 10, left: 20, width: 30, height: 40 }, 0)).toEqual({ top: 10, left: 20, width: 30, height: 40 });
  });
  it('skips hidden elements', () => {
    expect(visibleRect(null)).toBe(false);
    expect(visibleRect(undefined)).toBe(false);
    expect(visibleRect({ top: 0, left: 0, width: 0, height: 10 })).toBe(false);
    expect(visibleRect({ top: 0, left: 0, width: 10, height: 0 })).toBe(false);
    expect(visibleRect({ top: 0, left: 0, width: 1, height: 1 })).toBe(true);
  });
});
