import { describe, expect, it } from 'vitest';
import {
  filterQuestions,
  followupCounts,
  followupOf,
  formatWhen,
  fromLocalInput,
  labelsOf,
  nextBoundary,
  publicReplies,
  qaCanAsk,
  qaPhase,
  qaStatus,
  toLocalInput,
} from '../src/lib/qa';
import type { QuestionView } from '../src/lib/types';

const open = '2026-12-10T08:00:00Z';
const close = '2026-12-12T17:00:00Z';
const at = (iso: string) => Date.parse(iso);

describe('opening hours', () => {
  it('finds the phase', () => {
    const s = { qa_enabled: true, qa_opens_at: open, qa_closes_at: close };
    expect(qaPhase(undefined, 0)).toBe('none');
    expect(qaPhase({ qa_opens_at: 'garbage' }, 0)).toBe('none');
    expect(qaPhase(s, at(open) - 1)).toBe('before');
    expect(qaPhase(s, at(open))).toBe('open');
    expect(qaPhase(s, at(close) - 1)).toBe('open');
    expect(qaPhase(s, at(close))).toBe('after');
    expect(qaPhase({ qa_closes_at: close }, 0)).toBe('open');
  });
  it('mirrors the server gate', () => {
    const s = { qa_enabled: true, qa_opens_at: open, qa_closes_at: close };
    expect(qaCanAsk(s, at(open), false)).toBe(true);
    expect(qaCanAsk(s, at(close), true)).toBe(false);
    expect(qaCanAsk({ qa_enabled: true }, 0, true)).toBe(true);
    expect(qaCanAsk({ qa_enabled: true }, 0, false)).toBe(false);
    expect(qaCanAsk({ ...s, qa_enabled: false }, at(open), true)).toBe(false);
    expect(qaCanAsk(undefined, 0, true)).toBe(false);
  });
  it('knows when the next boundary comes', () => {
    const s = { qa_opens_at: open, qa_closes_at: close };
    expect(nextBoundary(s, at(open) - 1000)).toBe(1000);
    expect(nextBoundary(s, at(open))).toBe(at(close) - at(open));
    expect(nextBoundary(s, at(close))).toBeNull();
    expect(nextBoundary({}, 0)).toBeNull();
  });
  it('writes the status in the reader’s language and time zone', () => {
    const s = { qa_enabled: true, qa_opens_at: open, qa_closes_at: close };
    const until = qaStatus(s, at(open), 'sv', 'Europe/Stockholm');
    expect(until?.key).toBe('qa.status.openUntil');
    expect(until?.params?.when).toContain('18:00');
    const en = qaStatus(s, at(open), 'en', 'America/New_York');
    // English is en-GB: a 24-hour clock, not "12:00 PM".
    expect(en?.params?.when).toMatch(/12:00/);
    expect(en?.params?.when).not.toMatch(/AM|PM/);
    expect(qaStatus(s, at(open) - 1, 'fi', 'Europe/Helsinki')?.key).toBe('qa.status.opens');
    expect(qaStatus(s, at(close), 'en')?.key).toBe('qa.status.closed');
    expect(qaStatus({ qa_opens_at: open }, at(open), 'en')?.key).toBe('qa.status.open');
    expect(qaStatus({}, 0, 'en')).toBeNull();
    expect(formatWhen(undefined, 'en')).toBe('');
    expect(formatWhen(open, 'en', 'Not/AZone')).toBe('2026-12-10T08:00:00.000Z');
  });
  it('round-trips datetime-local values', () => {
    const v = toLocalInput(open);
    expect(v).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/);
    expect(fromLocalInput(v)).toBe(open);
    expect(fromLocalInput('')).toBe('');
    expect(fromLocalInput('tomorrow')).toBe('');
    expect(toLocalInput('')).toBe('');
  });
});

const qs: QuestionView[] = [
  { id: 'a', body: 'Budget for security?', status: 'visible', votes: 3, created_at: 1, labels: ['sec'], assignee: 'u1' },
  { id: 'b', body: 'Hiring', status: 'answered', votes: 1, created_at: 2, merged: [{ id: 'c', body: 'Recruiting plans', status: 'visible', votes: 1, created_at: 3, merged_at: 4 }] },
  { id: 'd', body: 'Spam', status: 'hidden', votes: 0, created_at: 5, followup: 'wont_answer' },
  { id: 'e', body: 'Roadmap', status: 'pending', votes: 0, created_at: 6, followup: 'in_progress', labels: ['prod'] },
];

describe('moderation helpers', () => {
  it('filters by label, assignee, status, follow-up and text', () => {
    const ids = (f: Parameters<typeof filterQuestions>[1]) => filterQuestions(qs, f).map((q) => q.id);
    expect(ids({})).toEqual(['a', 'b', 'd', 'e']);
    expect(ids({ label: 'sec' })).toEqual(['a']);
    expect(ids({ assignee: 'u1' })).toEqual(['a']);
    expect(ids({ assignee: 'none' })).toEqual(['b', 'd', 'e']);
    expect(ids({ status: 'pending' })).toEqual(['e']);
    expect(ids({ followup: 'answered' })).toEqual(['b']);
    expect(ids({ followup: 'open' })).toEqual(['a']);
    expect(ids({ text: 'RECRUIT' })).toEqual(['b']);
  });
  it('derives the follow-up status and counts it', () => {
    expect(followupOf({ status: 'answered' })).toBe('answered');
    expect(followupOf({ status: 'visible' })).toBe('open');
    expect(followupOf({ status: 'answered', followup: 'wont_answer' })).toBe('wont_answer');
    expect(followupCounts(qs)).toEqual({ open: 1, in_progress: 1, answered: 1, wont_answer: 0 });
  });
  it('shows only public replies to an audience', () => {
    const r = publicReplies([
      { id: '1', body: 'pub', created_at: 1 },
      { id: '2', body: 'note', visibility: 'private', created_at: 2 },
      { id: '3', body: 'ans', visibility: 'public', created_at: 3 },
    ]);
    expect(r.map((x) => x.id)).toEqual(['1', '3']);
    expect(publicReplies(undefined)).toEqual([]);
  });
  it('lists labels in the presentation order', () => {
    const labels = [
      { id: 'prod', name: 'Product', color: 'blue', bg: '#fff', fg: '#000' },
      { id: 'sec', name: 'Security', color: 'red', bg: '#fff', fg: '#000' },
    ];
    expect(labelsOf({ ...qs[0], labels: ['sec', 'prod'] }, labels).map((l) => l.id)).toEqual(['prod', 'sec']);
    expect(labelsOf(qs[1], undefined)).toEqual([]);
  });
});
