import { api, setCSRF, ApiError } from './api';

export interface Me {
  user: { id: string; email: string; name: string; role: string; mfa_enabled: boolean };
  permissions: string[];
  csrf: string;
  mfa_required: boolean;
  mfa_enrollment_required: boolean;
}
export interface Info {
  product_name: string;
  primary_color: string;
  accent_color: string;
  logo_url: string;
  join_host: string;
  local_login: boolean;
  oidc: boolean;
  oidc_name: string;
  version: string;
  code_length: number;
  max_text: number;
  footer_text: string;
}

export const session = $state<{ me: Me | null; info: Info | null; loaded: boolean }>({ me: null, info: null, loaded: false });

export function setMe(me: Me | null) {
  session.me = me;
  setCSRF(me?.csrf || '');
}

export async function loadSession() {
  const [info, me] = await Promise.all([
    api.get<Info>('/api/v1/info').catch(() => null),
    api.get<Me>('/api/v1/auth/me').catch((e: ApiError) => (e.status === 401 ? null : null)),
  ]);
  session.info = info;
  setMe(me);
  session.loaded = true;
}

export function can(p: string): boolean {
  return !!session.me?.permissions.includes(p);
}

export function fullyAuthed(): boolean {
  return !!session.me && !session.me.mfa_required && !session.me.mfa_enrollment_required;
}

export function joinURL(code: string): string {
  return `${location.protocol}//${session.info?.join_host || location.host}/j/${code}`;
}
