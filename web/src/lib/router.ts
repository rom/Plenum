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
  // QR join link: /q#<token> (the token never reaches the server's logs).
  { name: 'qrjoin', pattern: '/q' },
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
  { name: 'cohost', pattern: '/cohost/:id' },
  { name: 'analytics', pattern: '/analytics/:id' },
  // Every run (session) of the presentations whose results you may see.
  { name: 'sessions', pattern: '/sessions' },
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
  // Signed-in Google Slides import: Google's redirect target and Drive's "Open with".
  { name: 'googleimport', pattern: '/import/google' },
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
  // A bare code ("/123456", "/MATH101") is a convenient shortcut people
  // type. Codes with letters need a digit or all capitals, so a mistyped
  // page name ("/dashbord") stays a "not found".
  if (segs.length === 1 && isBareCode(segs[0])) return { name: 'join', params: { code: segs[0] } };
  return { name: 'notfound', params: {} };
}

/** A single path segment that reads as a join code. */
export function isBareCode(seg: string): boolean {
  return /^[0-9A-Za-z]{4,12}$/.test(seg) && (/[0-9]/.test(seg) || /^[A-Z]+$/.test(seg));
}

/** Operator views require a signed-in user. */
export function needsAuth(name: string): boolean {
  return ['dashboard', 'catalogue', 'edit', 'present', 'screen', 'results', 'analytics', 'sessions', 'admin', 'account', 'presentfrom', 'googleimport', 'moderate', 'speaker', 'cohost', 'rehearse', 'rehearsescreen'].includes(name);
}

/** Whether a popstate from one location to another needs a new route. Only
 *  a jump to an anchor on the page (the fragment names an element, as with
 *  a #section link) keeps the current view; a changed path or query, or a
 *  fragment that carries data such as a join token, rebuilds it.
 *  `prev` and `next` are path + query + fragment. */
export function needsReroute(prev: string, next: string, isAnchor: (id: string) => boolean): boolean {
  const [pPath, ...pRest] = prev.split('#');
  const [nPath, ...nRest] = next.split('#');
  if (pPath !== nPath) return true;
  const data = (frag: string) => {
    if (!frag) return false;
    try {
      return !isAnchor(decodeURIComponent(frag));
    } catch {
      return true;
    }
  };
  const pFrag = pRest.join('#');
  const nFrag = nRest.join('#');
  return pFrag !== nFrag && (data(pFrag) || data(nFrag));
}
