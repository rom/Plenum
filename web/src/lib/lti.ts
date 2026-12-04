// LMS integration (LTI 1.3): types of the LTI API and the pure helpers of
// the launch view, the admin tab and the grades panel.

/** What the launch redirect put in the URL fragment of /embed/lti. */
export type LtiFragment =
  | { kind: 'ticket'; ticket: string }
  | { kind: 'handoff'; ticket: string }
  | { kind: 'relogin'; ticket: string }
  | { kind: 'error'; code: string }
  | { kind: 'none' };

export function parseLtiFragment(hash: string): LtiFragment {
  const q = new URLSearchParams((hash || '').replace(/^#/, ''));
  const v = (k: string) => (q.get(k) ?? '').trim();
  if (v('error')) return { kind: 'error', code: v('error').slice(0, 40) };
  if (v('t')) return { kind: 'ticket', ticket: v('t') };
  if (v('h')) return { kind: 'handoff', ticket: v('h') };
  if (v('relogin')) return { kind: 'relogin', ticket: v('relogin') };
  return { kind: 'none' };
}

/** Launch error codes the server sends (#error=…) that have their own text. */
export const LTI_ERRORS = [
  'token',
  'state',
  'replay',
  'platform',
  'deployment',
  'login',
  'launch',
  'denied',
  'role',
  'unsupported',
  'return_origin',
  'not_ready',
  'account_exists',
  'account_disabled',
  'expired',
] as const;

/** The i18n key of a launch error. */
export function ltiErrorKey(code: string): string {
  return (LTI_ERRORS as readonly string[]).includes(code) ? 'lti.error.' + code : 'lti.error.other';
}

export const LTI_CONTEXT_HEADER = 'X-LTI-Context';

export interface LtiPresentationRef {
  id: string;
  title: string;
  code: string;
  quiz: number;
  max_points: number;
}

export interface LtiSession {
  role: 'learner' | 'instructor' | 'deeplink';
  platform: string;
  presentation: LtiPresentationRef | null;
  participant_token?: string;
  participant?: string;
  context?: string;
  user?: string;
  accept_lineitem?: boolean;
}

export interface LtiKey {
  kid: string;
  status: 'active' | 'retiring';
  created_at: number;
  retired_at?: number;
}

export interface LtiToolInfo {
  enabled: boolean;
  public_url: string;
  https: boolean;
  domain: string;
  login_url: string;
  launch_url: string;
  redirect_uris: string[];
  deep_link_url: string;
  jwks_url: string;
  jwks_well_known: string;
  register_url: string;
  keys: LtiKey[] | null;
  tool_configuration: Record<string, unknown>;
  canvas_configuration: Record<string, unknown>;
}

export type InstructorAccess = 'none' | 'viewer' | 'editor';

export interface LtiPlatform {
  id: string;
  name: string;
  issuer: string;
  client_id: string;
  deployments: string[];
  auth_url: string;
  jwks_url: string;
  token_url: string;
  token_audience?: string;
  unit_id?: string;
  frame_origins?: string[];
  store_pii: boolean;
  link_by_email: boolean;
  nrps: boolean;
  instructor_access: InstructorAccess;
  enabled: boolean;
  created_by?: string;
  created_at: number;
  updated_at: number;
  effective_origins?: string[];
}

/** The editable form of a platform registration (lists as text). */
export interface LtiPlatformForm {
  name: string;
  issuer: string;
  client_id: string;
  deployments: string;
  auth_url: string;
  jwks_url: string;
  token_url: string;
  token_audience: string;
  unit_id: string;
  frame_origins: string;
  store_pii: boolean;
  link_by_email: boolean;
  nrps: boolean;
  instructor_access: InstructorAccess;
  enabled: boolean;
}

export function emptyPlatformForm(): LtiPlatformForm {
  return {
    name: '',
    issuer: '',
    client_id: '',
    deployments: '',
    auth_url: '',
    jwks_url: '',
    token_url: '',
    token_audience: '',
    unit_id: '',
    frame_origins: '',
    store_pii: false,
    link_by_email: false,
    nrps: false,
    instructor_access: 'editor',
    enabled: true,
  };
}

export function platformToForm(p: LtiPlatform): LtiPlatformForm {
  return {
    name: p.name,
    issuer: p.issuer,
    client_id: p.client_id,
    deployments: (p.deployments ?? []).join('\n'),
    auth_url: p.auth_url,
    jwks_url: p.jwks_url,
    token_url: p.token_url,
    token_audience: p.token_audience ?? '',
    unit_id: p.unit_id ?? '',
    frame_origins: (p.frame_origins ?? []).join('\n'),
    store_pii: p.store_pii,
    link_by_email: p.link_by_email,
    nrps: p.nrps,
    instructor_access: p.instructor_access || 'editor',
    enabled: p.enabled,
  };
}

/** Splits a text area into its non-empty lines (commas separate too). */
export function lines(s: string): string[] {
  return [...new Set(s.split(/[\n,]+/).map((x) => x.trim()).filter(Boolean))];
}

/** The API body of a platform form. */
export function platformBody(f: LtiPlatformForm): Record<string, unknown> {
  return {
    name: f.name.trim(),
    issuer: f.issuer.trim(),
    client_id: f.client_id.trim(),
    deployments: lines(f.deployments),
    auth_url: f.auth_url.trim(),
    jwks_url: f.jwks_url.trim(),
    token_url: f.token_url.trim(),
    token_audience: f.token_audience.trim(),
    unit_id: f.unit_id,
    frame_origins: lines(f.frame_origins),
    store_pii: f.store_pii,
    link_by_email: f.link_by_email,
    nrps: f.nrps,
    instructor_access: f.instructor_access,
    enabled: f.enabled,
  };
}

/** Well-known endpoints of common platforms, to prefill the form. */
export interface PlatformPreset {
  id: 'moodle' | 'canvas' | 'canvas_test' | 'blackboard' | 'd2l';
  name: string;
  /** Endpoints; "{base}" is replaced by the LMS address the admin types. */
  issuer: string;
  auth_url: string;
  jwks_url: string;
  token_url: string;
  token_audience?: string;
}

export const PLATFORM_PRESETS: PlatformPreset[] = [
  {
    id: 'moodle',
    name: 'Moodle',
    issuer: '{base}',
    auth_url: '{base}/mod/lti/auth.php',
    jwks_url: '{base}/mod/lti/certs.php',
    token_url: '{base}/mod/lti/token.php',
  },
  {
    id: 'canvas',
    name: 'Canvas',
    issuer: 'https://canvas.instructure.com',
    auth_url: 'https://sso.canvaslms.com/api/lti/authorize_redirect',
    jwks_url: 'https://sso.canvaslms.com/api/lti/security/jwks',
    token_url: 'https://sso.canvaslms.com/login/oauth2/token',
  },
  {
    id: 'canvas_test',
    name: 'Canvas (test)',
    issuer: 'https://canvas.test.instructure.com',
    auth_url: 'https://sso.test.canvaslms.com/api/lti/authorize_redirect',
    jwks_url: 'https://sso.test.canvaslms.com/api/lti/security/jwks',
    token_url: 'https://sso.test.canvaslms.com/login/oauth2/token',
  },
  {
    id: 'blackboard',
    name: 'Blackboard Learn',
    issuer: 'https://blackboard.com',
    auth_url: 'https://developer.blackboard.com/api/v1/gateway/oidcauth',
    jwks_url: 'https://developer.blackboard.com/api/v1/management/applications/{client}/jwks.json',
    token_url: 'https://developer.blackboard.com/api/v1/gateway/oauth2/jwttoken',
  },
  {
    id: 'd2l',
    name: 'Brightspace (D2L)',
    issuer: '{base}',
    auth_url: '{base}/d2l/lti/authenticate',
    jwks_url: '{base}/d2l/.well-known/jwks',
    token_url: 'https://auth.brightspace.com/core/connect/token',
    token_audience: 'https://api.brightspace.com/auth/token',
  },
];

/** Applies a preset to a form; base is the LMS address (Moodle, D2L). */
export function applyPreset(f: LtiPlatformForm, p: PlatformPreset, base: string): LtiPlatformForm {
  const b = base.trim().replace(/\/+$/, '');
  const fill = (s: string) => s.replace('{base}', b).replace('{client}', encodeURIComponent(f.client_id.trim()));
  return {
    ...f,
    name: f.name || p.name,
    issuer: fill(p.issuer),
    auth_url: fill(p.auth_url),
    jwks_url: fill(p.jwks_url),
    token_url: fill(p.token_url),
    token_audience: p.token_audience ?? f.token_audience,
  };
}

/** Whether a preset needs the LMS address. */
export function presetNeedsBase(p: PlatformPreset): boolean {
  return [p.issuer, p.auth_url, p.jwks_url, p.token_url].some((s) => s.includes('{base}'));
}

// ---- grades ----

export type LtiGradeStatus = 'pending' | 'sent' | 'failed' | 'not_sent' | 'no_answers';

export interface LtiGrade {
  score_given?: number;
  score_maximum?: number;
  activity_progress?: string;
  grading_progress?: string;
  attempts?: number;
  last_error?: string;
  /** Why the last attempt failed: see GRADE_REASONS. */
  reason?: string;
  sent_at?: number;
  queued_at?: number;
}

export interface LtiLinkView {
  id: string;
  platform: string;
  title: string;
  context_title: string;
  gradable: boolean;
  can_grade: boolean;
  line_item: boolean;
  roster: boolean;
}

export interface LtiLearnerView {
  link_id: string;
  participant: string;
  nickname: string;
  name?: string;
  email?: string;
  status: LtiGradeStatus;
  grade: LtiGrade;
  answered: number;
  pending_manual: number;
  score: number;
  last_launch: number;
  next_at?: number;
}

export interface LtiStatus {
  enabled: boolean;
  links: LtiLinkView[] | null;
  learners: LtiLearnerView[] | null;
  max: number;
  questions: number;
  counts: Record<string, number> | null;
  /** How often a grade is tried before it is marked failed. */
  max_attempts?: number;
}

export interface LtiRosterEntry {
  name?: string;
  email?: string;
  learner: boolean;
  status?: string;
  participated: boolean;
}

/** The i18n key of a learner's grade status. */
export function gradeStatusKey(l: Pick<LtiLearnerView, 'status' | 'pending_manual'>): string {
  if (l.status === 'sent' && l.pending_manual > 0) return 'lti.grades.status.sentPending';
  switch (l.status) {
    case 'pending':
    case 'sent':
    case 'failed':
    case 'no_answers':
      return 'lti.grades.status.' + l.status;
    default:
      return 'lti.grades.status.not_sent';
  }
}

const GRADE_REASONS = ['unavailable', 'rejected', 'newer', 'link', 'interrupted'] as const;

/** The i18n key explaining why a grade is not in the gradebook yet ('' when there is nothing to explain). */
export function gradeReasonKey(l: Pick<LtiLearnerView, 'status' | 'grade'>): string {
  if (l.status !== 'failed' && l.status !== 'pending') return '';
  const r = l.grade?.reason ?? '';
  return (GRADE_REASONS as readonly string[]).includes(r) ? 'lti.grades.reason.' + r : '';
}

/** Whether a pending grade waits for another attempt after a failed one. */
export function gradeRetrying(l: Pick<LtiLearnerView, 'status' | 'grade' | 'next_at'>): boolean {
  return l.status === 'pending' && (l.grade?.attempts ?? 0) > 0 && !!l.grade?.last_error && (l.next_at ?? 0) > 0;
}

/** The score as a percentage of the maximum (one decimal). */
export function percent(score: number, max: number): number {
  if (!(max > 0)) return 0;
  return Math.round((score / max) * 1000) / 10;
}

/** Whether grades can be sent for any link of the presentation. */
export function canSendGrades(s: LtiStatus | null): boolean {
  return !!s?.enabled && (s.links ?? []).some((l) => l.can_grade) && s.questions > 0;
}

// ---- deep linking ----

/**
 * Builds the auto-submitted form that returns the signed deep linking
 * response to the platform (a top-level POST of the JWT field).
 */
export function deepLinkForm(doc: Document, returnURL: string, jwt: string): HTMLFormElement {
  const form = doc.createElement('form');
  form.method = 'POST';
  form.action = returnURL;
  form.hidden = true;
  const input = doc.createElement('input');
  input.type = 'hidden';
  input.name = 'JWT';
  input.value = jwt;
  form.appendChild(input);
  doc.body.appendChild(form);
  return form;
}
