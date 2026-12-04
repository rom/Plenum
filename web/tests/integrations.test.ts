import { describe, expect, it } from 'vitest';
import {
  downloadsFor,
  fixMessage,
  flagOf,
  googleTarget,
  groupKey,
  isGoogleSlidesLink,
  linksFor,
  nextTab,
  readGoogleReturn,
  testMessage,
  USE_IN_STEPS,
  USE_IN_TABS,
  useInStatus,
  worst,
} from '../src/lib/integrations';
import type { EmbedLink } from '../src/lib/types';

const now = Date.UTC(2026, 11, 3);
const link: EmbedLink = { url: 'https://p.example/embed#x', token: 'x', expires_at: now + 30 * 86400_000, code: '123456', participant_url: 'https://p.example/embed/j/123456' };

describe('use in panel', () => {
  it('has steps, links and downloads for every tab', () => {
    for (const tab of USE_IN_TABS) {
      expect(USE_IN_STEPS[tab]).toBeGreaterThan(1);
      expect(linksFor(tab).length).toBeGreaterThan(0);
    }
    expect(flagOf('google-slides')).toBe('google_slides');
    expect(flagOf('teams')).toBe('teams');
    expect(downloadsFor('powerpoint')[0].url).toBe('/integrations/powerpoint/manifest.xml');
    expect(downloadsFor('teams')[0].file).toBe('plenum-teams.zip');
    expect(downloadsFor('google-slides')[0].url).toContain('google-slides');
    expect(downloadsFor('zoom')).toEqual([]);
  });

  it('reports the status line', () => {
    expect(useInStatus('teams', { teams: false }, link, 'ready', now)).toEqual({ kind: 'off' });
    expect(useInStatus('teams', { embed: false, teams: true }, null, 'error', now)).toEqual({ kind: 'embedOff' });
    // The Google Slides add-on needs no embed link.
    expect(useInStatus('google-slides', { embed: false }, null, 'error', now).kind).toBe('valid');
    expect(useInStatus('google-slides', {}, null, 'loading', now).kind).toBe('valid');
    expect(useInStatus('zoom', {}, link, 'revoked', now)).toEqual({ kind: 'revoked' });
    expect(useInStatus('zoom', {}, null, 'error', now)).toEqual({ kind: 'error' });
    expect(useInStatus('zoom', undefined, null, 'ready', now)).toEqual({ kind: 'loading' });
    expect(useInStatus('powerpoint', {}, link, 'ready', now)).toEqual({ kind: 'valid', until: link.expires_at, soon: false });
    expect(useInStatus('powerpoint', {}, { ...link, expires_at: now + 3600_000 }, 'ready', now)).toMatchObject({ soon: true });
  });

  it('moves between tabs with the keyboard', () => {
    expect(nextTab(USE_IN_TABS, 'powerpoint', 'ArrowRight')).toBe('google-slides');
    expect(nextTab(USE_IN_TABS, 'zoom', 'ArrowRight')).toBe('powerpoint');
    expect(nextTab(USE_IN_TABS, 'powerpoint', 'ArrowLeft')).toBe('zoom');
    expect(nextTab(USE_IN_TABS, 'teams', 'ArrowUp')).toBe('google-slides');
    expect(nextTab(USE_IN_TABS, 'teams', 'ArrowDown')).toBe('zoom');
    expect(nextTab(USE_IN_TABS, 'teams', 'Home')).toBe('powerpoint');
    expect(nextTab(USE_IN_TABS, 'teams', 'End')).toBe('zoom');
    expect(nextTab(USE_IN_TABS, 'teams', 'Enter')).toBe(null);
  });
});

describe('set-up checks', () => {
  it('names groups and finds the worst status', () => {
    expect(groupKey('general')).toBe('integrations.host');
    expect(groupKey('lti')).toBe('lti.admin.tab');
    expect(groupKey('teams')).toBe('integrations.teams');
    const c = (status: 'pass' | 'warn' | 'fail') => ({ id: 'x', status, doc: '' });
    expect(worst([c('pass'), c('warn')])).toBe('warn');
    expect(worst([c('warn'), c('fail'), c('pass')])).toBe('fail');
    expect(worst([])).toBe('pass');
  });

  it('describes test results', () => {
    expect(testMessage({ status: 'pass' })).toEqual({ key: 'check.test.pass', params: {} });
    expect(testMessage({ status: 'fail', detail: 'HTTP 502' })).toEqual({ key: 'check.test.http', params: { status: '502' } });
    expect(testMessage({ status: 'warn', detail: 'clock_skew' }).key).toBe('check.test.clock_skew');
    expect(testMessage({ status: 'fail', detail: 'invalid_client' }).key).toBe('check.test.invalid_client');
    expect(testMessage({ status: 'fail', detail: 'unreachable' }).key).toBe('check.test.unreachable');
    expect(testMessage({ status: 'fail', detail: '<script>' }).key).toBe('check.test.failed');
    expect(testMessage({ status: 'fail' }).key).toBe('check.test.failed');
  });
  it('maps a failing check to its fix message', () => {
    expect(fixMessage({ id: 'hsts', status: 'warn', doc: '' })).toEqual({ key: 'check.hsts.fix', params: { detail: '' } });
    expect(fixMessage({ id: 'tls_cert', status: 'warn', doc: '', detail: '12' })).toEqual({ key: 'check.tls_cert.fix', params: { detail: '12' } });
    expect(fixMessage({ id: 'tls_cert', status: 'warn', doc: '', detail: 'tls: private key does not match public key', fix: 'not_loaded', params: { days: '40' } })).toEqual({
      key: 'check.tls_cert.not_loaded',
      params: { days: '40', detail: 'tls: private key does not match public key' },
    });
    expect(fixMessage({ id: 'tls_cert', status: 'fail', doc: '', detail: 'unreadable', fix: 'unreadable' }).key).toBe('check.tls_cert.unreadable');
    // A detail in params cannot replace the check's own detail; odd fix names fall back.
    expect(fixMessage({ id: 'x', status: 'fail', doc: '', detail: 'd', params: { detail: 'other' } }).params.detail).toBe('d');
    expect(fixMessage({ id: 'x', status: 'fail', doc: '', fix: '../evil' }).key).toBe('check.x.fix');
  });
});

describe('google import', () => {
  const id = '1AbC-dEf_GhIjKlMnOp';
  it('recognises Google Slides links', () => {
    for (const ok of [id, `https://docs.google.com/presentation/d/${id}/edit#slide=id.p`, `https://docs.google.com/presentation/u/0/d/${id}`,
      `https://drive.google.com/file/d/${id}/view`, `https://drive.google.com/open?id=${id}`, `  ${id}  `]) {
      expect(isGoogleSlidesLink(ok)).toBe(true);
    }
    for (const bad of ['', 'short', `http://docs.google.com/presentation/d/${id}`, `https://evil.example/presentation/d/${id}`,
      `https://docs.google.com/spreadsheets/d/${id}`, `https://u:p@docs.google.com/presentation/d/${id}`, 'https://drive.google.com/open?id=x',
      `https://example.com/?id=${id}`, 'javascript:alert(1)']) {
      expect(isGoogleSlidesLink(bad)).toBe(false);
    }
  });

  it('reads what Google sends back', () => {
    const st = 'AbCdEfGhIjKlMnOpQrStUv0123456789';
    expect(readGoogleReturn(`?state=${st}&code=4/abc&scope=x`)).toEqual({ kind: 'callback', state: st, code: '4/abc' });
    expect(readGoogleReturn(`?state=${st}&error=access_denied`)).toEqual({ kind: 'denied', state: st, error: 'access_denied' });
    expect(readGoogleReturn(`?state=${st}`)).toEqual({ kind: 'none' });
    expect(readGoogleReturn(`?state=${st}&code=` + 'x'.repeat(3000))).toEqual({ kind: 'none' });
    expect(readGoogleReturn('?state=<script>&code=x')).toEqual({ kind: 'none' });
    expect(readGoogleReturn('')).toEqual({ kind: 'none' });
    // Google Drive's "Open with" request.
    const open = encodeURIComponent(JSON.stringify({ ids: [id], action: 'open', userId: '1' }));
    expect(readGoogleReturn('?state=' + open)).toEqual({ kind: 'open', fileId: id });
    const exp = encodeURIComponent(JSON.stringify({ exportIds: [id], action: 'open' }));
    expect(readGoogleReturn('?state=' + exp)).toEqual({ kind: 'open', fileId: id });
    for (const bad of [{ ids: ['../x'], action: 'open' }, { ids: [id], action: 'create' }, { ids: 'x', action: 'open' }, { action: 'open' }]) {
      expect(readGoogleReturn('?state=' + encodeURIComponent(JSON.stringify(bad)))).toEqual({ kind: 'none' });
    }
    expect(readGoogleReturn('?state=' + encodeURIComponent('{bad json'))).toEqual({ kind: 'none' });
  });

  it('remembers where to go afterwards', () => {
    expect(googleTarget('present')).toBe('present');
    expect(googleTarget('edit')).toBe('edit');
    expect(googleTarget(null)).toBe('edit');
    expect(googleTarget('javascript:')).toBe('edit');
  });
});
