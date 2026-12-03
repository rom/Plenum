import { describe, expect, it } from 'vitest';
import { createEmbedLink, iframeSnippet, INTEGRATION_IDS, isEmbedToken, linkHost, needsEmbedLink, presentFromLink, registerWhere, revokeEmbedLinks, takeEmbedToken, withSound } from '../src/lib/embed';

const tok = 'e1:abcdefgh23456789:userid1234567890:1767225600:AbC-dEf_GhIjKlMn.' + 'x'.repeat(32);

describe('embed token', () => {
  it('recognises the token shape and refuses remote tokens', () => {
    expect(isEmbedToken(tok)).toBe(true);
    for (const bad of ['', 'abc', 'r1:' + tok.slice(3), tok + ' ', tok.replace('.', ''), '<script>', null, 42, tok.replace(':', '/')]) {
      expect(isEmbedToken(bad)).toBe(false);
    }
    expect(isEmbedToken('e1:' + 'a'.repeat(500) + '.' + 'x'.repeat(32))).toBe(false);
  });
  it('prefers the fragment, falls back to storage', () => {
    expect(takeEmbedToken('#' + tok, null)).toEqual({ token: tok, fromHash: true });
    expect(takeEmbedToken('#' + encodeURIComponent(tok), 'old')).toEqual({ token: tok, fromHash: true });
    expect(takeEmbedToken('', tok)).toEqual({ token: tok, fromHash: false });
    expect(takeEmbedToken('#%E0%A4%A', tok)).toEqual({ token: tok, fromHash: false });
    expect(takeEmbedToken('#x', 'bad')).toEqual({ token: null, fromHash: false });
    expect(takeEmbedToken(undefined as unknown as string, null)).toEqual({ token: null, fromHash: false });
  });
});

describe('iframe snippet', () => {
  it('escapes the URL and title (security)', () => {
    const s = iframeSnippet('https://p.example/embed#e1:x&y', 'Quiz "1" <b>');
    expect(s).toContain('src="https://p.example/embed#e1:x&amp;y"');
    expect(s).toContain('title="Quiz &quot;1&quot; &lt;b&gt;"');
    expect(s.startsWith('<iframe ')).toBe(true);
    expect(s).toContain('allow="fullscreen"');
    expect(iframeSnippet('https://p.example/embed?sound=1#t', 'Q', true)).toContain('allow="autoplay; fullscreen"');
  });
  it('adds the sound option before the token', () => {
    expect(withSound('https://p.example/embed#e1:x', false)).toBe('https://p.example/embed#e1:x');
    expect(withSound('https://p.example/embed#e1:x', true)).toBe('https://p.example/embed?sound=1#e1:x');
    expect(withSound('https://p.example/embed?a=b', true)).toBe('https://p.example/embed?a=b&sound=1');
  });
});

describe('present-from link', () => {
  it('accepts https links only', () => {
    expect(presentFromLink('?url=' + encodeURIComponent('https://docs.google.com/presentation/d/abc/edit'))).toBe('https://docs.google.com/presentation/d/abc/edit');
    expect(presentFromLink('?url=%20https://x.example/a.pptx%20')).toBe('https://x.example/a.pptx');
    for (const bad of ['', '?url=', '?url=http://x.example/a', '?url=javascript:alert(1)', '?url=https://u:p@x.example/', '?url=not a url',
      '?url=https://x.example/' + 'a'.repeat(2100), '?other=1']) {
      expect(presentFromLink(bad), bad).toBeNull();
    }
  });
  it('shows the host', () => {
    expect(linkHost('https://docs.google.com/presentation/d/x')).toBe('docs.google.com');
    expect(linkHost('nope')).toBe('');
  });
});

describe('integrations', () => {
  it('knows where to register each one', () => {
    for (const id of INTEGRATION_IDS) expect(registerWhere(id)).toMatch(/^https:\/\//);
    expect(registerWhere('slack')).toBe('');
  });
});

describe('embed link helpers', () => {
  it('asks for a new link when none exists or it is about to expire', () => {
    const now = 1_000_000;
    expect(needsEmbedLink(null, now)).toBe(true);
    expect(needsEmbedLink({ expires_at: now + 30_000 }, now)).toBe(true);
    expect(needsEmbedLink({ expires_at: now - 1 }, now)).toBe(true);
    expect(needsEmbedLink({ expires_at: now + 60_000 }, now)).toBe(false);
    expect(needsEmbedLink({ expires_at: now + 86_400_000 }, now)).toBe(false);
  });
  it('creates and revokes through the presentation embed endpoint', async () => {
    const calls: string[] = [];
    const api = {
      post: async <T>(path: string, body: unknown) => {
        calls.push('POST ' + path + ' ' + JSON.stringify(body));
        return { url: 'u' } as T;
      },
      del: async (path: string) => {
        calls.push('DELETE ' + path);
        return null;
      },
    };
    expect(await createEmbedLink<{ url: string }>(api, 'a/b')).toEqual({ url: 'u' });
    await revokeEmbedLinks(api, 'p1');
    expect(calls).toEqual(['POST /api/v1/presentations/a%2Fb/embed {}', 'DELETE /api/v1/presentations/p1/embed']);
  });
});
