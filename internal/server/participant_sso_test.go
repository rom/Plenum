package server

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/model"
)

func examDeck(domains, groups []string) *model.Presentation {
	p := quizDeck()
	p.Settings.ParticipantAccess = model.AccessSSO
	p.Settings.AccessDomains, p.Settings.AccessGroups = domains, groups
	return p
}

// participantLogin runs the participant sign-in through the fake IdP and
// returns the callback response.
func (f *fakeIdP) participantLogin(t *testing.T, c *client, joinCode, code string) resp {
	t.Helper()
	r := c.raw("GET", "/api/v1/participant/sso/start?code="+joinCode, nil, nil)
	if r.code != 302 || !strings.HasPrefix(r.header.Get("Location"), f.srv.URL) {
		t.Fatalf("start: %d %s %s", r.code, r.header.Get("Location"), r.body)
	}
	loc, _ := url.Parse(r.header.Get("Location"))
	q := loc.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("nonce") == "" {
		t.Fatal("PKCE or nonce missing")
	}
	f.mu.Lock()
	f.nonce = q.Get("nonce")
	f.mu.Unlock()
	return c.raw("GET", "/api/v1/auth/oidc/callback?state="+url.QueryEscape(q.Get("state"))+"&code="+code, nil, nil)
}

func (e *env) tryJoin(c *client, code string) (resp, joinResponse) {
	var j joinResponse
	r := c.do("POST", "/api/v1/join", map[string]string{"code": code})
	if r.code == 200 {
		r.json(e.t, &j)
		c.headers[participantHeader] = j.Token
	}
	return r, j
}

func TestParticipantSSO_OpenNeverRedirects(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, nil)
	pres := e.admin.createPres(quizDeck())
	var info accessInfo
	e.client().do("GET", "/api/v1/access/"+pres.Code, nil).json(t, &info)
	if info.ParticipantAccess != "open" || info.Provider != "" || len(info.Domains) != 0 {
		t.Fatalf("%+v", info)
	}
	c := e.client()
	if r := c.raw("GET", "/api/v1/participant/sso/start?code="+pres.Code, nil, nil); r.code != 302 || r.header.Get("Location") != "/j/"+pres.Code {
		t.Fatalf("open presentations never go to the IdP: %d %s", r.code, r.header.Get("Location"))
	}
	if r, _ := e.tryJoin(c, pres.Code); r.code != 200 {
		t.Fatalf("open join: %d %s", r.code, r.body)
	}
	if r := c.do("POST", "/api/v1/live/"+pres.Code+"/respond", map[string]any{"slide_id": "mc", "answer": map[string]any{"choices": []string{"b"}}}); r.code == 403 {
		t.Fatalf("open respond: %d", r.code)
	}
	for _, h := range r0(c).header.Values("Set-Cookie") {
		t.Fatalf("open join set a cookie: %s", h)
	}
}

func r0(c *client) resp { return c.do("GET", "/api/v1/info", nil) }

func TestParticipantSSO_Flow(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, nil)
	pres := e.admin.createPres(examDeck(nil, nil))
	other := e.admin.createPres(examDeck(nil, nil))
	usersBefore, _ := e.st.CountUsers(context.Background())

	c := e.client()
	// Without the sign-in cookie, joining is refused.
	if r, _ := e.tryJoin(c, pres.Code); r.code != 403 || r.errCode() != "sso_required" {
		t.Fatalf("join without sign-in: %d %s", r.code, r.body)
	}
	var info accessInfo
	c.do("GET", "/api/v1/access/"+pres.Code, nil).json(t, &info)
	if info.ParticipantAccess != "sso" || info.Provider != "Contoso SSO" || !info.Available || info.SignedIn || info.GroupsRequired {
		t.Fatalf("%+v", info)
	}
	r := idp.participantLogin(t, c, pres.Code, "good-code")
	if r.code != 302 || r.header.Get("Location") != "/j/"+pres.Code+"?sso=ok" {
		t.Fatalf("callback: %d %s %s", r.code, r.header.Get("Location"), r.body)
	}
	cookies := strings.Join(r.header.Values("Set-Cookie"), "\n")
	if !strings.Contains(cookies, partCookiePrefix+pres.ID+"=") || !strings.Contains(cookies, "HttpOnly") || strings.Contains(cookies, sessionCookie+"=") {
		t.Fatalf("cookies: %s", cookies)
	}
	// No operator account or session was created.
	if n, _ := e.st.CountUsers(context.Background()); n != usersBefore {
		t.Fatalf("participant sign-in created an account: %d → %d", usersBefore, n)
	}
	if r := c.do("GET", "/api/v1/auth/me", nil); r.code != 401 {
		t.Fatalf("participant has an operator session: %d", r.code)
	}
	c.do("GET", "/api/v1/access/"+pres.Code, nil).json(t, &info)
	if !info.SignedIn {
		t.Fatal("signed_in not reported")
	}
	jr, j := e.tryJoin(c, pres.Code)
	if jr.code != 200 {
		t.Fatalf("join: %d %s", jr.code, jr.body)
	}
	want := e.srv.partPseudo.Pseudonym(pres.ID, idp.srv.URL+"|user-1")
	if j.Participant != want {
		t.Fatalf("participant id %q, want pseudonym %q", j.Participant, want)
	}
	if r := c.do("POST", "/api/v1/live/"+pres.Code+"/respond", map[string]any{"slide_id": "mc", "answer": map[string]any{"choices": []string{"a"}}}); r.code == 403 || r.code == 401 {
		t.Fatalf("respond: %d %s", r.code, r.body)
	}
	// The same person on another device gets the same pseudonym.
	c2 := e.client()
	idp.participantLogin(t, c2, pres.Code, "good-code")
	if _, j2 := e.tryJoin(c2, pres.Code); j2.Participant != want {
		t.Fatalf("pseudonym not stable: %q vs %q", j2.Participant, want)
	}
	// …and a different one in another presentation; the first cookie does
	// not open the second presentation.
	if r, _ := e.tryJoin(c, other.Code); r.code != 403 {
		t.Fatalf("cookie reused across presentations: %d", r.code)
	}
	idp.participantLogin(t, c, other.Code, "good-code")
	if _, j3 := e.tryJoin(c, other.Code); j3.Participant == want || j3.Participant == "" {
		t.Fatalf("pseudonym must differ across presentations: %q", j3.Participant)
	}
	// A participant token without the cookie (e.g. passed to someone else)
	// is refused for every participant route.
	thief := e.client()
	thief.headers[participantHeader] = j.Token
	for _, rr := range []resp{
		thief.do("GET", "/api/v1/live/"+pres.Code+"/state", nil),
		thief.do("POST", "/api/v1/live/"+pres.Code+"/respond", map[string]any{"slide_id": "mc", "answer": map[string]any{"choices": []string{"b"}}}),
	} {
		if rr.code != 403 || rr.errCode() != "sso_required" {
			t.Fatalf("token without sign-in: %d %s", rr.code, rr.body)
		}
	}
	// Someone else's sign-in cookie plus a stolen token does not match.
	idp.claims = map[string]any{"sub": "user-2", "email": "other@example.com"}
	idp.participantLogin(t, thief, pres.Code, "good-code")
	if rr := thief.do("GET", "/api/v1/live/"+pres.Code+"/state", nil); rr.code != 403 {
		t.Fatalf("foreign token with own cookie: %d", rr.code)
	}
	// Stored records: pseudonyms and the policy result only.
	recs, _ := e.st.ListParticipantSSO(context.Background(), pres.ID)
	if len(recs) != 2 || !recs[0].Allowed {
		t.Fatalf("%+v", recs)
	}
	assertNoPII(t, e, "sso@example.com", "other@example.com", "|user-1", "|user-2", "SSO User")
	// Results export stays pseudonymous.
	e.lm.Flush()
	if r := e.admin.do("GET", "/api/v1/presentations/"+pres.ID+"/results/export/csv", nil); r.code != 200 || strings.Contains(string(r.body), want) || strings.Contains(string(r.body), "example.com") {
		t.Fatalf("export: %d %s", r.code, r.body)
	}
}

// assertNoPII scans every table for the given strings.
func assertNoPII(t *testing.T, e *env, needles ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+e.db+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		tables = append(tables, n)
	}
	rows.Close()
	if len(tables) < 10 {
		t.Fatalf("no tables scanned: %v", tables)
	}
	for _, tb := range tables {
		rs, err := db.Query(`SELECT * FROM ` + tb)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rs.Columns()
		for rs.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			_ = rs.Scan(ptrs...)
			row := fmt.Sprintf("%s", vals)
			for _, n := range needles {
				if strings.Contains(row, n) {
					t.Errorf("table %s stores %q: %s", tb, n, row)
				}
			}
		}
		rs.Close()
	}
}

func TestParticipantSSO_SecurityDomainMismatch(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, nil)
	pres := e.admin.createPres(examDeck([]string{"school.se"}, nil))
	c := e.client()
	r := idp.participantLogin(t, c, pres.Code, "good-code") // sso@example.com
	if r.code != 302 || r.header.Get("Location") != "/j/"+pres.Code+"?sso=denied" {
		t.Fatalf("%d %s", r.code, r.header.Get("Location"))
	}
	if strings.Contains(strings.Join(r.header.Values("Set-Cookie"), ";"), partCookiePrefix) {
		t.Fatal("denied participant got a cookie")
	}
	if jr, _ := e.tryJoin(c, pres.Code); jr.code != 403 {
		t.Fatalf("join after mismatch: %d", jr.code)
	}
	recs, _ := e.st.ListParticipantSSO(context.Background(), pres.ID)
	if len(recs) != 1 || recs[0].Allowed {
		t.Fatalf("the refusal is recorded pseudonymously: %+v", recs)
	}
	// An unverified address in the right domain is refused too.
	idp.claims = map[string]any{"email": "kid@school.se", "email_verified": false}
	if r := idp.participantLogin(t, e.client(), pres.Code, "good-code"); !strings.HasSuffix(r.header.Get("Location"), "sso=denied") {
		t.Fatal("unverified e-mail admitted")
	}
	idp.claims = map[string]any{"email": "kid@school.se"}
	c3 := e.client()
	if r := idp.participantLogin(t, c3, pres.Code, "good-code"); !strings.HasSuffix(r.header.Get("Location"), "sso=ok") {
		t.Fatalf("matching domain refused: %s", r.header.Get("Location"))
	}
	if jr, _ := e.tryJoin(c3, pres.Code); jr.code != 200 {
		t.Fatalf("%d", jr.code)
	}
}

func TestParticipantSSO_Groups(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, func(o *config.OIDC) { o.ParticipantGroupsClaim = "classes" })
	pres := e.admin.createPres(examDeck(nil, []string{"7B"}))
	var info accessInfo
	e.client().do("GET", "/api/v1/access/"+pres.Code, nil).json(t, &info)
	if !info.GroupsRequired {
		t.Fatal(info)
	}
	idp.claims = map[string]any{"classes": []any{"7A"}, "groups": []any{"7B"}}
	if r := idp.participantLogin(t, e.client(), pres.Code, "good-code"); !strings.HasSuffix(r.header.Get("Location"), "sso=denied") {
		t.Fatal("wrong claim used")
	}
	idp.claims = map[string]any{"classes": []any{"7A", "7B"}}
	if r := idp.participantLogin(t, e.client(), pres.Code, "good-code"); !strings.HasSuffix(r.header.Get("Location"), "sso=ok") {
		t.Fatal("group member refused")
	}
	if e.srv.participantGroupsClaim() != "classes" {
		t.Fatal("claim")
	}
	e.cfg.Auth.OIDC.ParticipantGroupsClaim = ""
	if e.srv.participantGroupsClaim() != "groups" { // role_claim of oidcEnv
		t.Fatal(e.srv.participantGroupsClaim())
	}
	e.cfg.Auth.OIDC.RoleClaim = ""
	if e.srv.participantGroupsClaim() != "groups" {
		t.Fatal("default claim")
	}
}

func TestParticipantSSO_Negative(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, nil)
	pres := e.admin.createPres(examDeck(nil, nil))
	// Bad code at the IdP.
	if r := idp.participantLogin(t, e.client(), pres.Code, "bad-code"); r.header.Get("Location") != "/j/"+pres.Code+"?sso=failed" {
		t.Fatalf("bad code: %s", r.header.Get("Location"))
	}
	// The IdP reports an error.
	c := e.client()
	r := c.raw("GET", "/api/v1/participant/sso/start?code="+pres.Code, nil, nil)
	loc, _ := url.Parse(r.header.Get("Location"))
	if r := c.raw("GET", "/api/v1/auth/oidc/callback?error=access_denied&state="+url.QueryEscape(loc.Query().Get("state")), nil, nil); !strings.HasSuffix(r.header.Get("Location"), "sso=failed") {
		t.Fatalf("idp error: %s", r.header.Get("Location"))
	}
	// Expired state.
	c = e.client()
	r = c.raw("GET", "/api/v1/participant/sso/start?code="+pres.Code, nil, nil)
	loc, _ = url.Parse(r.header.Get("Location"))
	e.srv.now = func() time.Time { return time.Now().Add(11 * time.Minute) }
	if r := c.raw("GET", "/api/v1/auth/oidc/callback?code=good-code&state="+url.QueryEscape(loc.Query().Get("state")), nil, nil); !strings.HasSuffix(r.header.Get("Location"), "sso=failed") {
		t.Fatalf("expired: %s", r.header.Get("Location"))
	}
	e.srv.now = time.Now
	// A state mismatch falls through to the operator flow (which refuses).
	c = e.client()
	c.raw("GET", "/api/v1/participant/sso/start?code="+pres.Code, nil, nil)
	if r := c.raw("GET", "/api/v1/auth/oidc/callback?code=good-code&state=other", nil, nil); !strings.Contains(r.header.Get("Location"), "/login?error=sso_state") {
		t.Fatalf("mismatch: %s", r.header.Get("Location"))
	}
	// A forged state cookie is ignored.
	c = e.client()
	u, _ := url.Parse(e.ts.URL)
	c.hc.Jar.SetCookies(u, []*http.Cookie{{Name: partStateCookie, Value: "s~x~n~v~9999999999~" + pres.ID + ".forged", Path: "/api/v1/auth/oidc"}})
	if r := c.raw("GET", "/api/v1/auth/oidc/callback?code=good-code&state=x", nil, nil); !strings.Contains(r.header.Get("Location"), "/login?error=") {
		t.Fatalf("forged state: %s", r.header.Get("Location"))
	}
	// A state cookie for a deleted presentation.
	gone := e.admin.createPres(examDeck(nil, nil))
	c = e.client()
	r = c.raw("GET", "/api/v1/participant/sso/start?code="+gone.Code, nil, nil)
	loc, _ = url.Parse(r.header.Get("Location"))
	e.admin.do("DELETE", "/api/v1/presentations/"+gone.ID, nil)
	if r := c.raw("GET", "/api/v1/auth/oidc/callback?code=good-code&state="+url.QueryEscape(loc.Query().Get("state")), nil, nil); r.code != 404 {
		t.Fatalf("deleted: %d", r.code)
	}
	// Switched back to open while signing in: no pseudonym is recorded.
	c = e.client()
	r = c.raw("GET", "/api/v1/participant/sso/start?code="+pres.Code, nil, nil)
	loc, _ = url.Parse(r.header.Get("Location"))
	idp.mu.Lock()
	idp.nonce = loc.Query().Get("nonce")
	idp.mu.Unlock()
	open := *pres
	open.Settings.ParticipantAccess = "open"
	if r := e.admin.do("PUT", "/api/v1/presentations/"+pres.ID, open); r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := c.raw("GET", "/api/v1/auth/oidc/callback?code=good-code&state="+url.QueryEscape(loc.Query().Get("state")), nil, nil); r.header.Get("Location") != "/j/"+pres.Code {
		t.Fatalf("now open: %s", r.header.Get("Location"))
	}
	// Unknown codes cost the miss budget like any join.
	if r := e.client().raw("GET", "/api/v1/participant/sso/start?code=000000", nil, nil); r.code != 404 {
		t.Fatalf("unknown code: %d", r.code)
	}
	if r := e.client().do("GET", "/api/v1/access/000000", nil); r.code != 404 {
		t.Fatalf("unknown code: %d", r.code)
	}
	// The operator flow still works next to a pending participant sign-in.
	c = e.client()
	c.raw("GET", "/api/v1/participant/sso/start?code="+pres.Code, nil, nil)
	if r := idp.login(t, c, "good-code"); r.header.Get("Location") != "/dashboard" {
		t.Fatalf("operator login: %s", r.header.Get("Location"))
	}
}

func TestParticipantSSO_SecurityCookie(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, func(o *config.OIDC) { o.ParticipantTTL = 10 * time.Minute })
	pres := e.admin.createPres(examDeck(nil, nil))
	u, _ := url.Parse(e.ts.URL)
	set := func(c *client, v string) {
		c.hc.Jar.SetCookies(u, []*http.Cookie{{Name: partCookiePrefix + pres.ID, Value: v, Path: "/api/v1"}})
	}
	pid := e.srv.partPseudo.Pseudonym(pres.ID, "x|y")
	exp := func(d time.Duration) string { return fmt.Sprint(time.Now().Add(d).Unix()) }
	for name, v := range map[string]string{
		"unsigned":      "p~" + pres.ID + "~" + pid + "~" + exp(time.Hour),
		"forged":        "p~" + pres.ID + "~" + pid + "~" + exp(time.Hour) + ".AAAA",
		"wrong kind":    e.srv.partSSO.Sign("s~" + pres.ID + "~" + pid + "~" + exp(time.Hour)),
		"expired":       e.srv.partSSO.Sign("p~" + pres.ID + "~" + pid + "~" + exp(-time.Minute)),
		"bad expiry":    e.srv.partSSO.Sign("p~" + pres.ID + "~" + pid + "~soon"),
		"bad id":        e.srv.partSSO.Sign("p~" + pres.ID + "~bad id!~" + exp(time.Hour)),
		"other pres":    e.srv.partSSO.Sign("p~zzzzzzzzzzzzzzzz~" + pid + "~" + exp(time.Hour)),
		"other signer":  e.srv.partPseudo.Sign("p~" + pres.ID + "~" + pid + "~" + exp(time.Hour)),
		"too few parts": e.srv.partSSO.Sign("p~" + pres.ID + "~" + pid),
	} {
		c := e.client()
		set(c, v)
		if r, _ := e.tryJoin(c, pres.Code); r.code != 403 {
			t.Errorf("%s: %d", name, r.code)
		}
	}
	c := e.client()
	set(c, e.srv.partSSO.Sign("p~"+pres.ID+"~"+pid+"~"+exp(time.Hour)))
	if r, j := e.tryJoin(c, pres.Code); r.code != 200 || j.Participant != pid {
		t.Fatalf("valid cookie: %d %s", r.code, r.body)
	}
	// The cookie lifetime follows participant_ttl.
	r := idp.participantLogin(t, e.client(), pres.Code, "good-code")
	if !strings.Contains(strings.Join(r.header.Values("Set-Cookie"), ";"), "Max-Age=600") {
		t.Fatalf("ttl: %v", r.header.Values("Set-Cookie"))
	}
}

func TestParticipantSSO_ResilienceNoOIDC(t *testing.T) {
	e := newEnv(t)
	pres := e.admin.createPres(examDeck(nil, nil))
	if r, _ := e.tryJoin(e.client(), pres.Code); r.code != 403 || r.errCode() != "sso_unavailable" {
		t.Fatalf("fail closed: %d %s", r.code, r.body)
	}
	var info accessInfo
	e.client().do("GET", "/api/v1/access/"+pres.Code, nil).json(t, &info)
	if info.ParticipantAccess != "sso" || info.Available {
		t.Fatalf("%+v", info)
	}
	if r := e.client().raw("GET", "/api/v1/participant/sso/start?code="+pres.Code, nil, nil); r.header.Get("Location") != "/j/"+pres.Code+"?sso=failed" {
		t.Fatalf("start: %s", r.header.Get("Location"))
	}
	// Unreachable IdP.
	e2 := newEnv(t, func(c *config.Config) {
		c.Auth.OIDC = config.OIDC{Enabled: true, Issuer: "http://127.0.0.1:1", ClientID: "x", RedirectURL: "http://x", DefaultRole: "presenter"}
	})
	p2 := e2.admin.createPres(examDeck(nil, nil))
	if r := e2.client().raw("GET", "/api/v1/participant/sso/start?code="+p2.Code, nil, nil); r.header.Get("Location") != "/j/"+p2.Code+"?sso=failed" {
		t.Fatalf("idp down: %s", r.header.Get("Location"))
	}
}

func TestParticipantSSO_RateLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.RateLimit.Enabled = true
		c.RateLimit.JoinPerMinutePerIP = 1
		c.RateLimit.CodeMissesPerMinutePerIP = 1
	})
	c := e.client()
	for i := 0; i < 30; i++ {
		if r := c.raw("GET", "/api/v1/participant/sso/start?code=1234", nil, nil); r.code == 429 {
			return
		}
	}
	t.Fatal("participant sign-in start is not rate limited")
}
