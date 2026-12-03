import { describe, expect, it } from 'vitest';
import {
  analyticsURL,
  buildSpec,
  canRepeat,
  canRestore,
  canSkip,
  countdownParts,
  crossedMilestone,
  emptyForm,
  formError,
  formFromSpec,
  formatCountdown,
  formatIn,
  icsURL,
  localInput,
  milestoneText,
  MILESTONES,
  nextHourInput,
  occurrencePair,
  parseEmails,
  parseUnsubscribeHash,
  plausibleEmail,
  scheduleURL,
  timezones,
  upcoming,
  weekdayNames,
  type ScheduleSpec,
} from '../src/lib/schedule';
import { match, needsAuth } from '../src/lib/router';
import en from '../src/i18n/en.json';
import sv from '../src/i18n/sv.json';
import nb from '../src/i18n/nb.json';
import da from '../src/i18n/da.json';
import fi from '../src/i18n/fi.json';

const NOW = Date.UTC(2026, 11, 3, 9, 20); // 2026-12-03 09:20 UTC

describe('schedule form', () => {
  it('defaults to the next full hour in the chosen zone', () => {
    const f = emptyForm(NOW, 'Europe/Stockholm');
    expect(f.mode).toBe('at');
    expect(f.at).toBe('2026-12-03T11:00');
    expect(nextHourInput(Date.UTC(2026, 11, 3, 9, 59, 30), 'UTC')).toBe('2026-12-03T11:00');
    expect(localInput(Date.UTC(2026, 6, 1, 12, 0), 'Europe/Helsinki')).toBe('2026-07-01T15:00');
  });

  it('builds an absolute single start with an end', () => {
    const f = emptyForm(NOW, 'UTC');
    f.at = '2026-12-24T10:00';
    f.close = 'end_at';
    f.endAt = '2026-12-24T12:00';
    f.label = '  Christmas ';
    f.reminder = 30;
    expect(formError(f)).toBeNull();
    expect(buildSpec(f)).toEqual({
      timezone: 'UTC',
      start: { kind: 'absolute', at: '2026-12-24T10:00' },
      end_at: '2026-12-24T12:00',
      reminder_minutes: 30,
      label: 'Christmas',
    });
  });

  it('builds a weekly recurrence in weekday order', () => {
    const f = emptyForm(NOW, 'Europe/Oslo');
    f.repeat = 'weekly';
    f.interval = 2;
    f.weekdays = ['FR', 'MO'];
    f.repeatEnd = 'count';
    f.count = 6;
    f.close = 'duration';
    f.duration = 45;
    f.autoStart = true;
    f.catchUp = 'late';
    const spec = buildSpec(f);
    expect(spec.recurrence).toEqual({ freq: 'weekly', interval: 2, weekdays: ['MO', 'FR'], count: 6 });
    expect(spec.duration_minutes).toBe(45);
    expect(spec.auto_start).toBe(true);
    expect(spec.catch_up).toBe('late');
    // A repeating start cannot have an absolute end.
    f.close = 'end_at';
    f.endAt = '2026-12-24T12:00';
    expect(buildSpec(f).end_at).toBeUndefined();
  });

  it('builds relative starts', () => {
    const f = emptyForm(NOW, 'UTC');
    f.mode = 'delay';
    f.delay = 15;
    f.repeat = 'daily';
    f.repeatEnd = 'until';
    f.until = '2027-01-10';
    expect(buildSpec(f)).toEqual({ timezone: 'UTC', start: { kind: 'relative', anchor: 'saved', offset_minutes: 15 }, recurrence: { freq: 'daily', until: '2027-01-10' } });
    f.mode = 'occurrence';
    f.presentation = 'p1';
    f.offset = -10;
    expect(canRepeat(f)).toBe(false);
    expect(buildSpec(f)).toEqual({ timezone: 'UTC', start: { kind: 'relative', anchor: 'occurrence', offset_minutes: -10, presentation: 'p1' } });
    f.mode = 'session_end';
    expect(formError(f)).toBe('schedule.err.offset');
    f.offset = 5;
    expect(formError(f)).toBeNull();
    expect(buildSpec(f).start).toEqual({ kind: 'relative', anchor: 'session_end', offset_minutes: 5, presentation: 'p1' });
  });

  it('round-trips stored definitions', () => {
    const specs: ScheduleSpec[] = [
      { timezone: 'Europe/Stockholm', start: { kind: 'absolute', at: '2027-03-28T02:30' }, recurrence: { freq: 'weekly', weekdays: ['SU'], count: 4 }, duration_minutes: 30, label: 'Week' },
      { timezone: 'UTC', start: { kind: 'absolute', at: '2027-01-01T09:00' }, end_at: '2027-01-01T10:00', auto_start: true, reminder_minutes: 60, catch_up: 'skip' },
      { timezone: 'UTC', start: { kind: 'relative', anchor: 'occurrence', offset_minutes: 15, presentation: 'x' } },
      { timezone: 'UTC', start: { kind: 'absolute', at: '2027-01-01T09:00' }, recurrence: { freq: 'monthly', interval: 3, until: '2027-12-31' } },
    ];
    for (const s of specs) expect(buildSpec(formFromSpec(s, NOW))).toEqual(s);
    const saved = formFromSpec({ timezone: 'UTC', start: { kind: 'relative', anchor: 'saved', offset_minutes: 20 } }, NOW);
    expect(saved.mode).toBe('delay');
    expect(saved.delay).toBe(20);
    expect(formFromSpec({ timezone: 'UTC', start: { kind: 'relative', anchor: 'session_end', presentation: 'y' } }, NOW).mode).toBe('session_end');
    expect(formFromSpec({ timezone: '', start: { kind: 'absolute' } }, NOW).timezone).not.toBe('');
  });

  it('reports the first problem', () => {
    const f = emptyForm(NOW, 'UTC');
    const bad = (patch: Partial<typeof f>, key: string) => expect(formError({ ...f, ...patch })).toBe(key);
    bad({ timezone: '' }, 'schedule.err.timezone');
    bad({ at: '2026-12-24' }, 'schedule.err.at');
    bad({ mode: 'delay', delay: -1 }, 'schedule.err.delay');
    bad({ mode: 'delay', delay: 1.5 }, 'schedule.err.delay');
    bad({ mode: 'occurrence' }, 'schedule.err.presentation');
    bad({ mode: 'occurrence', presentation: 'p', offset: 99999 }, 'schedule.err.offset');
    bad({ repeat: 'daily', interval: 0 }, 'schedule.err.interval');
    bad({ repeat: 'daily', repeatEnd: 'count', count: 1001 }, 'schedule.err.count');
    bad({ repeat: 'daily', repeatEnd: 'until', until: '' }, 'schedule.err.until');
    bad({ close: 'duration', duration: 0 }, 'schedule.err.duration');
    bad({ close: 'end_at', endAt: '' }, 'schedule.err.endAt');
    bad({ close: 'end_at', endAt: f.at }, 'schedule.err.endBefore');
    bad({ reminder: -5 }, 'schedule.err.reminder');
    bad({ label: 'x'.repeat(81) }, 'schedule.err.label');
    // An end time is ignored once the start repeats.
    expect(formError({ ...f, repeat: 'daily', close: 'end_at', endAt: '' })).toBeNull();
  });
});

describe('schedule helpers', () => {
  it('lists time zones including the stored one', () => {
    const z = timezones('Mars/Olympus');
    expect(z).toContain('UTC');
    expect(z).toContain('Mars/Olympus');
    expect([...z].sort()).toEqual(z);
  });

  it('parses recipient lists', () => {
    expect(parseEmails('A@x.se, b@y.no;\n<c@z.fi>  a@x.se')).toEqual(['a@x.se', 'b@y.no', 'c@z.fi']);
    expect(parseEmails('  ')).toEqual([]);
    expect(plausibleEmail('a@x.se')).toBe(true);
    expect(plausibleEmail('nope')).toBe(false);
    expect(plausibleEmail('a@b')).toBe(false);
  });

  it('builds URLs', () => {
    expect(scheduleURL('p 1', '/pause')).toBe('/api/v1/presentations/p%201/schedule/pause');
    expect(icsURL('p')).toBe('/api/v1/presentations/p/schedule/calendar.ics');
    expect(icsURL('p', 1765000000000)).toBe('/api/v1/presentations/p/schedule/calendar.ics?occurrence=1765000000000');
    expect(analyticsURL('p', 's/1')).toBe('/analytics/p?session=s%2F1');
  });

  it('knows which starts can be skipped or restored', () => {
    expect(canSkip({ key: 1, starts_at: NOW + 1, status: 'scheduled' })).toBe(true);
    expect(canSkip({ key: 1, starts_at: NOW + 1, status: 'open' })).toBe(false);
    expect(canRestore({ key: 1, starts_at: NOW + 1, status: 'skipped' }, NOW)).toBe(true);
    expect(canRestore({ key: 1, starts_at: NOW - 1, status: 'skipped' }, NOW)).toBe(false);
  });

  it('formats in the schedule zone and names weekdays', () => {
    expect(formatIn(Date.UTC(2026, 11, 24, 9, 0), 'en', 'Europe/Stockholm')).toContain('10:00');
    expect(formatIn(0, 'en', 'Not/AZone')).toBe('1970-01-01T00:00:00.000Z');
    expect(weekdayNames('en')[0]).toBe('Monday');
    expect(weekdayNames('sv')[6].toLowerCase()).toBe('söndag');
  });

  it('reads unsubscribe tokens from the fragment only', () => {
    expect(parseUnsubscribeHash('#t=abc123.' + 'x'.repeat(43))).toBe('abc123.' + 'x'.repeat(43));
    expect(parseUnsubscribeHash('#t=bad')).toBeNull();
    expect(parseUnsubscribeHash('')).toBeNull();
    expect(match('/unsubscribe')).toEqual({ name: 'unsubscribe', params: {} });
    expect(needsAuth('unsubscribe')).toBe(false);
  });

  it('lists upcoming starts soonest first', () => {
    const list = [
      { id: 'a', next: { starts_at: 30, status: 'upcoming' as const } },
      { id: 'b' },
      { id: 'c', next: { starts_at: 10, status: 'open' as const } },
      { id: 'd', archived: true, next: { starts_at: 5, status: 'upcoming' as const } },
    ];
    expect(upcoming(list).map((p) => p.id)).toEqual(['c', 'a']);
    expect(upcoming(list, 1).map((p) => p.id)).toEqual(['c']);
  });

  it('pairs an occurrence with the one before for analytics', () => {
    const s = [{ id: 'a' }, { id: 'b' }];
    expect(occurrencePair(s, 'b')).toEqual(['session:a', 'session:b']);
    expect(occurrencePair(s, 'a')).toEqual(['session:a', 'session:a']);
    expect(occurrencePair(s, 'z')).toBeNull();
  });
});

describe('countdown', () => {
  it('splits and formats time left', () => {
    expect(countdownParts(-5)).toEqual({ days: 0, hours: 0, minutes: 0, seconds: 0 });
    expect(countdownParts(90_061_500)).toEqual({ days: 1, hours: 1, minutes: 1, seconds: 2 });
    expect(formatCountdown(65_000)).toBe('01:05');
    expect(formatCountdown(3_725_000)).toBe('01:02:05');
    expect(formatCountdown(2 * 86_400_000 + 5_000, 'pv')).toBe('2 pv 00:00:05');
  });

  it('announces only when crossing milestones', () => {
    expect(crossedMilestone(undefined, 3600)).toBeNull();
    expect(crossedMilestone(3601, 3600)).toBe(3600);
    expect(crossedMilestone(3600, 3599)).toBeNull();
    expect(crossedMilestone(61, 60)).toBe(60);
    expect(crossedMilestone(1, 0)).toBe(0);
    expect(crossedMilestone(5, 6)).toBeNull();
    // A jump (the tab slept) announces the latest milestone passed.
    expect(crossedMilestone(4000, 20)).toBe(30);
    let said = 0;
    for (let s = 700, prev: number | undefined; s >= 0; s--) {
      if (crossedMilestone(prev, s) !== null) said++;
      prev = s;
    }
    expect(said).toBe(MILESTONES.filter((m) => m < 700).length);
  });

  it('has texts for every milestone in every language', () => {
    for (const m of MILESTONES) {
      const { key, params } = milestoneText(m);
      for (const d of [en, sv, nb, da, fi] as Record<string, string>[]) {
        const k = m === 0 ? key : `${key}.${params.count === 1 ? 'one' : 'other'}`;
        expect(d[k], k).toBeTruthy();
      }
    }
  });
});
