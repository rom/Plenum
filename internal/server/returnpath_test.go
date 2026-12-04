package server

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth/samltest"
)

const driveReturn = "/import/google?state=%7B%22ids%22%3A%5B%221AbC%22%5D%2C%22action%22%3A%22open%22%2C%22userId%22%3A%22123%22%7D"

func TestSafeReturnPath(t *testing.T) {
	good := map[string]string{
		"/dashboard":            "/dashboard",
		"/edit/abc-123":         "/edit/abc-123",
		driveReturn:             driveReturn,
		"/results/x?q=a%2F%2Fb": "/results/x?q=a%2F%2Fb",
		"/admin?x=1#users":      "/admin?x=1",
		"/admin#users":          "/admin",
		"/" + strings.Repeat("a", maxReturnLen-1): "/" + strings.Repeat("a", maxReturnLen-1),
	}
	for in, want := range good {
		if got := safeReturnPath(in); got != want {
			t.Errorf("safeReturnPath(%.40q) = %q, want %q", in, got, want)
		}
	}
	bad := []string{
		"", "//evil.example", "//evil.example/dashboard", `/\evil.example`, `/a\b`,
		"https://evil.example/", "javascript:alert(1)", "data:text/html,hi", "dashboard",
		"/%2F%2Fevil.example", "/%2F/evil.example", "/%5Cevil.example",
		"/a\nb", "/\t/evil.example", "/a%0d%0aSet-Cookie:x", "/a?x=%0a", "/a%00", "/a%ff",
		"/a b", "/ä", "/a%zz", "/login?next=/login", "/" + strings.Repeat("a", maxReturnLen),
	}
	for _, in := range bad {
		if got := safeReturnPath(in); got != "" {
			t.Errorf("safeReturnPath(%.40q) = %q, want refused", in, got)
		}
	}
	if returnTarget("//evil.example") != defaultReturn || returnTarget(driveReturn) != driveReturn {
		t.Fatal("returnTarget")
	}
	if stateReturn("!!") != defaultReturn || stateReturn("") != defaultReturn {
		t.Fatal("stateReturn")
	}
	// A cookie field that holds an unsafe path (an older or forged state)
	// is checked again.
	if stateReturn(base64.RawURLEncoding.EncodeToString([]byte("//evil.example"))) != defaultReturn {
		t.Fatal("stateReturn kept an unsafe path")
	}
	if loginErrorURL("sso_state", defaultReturn) != "/login?error=sso_state" ||
		loginErrorURL("sso_state", "/edit/x?a=1") != "/login?error=sso_state&next=%2Fedit%2Fx%3Fa%3D1" {
		t.Fatal(loginErrorURL("sso_state", "/edit/x?a=1"))
	}
}

// startNext starts an OIDC login with a return path and gives back the
// state for the callback.
func (f *fakeIdP) startNext(t *testing.T, c *client, next string) string {
	t.Helper()
	r := c.raw("GET", "/api/v1/auth/oidc/start?next="+url.QueryEscape(next), nil, nil)
	if r.code != http.StatusFound {
		t.Fatalf("start: %d %s", r.code, r.body)
	}
	loc, _ := url.Parse(r.header.Get("Location"))
	if strings.Contains(loc.RawQuery, "import") || strings.Contains(loc.RawQuery, "evil") {
		t.Fatalf("return path sent to the IdP: %s", loc)
	}
	f.mu.Lock()
	f.nonce = loc.Query().Get("nonce")
	f.mu.Unlock()
	return loc.Query().Get("state")
}

func TestOIDC_ReturnPath(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, nil)

	// The Drive "Open with" address survives the round trip; a "next" added
	// to the IdP's callback is ignored.
	c := e.client()
	state := idp.startNext(t, c, driveReturn+"#frag")
	r := c.raw("GET", "/api/v1/auth/oidc/callback?state="+url.QueryEscape(state)+"&code=good-code&next=%2Fadmin", nil, nil)
	if r.code != http.StatusFound || r.header.Get("Location") != driveReturn {
		t.Fatalf("%d %q", r.code, r.header.Get("Location"))
	}

	// Unsafe return paths fall back to the default page.
	for _, bad := range []string{"//evil.example", "https://evil.example/", `/\evil.example`, "/%2F%2Fevil.example", "javascript:alert(1)"} {
		c := e.client()
		state := idp.startNext(t, c, bad)
		r := c.raw("GET", "/api/v1/auth/oidc/callback?state="+url.QueryEscape(state)+"&code=good-code", nil, nil)
		if r.header.Get("Location") != defaultReturn {
			t.Fatalf("%q: %q", bad, r.header.Get("Location"))
		}
	}

	// A failed login keeps the return path on the login page.
	c = e.client()
	state = idp.startNext(t, c, "/edit/abc")
	r = c.raw("GET", "/api/v1/auth/oidc/callback?state="+url.QueryEscape(state)+"&code=bad-code", nil, nil)
	if r.header.Get("Location") != "/login?error=sso_failed&next=%2Fedit%2Fabc" {
		t.Fatal(r.header.Get("Location"))
	}

	// A state cookie whose return path was changed fails its signature and
	// does not redirect there.
	c = e.client()
	state = idp.startNext(t, c, "/edit/abc")
	u, _ := url.Parse(e.ts.URL + "/api/v1/auth/oidc/callback")
	var val string
	for _, ck := range c.hc.Jar.Cookies(u) {
		if ck.Name == oidcCookie {
			val = ck.Value
		}
	}
	dot := strings.LastIndexByte(val, '.')
	parts := strings.Split(val[:dot], "~")
	if len(parts) != 5 {
		t.Fatalf("cookie payload %q", val)
	}
	parts[4] = base64.RawURLEncoding.EncodeToString([]byte("/admin"))
	forged := strings.Join(parts, "~") + val[dot:]
	r = e.client().raw("GET", "/api/v1/auth/oidc/callback?state="+url.QueryEscape(state)+"&code=good-code", nil,
		map[string]string{"Cookie": oidcCookie + "=" + forged})
	if loc := r.header.Get("Location"); !strings.HasPrefix(loc, "/login?error=sso_state") || strings.Contains(loc, "admin") {
		t.Fatal(loc)
	}
}

func TestSAML_ReturnPath(t *testing.T) {
	idp := samltest.New(samlIdPEntity, false)
	e := samlEnv(t, idp, nil)
	start := func(c *client, next string) (string, string, *http.Cookie) {
		t.Helper()
		r := c.raw("GET", "/api/v1/auth/saml/start?next="+url.QueryEscape(next), nil, nil)
		if r.code != http.StatusFound {
			t.Fatalf("start: %d %s", r.code, r.body)
		}
		loc, _ := url.Parse(r.header.Get("Location"))
		if strings.Contains(loc.Query().Get("RelayState"), "/") {
			t.Fatalf("return path in RelayState: %s", loc.Query().Get("RelayState"))
		}
		return parseSAMLStart(t, r)
	}

	// Round trip with the Drive address; a "next" in the IdP's post is ignored.
	c := e.client()
	reqID, relay, ck := start(c, driveReturn)
	o := e.samlOpts(reqID)
	r := samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(o))}, "RelayState": {relay}, "next": {"/admin"}})
	if r.code != http.StatusSeeOther || r.header.Get("Location") != driveReturn {
		t.Fatalf("%d %q", r.code, r.header.Get("Location"))
	}

	// Unsafe return paths fall back to the default page.
	for _, bad := range []string{"//evil.example", "https://evil.example/", "/%5Cevil.example"} {
		c := e.client()
		reqID, relay, ck := start(c, bad)
		r := samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(e.samlOpts(reqID)))}, "RelayState": {relay}})
		if r.header.Get("Location") != defaultReturn {
			t.Fatalf("%q: %q", bad, r.header.Get("Location"))
		}
	}

	// A tampered state cookie (return path changed) is refused and does not
	// redirect there; a RelayState from the IdP that differs is refused too.
	c = e.client()
	reqID, relay, ck = start(c, "/edit/abc")
	dot := strings.LastIndexByte(ck.Value, '.')
	parts := strings.Split(ck.Value[:dot], "~")
	if len(parts) != 4 {
		t.Fatalf("cookie payload %q", ck.Value)
	}
	parts[3] = base64.RawURLEncoding.EncodeToString([]byte("/admin"))
	forged := &http.Cookie{Name: ck.Name, Value: strings.Join(parts, "~") + ck.Value[dot:]}
	resp := samltest.Encode(idp.Response(e.samlOpts(reqID)))
	r = samlPost(t, c, forged, url.Values{"SAMLResponse": {resp}, "RelayState": {relay}})
	if loc := r.header.Get("Location"); !strings.HasPrefix(loc, "/login?error=sso_state") || strings.Contains(loc, "admin") {
		t.Fatal(loc)
	}
	r = samlPost(t, c, ck, url.Values{"SAMLResponse": {resp}, "RelayState": {"/admin"}})
	if loc := r.header.Get("Location"); loc != "/login?error=sso_state" {
		t.Fatal(loc)
	}

	// A failed login after a valid state keeps the return path.
	c = e.client()
	reqID, relay, ck = start(c, "/edit/abc")
	o = e.samlOpts(reqID)
	o.SignAssertion = false
	r = samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(o))}, "RelayState": {relay}})
	if loc := r.header.Get("Location"); !strings.HasPrefix(loc, "/login?error=") || !strings.HasSuffix(loc, "&next=%2Fedit%2Fabc") {
		t.Fatal(loc)
	}
}
