import { describe, expect, it } from 'vitest';
import en from '../src/i18n/en.json';
import {
  applyPreset,
  canSendGrades,
  deepLinkForm,
  emptyPlatformForm,
  gradeReasonKey,
  gradeRetrying,
  gradeStatusKey,
  lines,
  LTI_ERRORS,
  ltiErrorKey,
  parseLtiFragment,
  percent,
  PLATFORM_PRESETS,
  platformBody,
  platformToForm,
  presetNeedsBase,
  type LtiPlatform,
  type LtiStatus,
} from '../src/lib/lti';

const dict = en as Record<string, string>;

describe('launch fragment', () => {
  it('parses tickets, hand-offs, relogin and errors', () => {
    expect(parseLtiFragment('#t=abc.def')).toEqual({ kind: 'ticket', ticket: 'abc.def' });
    expect(parseLtiFragment('h=x%2By')).toEqual({ kind: 'handoff', ticket: 'x+y' });
    expect(parseLtiFragment('#relogin=r1')).toEqual({ kind: 'relogin', ticket: 'r1' });
    expect(parseLtiFragment('#error=replay&t=x')).toEqual({ kind: 'error', code: 'replay' });
    expect(parseLtiFragment('#error=' + 'x'.repeat(100))).toEqual({ kind: 'error', code: 'x'.repeat(40) });
    expect(parseLtiFragment('')).toEqual({ kind: 'none' });
    expect(parseLtiFragment('#t=')).toEqual({ kind: 'none' });
  });
  it('maps every error code to a translated text', () => {
    for (const c of LTI_ERRORS) expect(dict[ltiErrorKey(c)], c).toBeTruthy();
    expect(ltiErrorKey('<script>')).toBe('lti.error.other');
    expect(dict['lti.error.other']).toBeTruthy();
  });
});

describe('platform form', () => {
  it('round-trips a platform and normalises lists', () => {
    const p: LtiPlatform = {
      id: 'p1',
      name: 'Moodle',
      issuer: 'https://moodle.example',
      client_id: 'c1',
      deployments: ['1', '2'],
      auth_url: 'https://moodle.example/mod/lti/auth.php',
      jwks_url: 'https://moodle.example/mod/lti/certs.php',
      token_url: 'https://moodle.example/mod/lti/token.php',
      frame_origins: ['https://a.example'],
      store_pii: true,
      link_by_email: false,
      nrps: true,
      instructor_access: 'viewer',
      enabled: false,
      created_at: 1,
      updated_at: 2,
    };
    const f = platformToForm(p);
    expect(f.deployments).toBe('1\n2');
    f.deployments = ' 1 \n\n2, 3\n1';
    f.name = '  Moodle ';
    const b = platformBody(f);
    expect(b.deployments).toEqual(['1', '2', '3']);
    expect(b.name).toBe('Moodle');
    expect(b.frame_origins).toEqual(['https://a.example']);
    expect(b).toMatchObject({ store_pii: true, nrps: true, instructor_access: 'viewer', enabled: false, token_audience: '' });
    expect(platformToForm({ ...p, instructor_access: '' as never, deployments: null as never, frame_origins: undefined }).instructor_access).toBe('editor');
    expect(lines('')).toEqual([]);
  });
  it('fills endpoints from presets', () => {
    const moodle = PLATFORM_PRESETS.find((p) => p.id === 'moodle')!;
    expect(presetNeedsBase(moodle)).toBe(true);
    const f = applyPreset(emptyPlatformForm(), moodle, 'https://lms.school.example/');
    expect(f).toMatchObject({
      name: 'Moodle',
      issuer: 'https://lms.school.example',
      auth_url: 'https://lms.school.example/mod/lti/auth.php',
      jwks_url: 'https://lms.school.example/mod/lti/certs.php',
      token_url: 'https://lms.school.example/mod/lti/token.php',
    });
    const canvas = PLATFORM_PRESETS.find((p) => p.id === 'canvas')!;
    expect(presetNeedsBase(canvas)).toBe(false);
    expect(applyPreset({ ...emptyPlatformForm(), name: 'District Canvas' }, canvas, '').name).toBe('District Canvas');
    const bb = PLATFORM_PRESETS.find((p) => p.id === 'blackboard')!;
    expect(applyPreset({ ...emptyPlatformForm(), client_id: 'a b' }, bb, '').jwks_url).toContain('/applications/a%20b/jwks.json');
    const d2l = PLATFORM_PRESETS.find((p) => p.id === 'd2l')!;
    expect(applyPreset(emptyPlatformForm(), d2l, 'https://d2l.example').token_audience).toBe('https://api.brightspace.com/auth/token');
  });
});

describe('grades', () => {
  it('labels statuses', () => {
    expect(gradeStatusKey({ status: 'sent', pending_manual: 1 })).toBe('lti.grades.status.sentPending');
    for (const s of ['pending', 'sent', 'failed', 'no_answers', 'not_sent'] as const) {
      expect(dict[gradeStatusKey({ status: s, pending_manual: 0 })], s).toBeTruthy();
    }
    expect(gradeStatusKey({ status: 'weird' as never, pending_manual: 0 })).toBe('lti.grades.status.not_sent');
  });
  it('explains failures and pending retries', () => {
    for (const r of ['unavailable', 'rejected', 'newer', 'link', 'interrupted']) {
      const key = gradeReasonKey({ status: 'failed', grade: { reason: r } });
      expect(dict[key], r).toBeTruthy();
    }
    expect(gradeReasonKey({ status: 'pending', grade: { reason: 'unavailable' } })).toBe('lti.grades.reason.unavailable');
    expect(gradeReasonKey({ status: 'sent', grade: { reason: 'rejected' } })).toBe('');
    expect(gradeReasonKey({ status: 'failed', grade: { reason: 'odd' } })).toBe('');
    expect(gradeReasonKey({ status: 'failed', grade: {} })).toBe('');
    const waiting = { status: 'pending' as const, grade: { attempts: 2, last_error: 'HTTP 503' }, next_at: 5 };
    expect(gradeRetrying(waiting)).toBe(true);
    expect(gradeRetrying({ ...waiting, grade: { attempts: 0 } })).toBe(false);
    expect(gradeRetrying({ ...waiting, status: 'failed' })).toBe(false);
    expect(gradeRetrying({ ...waiting, next_at: undefined })).toBe(false);
    expect(dict['lti.grades.retry'] && dict['lti.grades.retried'] && dict['lti.grades.retrying']).toBeTruthy();
  });
  it('computes percentages and whether grades can be sent', () => {
    expect(percent(1, 3)).toBe(33.3);
    expect(percent(5, 0)).toBe(0);
    const st: LtiStatus = { enabled: true, links: [{ id: 'l', platform: 'M', title: '', context_title: '', gradable: true, can_grade: true, line_item: true, roster: false }], learners: [], max: 10, questions: 2, counts: {} };
    expect(canSendGrades(st)).toBe(true);
    expect(canSendGrades({ ...st, questions: 0 })).toBe(false);
    expect(canSendGrades({ ...st, links: [{ ...st.links![0], can_grade: false }] })).toBe(false);
    expect(canSendGrades({ ...st, links: null })).toBe(false);
    expect(canSendGrades(null)).toBe(false);
  });
});

describe('deep linking', () => {
  it('builds a hidden POST form with the JWT', () => {
    type El = Record<string, unknown> & { children: El[]; appendChild(c: El): El };
    const el = (tag: string): El => {
      const e: El = { tag, children: [], appendChild: (c: El) => (e.children.push(c), c) };
      return e;
    };
    const body = el('body');
    const doc = { createElement: el, body } as unknown as Document;
    const f = deepLinkForm(doc, 'https://lms.example/deep/return', 'a.b.c') as unknown as El;
    expect(f).toMatchObject({ tag: 'form', method: 'POST', action: 'https://lms.example/deep/return', hidden: true });
    expect(f.children[0]).toMatchObject({ tag: 'input', type: 'hidden', name: 'JWT', value: 'a.b.c' });
    expect(body.children).toEqual([f]);
  });
});
