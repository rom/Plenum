import { describe, expect, it } from 'vitest';
import { activityKey, activityKinds, activityMessage, cohostBase, cohostHeaders, cohostPanels, presentNames, recentActivity, slideTakesModeration } from '../src/lib/cohost';
import en from '../src/i18n/en.json';
import type { CohostActivity } from '../src/lib/types';

const act = (kind: string, count = 1, at = 1, user_id = 'u1', name = 'Anna'): CohostActivity => ({ user_id, name, kind, count, at });

describe('co-host activity line', () => {
  it('names each kind with plural forms in the messages', () => {
    const dict = en as Record<string, string>;
    for (const k of [...activityKinds, 'other']) {
      expect(dict['cohost.act.' + k + '.one'], k).toBeTruthy();
      expect(dict['cohost.act.' + k + '.other'], k).toContain('{count}');
    }
    expect(activityMessage(act('replies_approved', 3))).toEqual({ key: 'cohost.act.replies_approved', params: { name: 'Anna', count: 3 } });
    expect(activityMessage(act('from_the_future')).key).toBe('cohost.act.other');
    expect(activityMessage(act('slide', 1, 1, 'u', '')).params.name).toBe('—');
  });

  it('keys the newest entry so merged counts are announced again', () => {
    expect(activityKey(undefined)).toBe('');
    expect(activityKey([])).toBe('');
    const a = activityKey([act('slide'), act('followup', 1, 5)]);
    expect(a).toBe('u1|followup|1|5');
    expect(activityKey([act('slide'), act('followup', 2, 6)])).not.toBe(a);
  });

  it('lists recent entries newest first', () => {
    const list = [1, 2, 3, 4, 5, 6, 7].map((i) => act('slide', 1, i));
    expect(recentActivity(list).map((a) => a.at)).toEqual([7, 6, 5, 4, 3]);
    expect(recentActivity(list, 2).map((a) => a.at)).toEqual([7, 6]);
    expect(recentActivity(undefined)).toEqual([]);
  });
});

describe('co-host presence and console', () => {
  it('names the other co-hosts', () => {
    const list = [{ id: 'a', name: 'Anna', since: 1 }, { id: 'b', name: '', since: 2 }];
    expect(presentNames(list)).toEqual(['Anna', '—']);
    expect(presentNames(list, 'a')).toEqual(['—']);
    expect(presentNames(undefined, 'a')).toEqual([]);
  });

  it('shows only the panels the capabilities allow', () => {
    const all = { replies: true, qa: true, followup: true, slides: true };
    expect(cohostPanels(all, 'open_text')).toEqual(['replies', 'qa', 'slides']);
    expect(cohostPanels(all, 'multiple_choice')).toEqual(['qa', 'slides']);
    expect(cohostPanels({ ...all, qa: false, slides: false }, 'word_cloud')).toEqual(['replies']);
    expect(cohostPanels({ replies: false, qa: false, followup: true, slides: false }, 'open_text')).toEqual([]);
    expect(cohostPanels(undefined, 'open_text')).toEqual([]);
    for (const s of ['open_text', 'quadrant_notes', 'prediction', 'word_cloud']) expect(slideTakesModeration(s)).toBe(true);
    expect(slideTakesModeration(undefined)).toBe(false);
  });

  it('builds the endpoints and the console marker', () => {
    expect(cohostBase('a b')).toBe('/api/v1/presentations/a%20b/cohost');
    expect(cohostHeaders).toEqual({ 'X-Plenum-Console': 'cohost' });
  });
});
