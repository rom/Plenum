// Minimal history-API router: patterns like "/edit/:id".

export interface Route {
  name: string;
  pattern: string;
}

export interface Match {
  name: string;
  params: Record<string, string>;
}

export const routes: Route[] = [
  { name: 'home', pattern: '/' },
  { name: 'join', pattern: '/j/:code' },
  { name: 'join', pattern: '/join/:code' },
  { name: 'login', pattern: '/login' },
  { name: 'dashboard', pattern: '/dashboard' },
  { name: 'edit', pattern: '/edit/:id' },
  { name: 'present', pattern: '/present/:id' },
  { name: 'screen', pattern: '/screen/:id' },
  // Rehearsal and demo runs (simulated audience, nothing kept).
  { name: 'rehearse', pattern: '/rehearse/:rid' },
  { name: 'rehearsescreen', pattern: '/rehearse/:rid/screen' },
  { name: 'results', pattern: '/results/:id' },
  // Q&A moderator view (moderator role) and the speaker's "my questions".
  { name: 'moderate', pattern: '/moderate/:id' },
  { name: 'speaker', pattern: '/speaker/:id' },
  { name: 'analytics', pattern: '/analytics/:id' },
  { name: 'catalogue', pattern: '/catalogue' },
  { name: 'admin', pattern: '/admin' },
  { name: 'account', pattern: '/account' },
  { name: 'reset', pattern: '/reset-password' },
  { name: 'remote', pattern: '/remote' },
  // Frameable views for integrations (CSP frame-ancestors from config).
  { name: 'embed', pattern: '/embed' },
  { name: 'join', pattern: '/embed/j/:code' },
  // LMS launches (LTI 1.3): learner, instructor and deep linking views.
  { name: 'lti', pattern: '/embed/lti' },
  { name: 'presentfrom', pattern: '/present-from' },
  // Result sharing links: read-only aggregate results, no account.
  { name: 'sharedresults', pattern: '/s/:token' },
  // Unsubscribe from schedule e-mails (token in the fragment).
  { name: 'unsubscribe', pattern: '/unsubscribe' },
];

export function match(path: string, table: Route[] = routes): Match {
  const clean = ('/' + (path || '/').split(/[?#]/)[0]).replace(/\/{2,}/g, '/').replace(/(.)\/$/, '$1');
  const segs = clean.split('/').filter(Boolean);
  for (const r of table) {
    const ps = r.pattern.split('/').filter(Boolean);
    if (ps.length !== segs.length) continue;
    const params: Record<string, string> = {};
    let ok = true;
    for (let i = 0; i < ps.length; i++) {
      if (ps[i].startsWith(':')) {
        let v: string;
        try {
          v = decodeURIComponent(segs[i]);
        } catch {
          ok = false;
          break;
        }
        params[ps[i].slice(1)] = v;
      } else if (ps[i] !== segs[i]) {
        ok = false;
        break;
      }
    }
    if (ok) return { name: r.name, params };
  }
  // A bare code ("/123456") is a convenient shortcut people type.
  if (segs.length === 1 && /^[0-9]{4,12}$/.test(segs[0])) return { name: 'join', params: { code: segs[0] } };
  return { name: 'notfound', params: {} };
}

/** Operator views require a signed-in user. */
export function needsAuth(name: string): boolean {
  return ['dashboard', 'catalogue', 'edit', 'present', 'screen', 'results', 'analytics', 'admin', 'account', 'presentfrom', 'moderate', 'speaker', 'rehearse', 'rehearsescreen'].includes(name);
}
