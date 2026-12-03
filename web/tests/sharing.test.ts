import { describe, expect, it } from 'vitest';
import { isShareRole, looksLikeEmail, moderatorLink, moveActive, parseResetHash, personLabel, rolesFor, searchReady, shareAllows, shareRoles } from '../src/lib/sharing';

const tok = 'A'.repeat(16) + '.' + 'b_-'.repeat(14) + 'c';

describe('share roles', () => {
  it('maps roles to actions like the server', () => {
    expect(shareAllows('viewer', 'results')).toBe(true);
    expect(shareAllows('viewer', 'write')).toBe(false);
    expect(shareAllows('editor', 'present')).toBe(true);
    expect(shareAllows('editor', 'share')).toBe(false);
    expect(shareAllows('editor', 'delete')).toBe(false);
    expect(shareAllows('co-owner', 'share')).toBe(true);
    expect(shareAllows('co-owner', 'delete')).toBe(true);
    expect(shareAllows(undefined, 'read')).toBe(false);
    expect(shareAllows('owner', 'read')).toBe(false);
    expect(shareAllows('moderator', 'moderate')).toBe(true);
    expect(shareAllows('moderator', 'results')).toBe(true);
    for (const a of ['write', 'present', 'delete', 'share'] as const) expect(shareAllows('moderator', a)).toBe(false);
    expect(shareAllows('viewer', 'moderate')).toBe(false);
    expect(shareAllows('editor', 'moderate')).toBe(true);
  });
  it('orders roles so each can do what the previous could', () => {
    for (let i = 1; i < shareRoles.length; i++) {
      for (const a of ['read', 'results', 'moderate', 'write', 'present', 'delete', 'share'] as const) {
        if (shareAllows(shareRoles[i - 1], a)) expect(shareAllows(shareRoles[i], a)).toBe(true);
      }
    }
    expect(moderatorLink('https://x.se/', 'ab12')).toBe('https://x.se/moderate/ab12');
  });
  it('validates role names', () => {
    for (const r of shareRoles) expect(isShareRole(r)).toBe(true);
    for (const r of ['', 'Viewer', 'admin', 1, null]) expect(isShareRole(r)).toBe(false);
  });
  it('offers only viewer to analysts', () => {
    expect(rolesFor('analyst')).toEqual(['viewer']);
    expect(rolesFor('presenter')).toEqual(shareRoles);
    expect(rolesFor(undefined)).toEqual(shareRoles);
  });
});

describe('colleague search', () => {
  it('needs three characters in prefix mode', () => {
    expect(searchReady('an')).toBe(false);
    expect(searchReady('  an  ')).toBe(false);
    expect(searchReady('ann')).toBe(true);
    expect(searchReady('åsa')).toBe(true);
    expect(searchReady('a'.repeat(321))).toBe(false);
  });
  it('needs a full address in exact mode', () => {
    expect(searchReady('ann', 'exact')).toBe(false);
    expect(searchReady('ann@x.se', 'exact')).toBe(true);
    expect(looksLikeEmail('a b@x.se')).toBe(false);
    expect(looksLikeEmail('a@b@c')).toBe(false);
    expect(looksLikeEmail('<a@b.se>')).toBe(false);
  });
  it('moves through suggestions with the keyboard', () => {
    expect(moveActive(-1, 3, 'ArrowDown')).toBe(0);
    expect(moveActive(2, 3, 'ArrowDown')).toBe(0);
    expect(moveActive(0, 3, 'ArrowUp')).toBe(2);
    expect(moveActive(1, 3, 'ArrowUp')).toBe(0);
    expect(moveActive(1, 3, 'Home')).toBe(0);
    expect(moveActive(0, 3, 'End')).toBe(2);
    expect(moveActive(1, 3, 'x')).toBe(1);
    expect(moveActive(0, 0, 'ArrowDown')).toBe(-1);
  });
  it('labels people', () => {
    expect(personLabel({ name: 'Ann', email: 'ann@x.se' })).toBe('Ann (ann@x.se)');
    expect(personLabel({ name: 'ann@x.se', email: 'ann@x.se' })).toBe('ann@x.se');
    expect(personLabel({ email: 'ann@x.se' })).toBe('ann@x.se');
    expect(personLabel({ name: ' Ann ' })).toBe('Ann');
    expect(personLabel({})).toBe('');
  });
});

describe('reset links', () => {
  it('parses reset and invitation fragments', () => {
    expect(parseResetHash('#token=' + tok)).toEqual({ token: tok, invite: false });
    expect(parseResetHash('#invite=1&token=' + tok)).toEqual({ token: tok, invite: true });
    expect(parseResetHash('token=' + tok)).toEqual({ token: tok, invite: false });
  });
  it('rejects malformed tokens', () => {
    for (const h of ['', '#', '#token=', '#token=abc', '#token=' + tok + 'x', '#token=' + tok.replace('.', '!'), '#token=%3Cscript%3E', '#tok=' + tok]) {
      expect(parseResetHash(h)).toBeNull();
    }
  });
});
