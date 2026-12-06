// The "last signed in" notice after signing in and the list of recent
// sign-ins in Account: a short description of the device from its user
// agent (no lookup service), and when the notice is due.

/** One sign-in, as GET /api/v1/auth/signins lists it. */
export interface SignIn {
  at: number;
  ip: string;
  ua: string;
  method: string;
  current?: boolean;
}

export interface SignIns {
  previous: SignIn | null;
  failed_since: number;
  recent: SignIn[];
}

/** Key (in localStorage) of the sign-in whose notice was dismissed on this device. */
export const SIGNIN_SEEN_KEY = 'signin-seen';

/** Browser and operating system read from a user agent; empty when unknown. */
export function describeUA(ua: string): { browser: string; os: string } {
  const s = (ua || '').slice(0, 300);
  let browser = '';
  if (/\bEdg(e|A|iOS)?\//.test(s)) browser = 'Edge';
  else if (/\bOPR\/|\bOpera\b/.test(s)) browser = 'Opera';
  else if (/\bSamsungBrowser\//.test(s)) browser = 'Samsung Internet';
  else if (/\bFirefox\/|\bFxiOS\//.test(s)) browser = 'Firefox';
  else if (/\bCriOS\/|\bChrome\//.test(s)) browser = 'Chrome';
  else if (/\bVersion\/[\d.]+.*\bSafari\//.test(s)) browser = 'Safari';
  let os = '';
  if (/\biPhone\b/.test(s)) os = 'iPhone';
  else if (/\biPad\b/.test(s)) os = 'iPad';
  else if (/\bAndroid\b/.test(s)) os = 'Android';
  else if (/\bWindows\b/.test(s)) os = 'Windows';
  else if (/\bCrOS\b/.test(s)) os = 'ChromeOS';
  else if (/\bMac OS X\b|\bMacintosh\b/.test(s)) os = 'macOS';
  else if (/\bLinux\b/.test(s)) os = 'Linux';
  return { browser, os };
}

/**
 * The device as text: "Firefox on Windows", the browser or system alone,
 * or the fallback (for example "Unknown device") when neither is known.
 */
export function deviceText(ua: string, t: (key: string, params?: Record<string, string>) => string): string {
  const { browser, os } = describeUA(ua);
  if (browser && os) return t('signin.deviceOn', { browser, os });
  return browser || os || t('signin.unknownDevice');
}

/**
 * Pages that may show the notice: the presenter's own pages, never a big
 * screen, the presenter console or remote (often shared or projected) or
 * an embedded view.
 */
export const NOTICE_ROUTES: readonly string[] = ['dashboard', 'catalogue', 'edit', 'results', 'analytics', 'admin', 'account'];

/**
 * Whether to show the notice: fully signed in, a sign-in the server calls
 * fresh, not dismissed on this device yet, and on one of NOTICE_ROUTES.
 */
export function signInNoticeDue(o: { route: string; signedIn: boolean; mfaPending: boolean; fresh: boolean; signedInAt: number; seen: string | null }): boolean {
  return NOTICE_ROUTES.includes(o.route) && o.signedIn && !o.mfaPending && o.fresh && o.signedInAt > 0 && o.seen !== String(o.signedInAt);
}
