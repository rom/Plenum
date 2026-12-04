import { describe, expect, it } from 'vitest';
import {
  bySection, canon, changed, changes, clone, display, editable, fieldErrors, generalErrors, helpKey, ifMatch, initial, joinBytes,
  labelKey, lockReason, mapRows, newProvider, newToken, normalize, risky, rowsMap, search, secretText, sectionKey, splitBytes,
  toggleGrant, validDuration, type Provider, type SettingField,
} from '../src/lib/settings';
import en from '../src/i18n/en.json';

const f = (key: string, kind: SettingField['kind'], extra: Partial<SettingField> = {}): SettingField => ({
  key, section: key.split('.')[0], kind, source: 'default', ...extra,
});
const tr = (k: string) => (en as Record<string, string>)[k] ?? k;

describe('settings editor', () => {
  it('names keys for translations', () => {
    expect(labelKey('mail.host')).toBe('settings.k.mail.host');
    expect(helpKey('mail.host')).toBe('settings.h.mail.host');
    expect(sectionKey('mail')).toBe('settings.s.mail');
    expect(tr(labelKey('mail.host'))).toBe('SMTP server');
    expect(ifMatch(7)).toBe('"7"');
  });

  it('tells editable from read-only and locked fields', () => {
    expect(editable(f('mail.host', 'string'))).toBe(true);
    expect(editable(f('database.dsn', 'string', { read_only: 'bootstrap' }))).toBe(false);
    expect(editable(f('branding.logo_url', 'string', { locked: 'locked' }))).toBe(false);
    expect(lockReason(f('a.b', 'string'))).toBeNull();
    expect(lockReason(f('a.b', 'string', { read_only: 'file' }))).toBe('settings.ro.file');
    expect(lockReason(f('a.b', 'string', { locked: 'disabled' }))).toBe('settings.lock.disabled');
    for (const r of ['bootstrap', 'file', 'node', 'sandbox', 'operator']) expect(tr('settings.ro.' + r)).not.toBe('settings.ro.' + r);
    for (const r of ['locked', 'disabled', 'file_secret']) expect(tr('settings.lock.' + r)).not.toBe('settings.lock.' + r);
  });

  it('compares values canonically', () => {
    expect(canon({ b: 1, a: [1, { d: 2, c: null }] })).toBe(canon({ a: [1, { c: null, d: 2 }], b: 1 }));
    expect(canon(undefined)).toBe('null');
    expect(clone(undefined)).toBeUndefined();
    const o = { a: [1] };
    expect(clone(o)).toEqual(o);
    expect(clone(o)).not.toBe(o);
  });

  it('detects changes per kind', () => {
    const list = f('moderation.extra_words', 'list', { value: ['a', 'b'] });
    expect(changed(list, ['a', 'b', ' '])).toBe(false);
    expect(changed(list, ['a'])).toBe(true);
    const map = f('auth.oidc.role_mapping', 'map', { value: { staff: 'presenter' } });
    expect(changed(map, { ' staff ': 'presenter ', '': 'x' })).toBe(false);
    expect(changed(map, {})).toBe(true);
    const grants = f('rbac.grants', 'grants', { value: { presenter: ['template.publish', 'catalogue.review'] } });
    expect(changed(grants, { presenter: ['catalogue.review', 'template.publish'], analyst: [] })).toBe(false);
    const dur = f('auth.session_ttl', 'duration', { value: '12h' });
    expect(changed(dur, ' 12h ')).toBe(false);
    expect(changed(dur, '13h')).toBe(true);
    const n = f('live.code_length', 'int', { value: 6 });
    expect(changed(n, 6)).toBe(false);
    expect(changed(n, 7)).toBe(true);
    expect(changed(f('x.y', 'list'), undefined)).toBe(false);
    expect(changed(f('x.y', 'map'), undefined)).toBe(false);
    expect(changed(f('x.y', 'grants'), undefined)).toBe(false);
    expect(changed(f('x.y', 'providers'), undefined)).toBe(false);
    expect(changed(f('x.y', 'tokens'), undefined)).toBe(false);
  });

  it('treats secrets as write-only', () => {
    const pw = f('mail.password', 'string', { secret: true, set: true });
    expect(initial(pw)).toBe('');
    expect(changed(pw, '')).toBe(false);
    expect(changed(pw, 'new')).toBe(true);
    expect(changed(pw, undefined)).toBe(false);
    expect(initial(f('mail.host', 'string', { value: 'smtp' }))).toBe('smtp');
    expect(secretText(true, tr)).toBe('set');
    expect(secretText(false, tr)).toBe('Not set');
  });

  it('sends provider and token keys only when typed', () => {
    const cur: Provider[] = [{ name: 'local', kind: 'ollama', base_url: 'http://x', model: 'm', residency: 'EU', timeout: '', api_key_set: true }];
    const prov = f('ai.providers', 'providers', { secret: true, value: cur });
    expect(initial(prov)).toEqual(cur);
    expect(changed(prov, clone(cur))).toBe(false);
    const typed = [{ ...cur[0], api_key: 'k', name: ' local ' }];
    expect(changed(prov, typed)).toBe(true);
    expect(normalize(prov, typed)).toEqual([{ name: 'local', kind: 'ollama', base_url: 'http://x', model: 'm', residency: 'EU', timeout: '', api_key: 'k' }]);
    expect(normalize(prov, [{ ...newProvider(), timeout: undefined as unknown as string }])).toEqual([{ ...newProvider() }]);
    const tok = f('scim.tokens', 'tokens', { secret: true, value: [{ name: 'entra', token_set: true }] });
    expect(changed(tok, [{ name: 'entra', token_set: true }])).toBe(false);
    expect(normalize(tok, [{ name: ' a ', token: 't' }, newToken()])).toEqual([{ name: 'a', token: 't' }, { name: '' }]);
  });

  it('collects only editable changes', () => {
    const fields = [
      f('mail.host', 'string', { value: 'a' }),
      f('mail.port', 'int', { value: 587 }),
      f('database.dsn', 'string', { read_only: 'bootstrap', value: 'x' }),
      f('auth.local_enabled', 'bool', { value: true, risky: true }),
    ];
    const draft = { 'mail.host': 'b', 'mail.port': 587, 'database.dsn': 'y', 'auth.local_enabled': false };
    expect(changes(fields, draft)).toEqual({ 'mail.host': 'b', 'auth.local_enabled': false });
    expect(changes(fields, {})).toEqual({});
  });

  it('asks before risky changes', () => {
    const fields = [f('auth.local_enabled', 'bool', { risky: true }), f('privacy.data_region', 'string'), f('rbac.grants', 'grants'),
      f('branding.product_name', 'string'), f('cluster.lease_ttl', 'duration', { risky: true })];
    expect(risky(fields, ['auth.local_enabled', 'privacy.data_region', 'rbac.grants', 'branding.product_name', 'cluster.lease_ttl', 'nope'])).toEqual([
      'auth.local_enabled', 'privacy.data_region', 'rbac.grants', 'cluster.lease_ttl',
    ]);
  });

  it('searches keys, labels and help in all words', () => {
    const fields = [f('mail.host', 'string'), f('mail.port', 'int'), f('branding.product_name', 'string')];
    expect(search(fields, '', tr)).toBe(fields);
    expect(search(fields, 'smtp', tr).map((x) => x.key)).toEqual(['mail.host', 'mail.port']);
    expect(search(fields, 'SMTP port', tr).map((x) => x.key)).toEqual(['mail.port']);
    expect(search(fields, 'product_name', tr).map((x) => x.key)).toEqual(['branding.product_name']);
    expect(search(fields, 'branding', tr).map((x) => x.key)).toEqual(['branding.product_name']);
    expect(bySection(['server', 'mail', 'branding'], search(fields, 'smtp', tr))).toEqual([{ section: 'mail', fields: fields.slice(0, 2) }]);
  });

  it('checks durations', () => {
    for (const ok of ['0', '90s', '1h30m', '250ms', ' 2h ', '1.5h']) expect(validDuration(ok), ok).toBe(true);
    for (const bad of ['', '2', 'h', '1d', '-1h', '1 h']) expect(validDuration(bad), bad).toBe(false);
  });

  it('splits and joins byte counts', () => {
    expect(splitBytes(0)).toEqual({ amount: 0, unit: 'B' });
    expect(splitBytes(1000)).toEqual({ amount: 1000, unit: 'B' });
    expect(splitBytes(2048)).toEqual({ amount: 2, unit: 'KB' });
    expect(splitBytes(10 * 1024 * 1024)).toEqual({ amount: 10, unit: 'MB' });
    expect(splitBytes(3 * 1024 ** 3)).toEqual({ amount: 3, unit: 'GB' });
    expect(joinBytes(1.5, 'MB')).toBe(1572864);
    expect(joinBytes(7, 'nope')).toBe(7);
  });

  it('formats values for the hints', () => {
    expect(display(f('a.b', 'bool'), true, tr)).toBe('on');
    expect(display(f('a.b', 'bool'), false, tr)).toBe('off');
    expect(display(f('a.b', 'list'), [], tr)).toBe('(empty)');
    expect(display(f('a.b', 'list'), ['x', 'y'], tr)).toBe('x, y');
    expect(display(f('a.b', 'map'), { a: 'b' }, tr)).toBe('a → b');
    expect(display(f('a.b', 'grants'), { presenter: ['x', 'y'] }, tr)).toBe('presenter → x, y');
    expect(display(f('a.b', 'map'), {}, tr)).toBe('(empty)');
    expect(display(f('a.b', 'providers'), [{ name: 'p' }], tr)).toBe('p');
    expect(display(f('a.b', 'tokens'), [], tr)).toBe('(empty)');
    expect(display(f('a.b', 'int', { unit: 'bytes' }), 2048, tr)).toBe('2 KB');
    expect(display(f('a.b', 'int'), 5, tr)).toBe('5');
    expect(display(f('a.b', 'string'), '', tr)).toBe('(empty)');
    expect(display(f('a.b', 'string'), 'x', tr)).toBe('x');
    expect(display(f('a.b', 'string'), null, tr)).toBe('—');
  });

  it('maps server errors to fields', () => {
    expect(fieldErrors(null)).toEqual({});
    expect(fieldErrors({ fields: 'x' })).toEqual({});
    const errs = fieldErrors({ error: { code: 'invalid' }, fields: { 'mail.port': ['must be a whole number', 5], branding: ['bad'], x: 'no' } });
    expect(errs).toEqual({ 'mail.port': ['must be a whole number', '5'], branding: ['bad'] });
    expect(generalErrors({ ...errs, '': ['general'] }, [f('mail.port', 'int')])).toEqual(['branding: bad', 'general']);
  });

  it('edits maps and grants', () => {
    const rows = mapRows({ a: '1', b: '2' });
    expect(rows).toEqual([{ k: 'a', v: '1' }, { k: 'b', v: '2' }]);
    expect(mapRows(undefined)).toEqual([]);
    expect(rowsMap([...rows, { k: ' ', v: 'x' }, { k: ' c ', v: '3' }])).toEqual({ a: '1', b: '2', c: '3' });
    let g = toggleGrant({}, 'presenter', 'template.publish', true);
    g = toggleGrant(g, 'presenter', 'catalogue.review', true);
    expect(g).toEqual({ presenter: ['catalogue.review', 'template.publish'] });
    g = toggleGrant(g, 'presenter', 'catalogue.review', false);
    g = toggleGrant(g, 'presenter', 'template.publish', false);
    expect(g).toEqual({});
    expect(toggleGrant(undefined as unknown as Record<string, string[]>, 'analyst', 'x', true)).toEqual({ analyst: ['x'] });
  });
});
