import { describe, expect, it } from 'vitest';
import { cohostCaps, defaultCohostCaps, groupShareRoles, isCohostCap, shareAllows, shareRoles, toggleCap } from '../src/lib/sharing';

describe('co-host role', () => {
  it('sits between viewer and moderator and never edits', () => {
    expect(shareRoles.indexOf('co-host')).toBe(1);
    expect(shareAllows('co-host', 'read')).toBe(true);
    expect(shareAllows('co-host', 'cohost')).toBe(true);
    for (const a of ['write', 'present', 'delete', 'share', 'moderate'] as const) expect(shareAllows('co-host', a)).toBe(false);
    expect(shareAllows('viewer', 'cohost')).toBe(false);
    expect(shareAllows('moderator', 'cohost')).toBe(true);
    for (let i = 1; i < shareRoles.length; i++) {
      if (shareAllows(shareRoles[i - 1], 'cohost')) expect(shareAllows(shareRoles[i], 'cohost')).toBe(true);
    }
  });
  it('is not offered for groups', () => {
    expect(groupShareRoles).not.toContain('co-host');
    expect(groupShareRoles).toEqual(shareRoles.filter((r) => r !== 'co-host'));
  });
});

describe('co-host capabilities', () => {
  it('leaves slide control off by default', () => {
    expect(defaultCohostCaps).toEqual(['replies', 'qa', 'followup']);
    expect(cohostCaps).toContain('slides');
  });
  it('toggles in display order without repeats or unknown names', () => {
    expect(toggleCap(['qa'], 'replies', true)).toEqual(['replies', 'qa']);
    expect(toggleCap(['qa', 'replies'], 'qa', false)).toEqual(['replies']);
    expect(toggleCap(['qa', 'qa', 'bogus'], 'qa', true)).toEqual(['qa']);
    expect(toggleCap(undefined, 'slides', true)).toEqual(['slides']);
    expect(toggleCap([], 'slides', false)).toEqual([]);
  });
  it('recognises capability names', () => {
    for (const c of cohostCaps) expect(isCohostCap(c)).toBe(true);
    for (const c of ['', 'QA', 'delete', 1, null]) expect(isCohostCap(c)).toBe(false);
  });
});
