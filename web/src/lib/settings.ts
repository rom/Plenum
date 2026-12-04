// Admin → Settings: the logic of the settings editor (the components only
// render it). The server describes every configuration key (kind, unit,
// read-only reason, …) and returns the current, default and file values;
// secrets come back only as "set" / "not set".

import { prefLabelKey } from './uitheme';

export type SettingKind = 'bool' | 'int' | 'float' | 'duration' | 'string' | 'list' | 'map' | 'grants' | 'providers' | 'tokens';

export interface SettingField {
  key: string;
  section: string;
  kind: SettingKind;
  enum?: string[];
  unit?: string;
  secret?: boolean;
  restart?: boolean;
  /** Why only the configuration file sets it: bootstrap, file, node, sandbox, operator. */
  read_only?: string;
  /** A change that can lock people out or split a cluster: asks first. */
  risky?: boolean;
  /** locked (admin_settings.locked), disabled (editing off) or file_secret. */
  locked?: string;
  source: 'default' | 'file' | 'admin';
  value?: unknown;
  /** Secrets only: whether a value is set. */
  set?: boolean;
  default?: unknown;
  file?: unknown;
  file_set?: boolean;
  pending_restart?: boolean;
}

export interface SettingsView {
  version: number;
  editable: boolean;
  updated_by?: string;
  updated_at?: number;
  sections: string[];
  fields: SettingField[];
  pending_restart: string[];
}

export interface Provider {
  name: string;
  kind: string;
  base_url: string;
  model: string;
  residency: string;
  timeout: string;
  /** Only when typed in this editor; never sent by the server. */
  api_key?: string;
  api_key_set?: boolean;
  api_key_from_file?: boolean;
}

export interface Token {
  name: string;
  token?: string;
  token_set?: boolean;
  token_from_file?: boolean;
}

/** Permissions the configuration may grant to roles (rbac.grants). */
export const GRANTABLE = ['template.publish', 'catalogue.review'];
export const ROLES = ['admin', 'presenter', 'analyst'];
export const PROVIDER_KINDS = ['ollama', 'openai', 'anthropic'];

export const labelKey = (key: string) => 'settings.k.' + key;
export const helpKey = (key: string) => 'settings.h.' + key;

/** Translation key of a choice's name, for keys whose choices have names (else null: the value is shown). */
export function optionKey(key: string, value: string): string | null {
  if (key === 'branding.app_theme' && value) return prefLabelKey(value);
  return null;
}
export const sectionKey = (section: string) => 'settings.s.' + section;

/** Whether the administrator can change the field here. */
export function editable(f: SettingField): boolean {
  return !f.read_only && !f.locked;
}

/** The reason a field is read-only, as an i18n key (null: editable). */
export function lockReason(f: SettingField): string | null {
  if (f.read_only) return 'settings.ro.' + f.read_only;
  if (f.locked) return 'settings.lock.' + f.locked;
  return null;
}

/** Stable JSON for comparing values (object keys sorted). */
export function canon(v: unknown): string {
  if (Array.isArray(v)) return '[' + v.map(canon).join(',') + ']';
  if (v && typeof v === 'object') {
    return '{' + Object.keys(v as Record<string, unknown>).sort().map((k) => JSON.stringify(k) + ':' + canon((v as Record<string, unknown>)[k])).join(',') + '}';
  }
  return JSON.stringify(v ?? null);
}

/** Deep copy of a JSON value (for drafts). */
export function clone<T>(v: T): T {
  return v === undefined ? v : (JSON.parse(JSON.stringify(v)) as T);
}

/** The value a draft starts from: the current one (secrets: empty). */
export function initial(f: SettingField): unknown {
  if (f.secret && f.kind !== 'providers' && f.kind !== 'tokens') return '';
  return clone(f.value);
}

/**
 * Whether a draft value differs from the field's current value. A secret
 * field is changed once something was typed (an empty field keeps the
 * stored secret; clearing it is a separate action).
 */
export function changed(f: SettingField, draft: unknown): boolean {
  if (f.secret && f.kind !== 'providers' && f.kind !== 'tokens') return typeof draft === 'string' && draft !== '';
  return canon(normalize(f, draft)) !== canon(normalize(f, f.value));
}

/** Normalises a draft value to what the server stores. */
export function normalize(f: SettingField, v: unknown): unknown {
  switch (f.kind) {
    case 'list':
      return ((v as string[]) ?? []).map((s) => s.trim()).filter((s) => s !== '');
    case 'map': {
      const out: Record<string, string> = {};
      for (const [k, x] of Object.entries((v as Record<string, string>) ?? {})) if (k.trim()) out[k.trim()] = String(x).trim();
      return out;
    }
    case 'grants': {
      const out: Record<string, string[]> = {};
      for (const [k, x] of Object.entries((v as Record<string, string[]>) ?? {})) if (x.length) out[k] = [...x].sort();
      return out;
    }
    case 'duration':
      return typeof v === 'string' ? v.trim() : v;
    case 'providers':
      return ((v as Provider[]) ?? []).map((p) => {
        const o: Provider = { name: p.name.trim(), kind: p.kind, base_url: p.base_url.trim(), model: p.model.trim(), residency: p.residency.trim(), timeout: (p.timeout ?? '').trim() };
        if (p.api_key) o.api_key = p.api_key;
        return o;
      });
    case 'tokens':
      return ((v as Token[]) ?? []).map((x) => {
        const o: Token = { name: x.name.trim() };
        if (x.token) o.token = x.token;
        return o;
      });
  }
  return v;
}

/** The changes of a draft, as the "set" map of PUT /api/v1/admin/settings. */
export function changes(fields: SettingField[], draft: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const f of fields) {
    if (!(f.key in draft) || !editable(f) || !changed(f, draft[f.key])) continue;
    out[f.key] = normalize(f, draft[f.key]);
  }
  return out;
}

/** Sections whose every change asks for confirmation first. */
export const RISKY_SECTIONS = ['auth', 'rbac', 'cluster', 'privacy', 'scim'];

/** Keys among the changes (and resets) that ask for confirmation first. */
export function risky(fields: SettingField[], keys: string[]): string[] {
  const byKey = new Map(fields.map((f) => [f.key, f]));
  return keys.filter((k) => {
    const f = byKey.get(k);
    return !!f && (!!f.risky || RISKY_SECTIONS.includes(f.section));
  });
}

/** Fields whose key, label or help match the query (all words). */
export function search(fields: SettingField[], query: string, tr: (key: string) => string): SettingField[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return fields;
  return fields.filter((f) => {
    const hay = (f.key + ' ' + tr(labelKey(f.key)) + ' ' + tr(helpKey(f.key)) + ' ' + tr(sectionKey(f.section))).toLowerCase();
    return words.every((w) => hay.includes(w));
  });
}

/** Groups fields by section in the order of sections (empty ones left out). */
export function bySection(sections: string[], fields: SettingField[]): { section: string; fields: SettingField[] }[] {
  return sections.map((section) => ({ section, fields: fields.filter((f) => f.section === section) })).filter((g) => g.fields.length > 0);
}

const DURATION = /^(\d+(\.\d+)?(ns|us|µs|ms|s|m|h))+$/;

/** Client-side check of a Go duration ("90s", "1h30m", "0"). */
export function validDuration(s: string): boolean {
  const v = s.trim();
  return v === '0' || DURATION.test(v);
}

export const BYTE_UNITS = [
  { unit: 'B', factor: 1 },
  { unit: 'KB', factor: 1024 },
  { unit: 'MB', factor: 1024 * 1024 },
  { unit: 'GB', factor: 1024 * 1024 * 1024 },
];

/** Splits a byte count into the largest unit that divides it evenly. */
export function splitBytes(n: number): { amount: number; unit: string } {
  for (let i = BYTE_UNITS.length - 1; i > 0; i--) {
    const u = BYTE_UNITS[i];
    if (n !== 0 && n % u.factor === 0) return { amount: n / u.factor, unit: u.unit };
  }
  return { amount: n, unit: 'B' };
}

/** Joins an amount and a unit into bytes. */
export function joinBytes(amount: number, unit: string): number {
  const u = BYTE_UNITS.find((x) => x.unit === unit) ?? BYTE_UNITS[0];
  return Math.round(amount * u.factor);
}

/** Formats a value for the "default" / "file" hints. */
export function display(f: SettingField, v: unknown, tr: (key: string) => string): string {
  if (v === undefined || v === null) return '—';
  switch (f.kind) {
    case 'bool':
      return tr(v ? 'settings.on' : 'settings.off');
    case 'list':
      return (v as string[]).length ? (v as string[]).join(', ') : tr('settings.empty');
    case 'map':
    case 'grants': {
      const e = Object.entries(v as Record<string, unknown>);
      return e.length ? e.map(([k, x]) => k + ' → ' + (Array.isArray(x) ? x.join(', ') : String(x))).join('; ') : tr('settings.empty');
    }
    case 'providers':
    case 'tokens': {
      const l = v as { name: string }[];
      return l.length ? l.map((x) => x.name).join(', ') : tr('settings.empty');
    }
    case 'int':
      return f.unit === 'bytes' ? bytesText(v as number) : String(v);
  }
  if (v === '') return tr('settings.empty');
  const named = typeof v === 'string' ? optionKey(f.key, v) : null;
  return named ? tr(named) : String(v);
}

function bytesText(n: number): string {
  const s = splitBytes(n);
  return s.amount + ' ' + s.unit;
}

/** Shows a secret's state for the "file" hint. */
export function secretText(set: boolean | undefined, tr: (key: string) => string): string {
  return tr(set ? 'settings.secretSet' : 'settings.secretNotSet');
}

export interface SettingsErrorBody {
  error?: { code?: string; message?: string };
  fields?: Record<string, string[]>;
}

/** Field-level errors of a refused change (keyed by setting key, "" for general). */
export function fieldErrors(data: unknown): Record<string, string[]> {
  const f = (data as SettingsErrorBody | null)?.fields;
  if (!f || typeof f !== 'object') return {};
  const out: Record<string, string[]> = {};
  for (const [k, v] of Object.entries(f)) if (Array.isArray(v)) out[k] = v.map(String);
  return out;
}

/** Errors that belong to no shown field (a whole section, or none). */
export function generalErrors(errs: Record<string, string[]>, fields: SettingField[]): string[] {
  const keys = new Set(fields.map((f) => f.key));
  return Object.entries(errs).flatMap(([k, v]) => (keys.has(k) ? [] : v.map((m) => (k ? k + ': ' + m : m))));
}

/** A fresh item for the provider and token list editors. */
export function newProvider(): Provider {
  return { name: '', kind: 'ollama', base_url: '', model: '', residency: '', timeout: '' };
}
export function newToken(): Token {
  return { name: '' };
}

/** Map editor rows ⇄ object. */
export function mapRows(v: Record<string, string> | undefined): { k: string; v: string }[] {
  return Object.entries(v ?? {}).map(([k, x]) => ({ k, v: x }));
}
export function rowsMap(rows: { k: string; v: string }[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const r of rows) if (r.k.trim()) out[r.k.trim()] = r.v;
  return out;
}

/** Toggles a permission of a role in a grants value. */
export function toggleGrant(g: Record<string, string[]>, role: string, perm: string, on: boolean): Record<string, string[]> {
  const out = clone(g ?? {});
  const cur = new Set(out[role] ?? []);
  if (on) cur.add(perm);
  else cur.delete(perm);
  if (cur.size) out[role] = [...cur].sort();
  else delete out[role];
  return out;
}

/** The If-Match header value for a version. */
export const ifMatch = (version: number) => '"' + version + '"';
