package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

// signInAs signs an existing account in with a browser's user agent.
func signInAs(e *env, email, password, ua string) (*client, resp) {
	e.t.Helper()
	c := e.client()
	c.headers["User-Agent"] = ua
	r := c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": password})
	if r.code == 200 {
		c.refreshCSRF()
	}
	return c, r
}

const (
	uaFirefox = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0"
	uaSafari  = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1"
)

// The notice after signing in: the first sign-in has no previous one; the
// next shows the one before with its address, browser and method, and the
// failed attempts in between; Account lists the last ten.
func TestSignIns(t *testing.T) {
	e := newEnv(t)
	if _, err := CreateUser(context.Background(), e.st, 12, NewUserInput("hist@example.com", "Hist", auth.RolePresenter, testPassword)); err != nil {
		t.Fatal(err)
	}
	first, r := signInAs(e, "hist@example.com", testPassword, uaFirefox)
	if r.code != 200 {
		t.Fatalf("login: %d %s", r.code, r.body)
	}
	var me meResponse
	r.json(t, &me)
	if me.SignedInAt == 0 || !me.FreshSignIn {
		t.Fatalf("me after sign-in: %+v", me)
	}
	var got signInsResponse
	first.do("GET", "/api/v1/auth/signins", nil).json(t, fresh(&got))
	if got.Previous != nil || got.FailedSince != 0 || len(got.Recent) != 1 || !got.Recent[0].Current {
		t.Fatalf("first sign-in: %+v", got)
	}
	if got.Recent[0].UA != uaFirefox || got.Recent[0].Method != "password" || got.Recent[0].IP != "127.0.0.1" {
		t.Fatalf("first entry: %+v", got.Recent[0])
	}

	// Two wrong passwords, a wrong address (not counted), then a sign-in
	// on a phone.
	for _, pw := range []string{"wrong one here", "wrong two here"} {
		if _, r := signInAs(e, "HIST@example.com", pw, uaSafari); r.code != 401 {
			t.Fatalf("wrong password: %d", r.code)
		}
	}
	signInAs(e, "other@example.com", "wrong", uaSafari)
	second, r := signInAs(e, "hist@example.com", testPassword, uaSafari)
	if r.code != 200 {
		t.Fatalf("second login: %d", r.code)
	}
	second.do("GET", "/api/v1/auth/signins", nil).json(t, fresh(&got))
	if got.Previous == nil || got.Previous.UA != uaFirefox || got.Previous.Current || got.FailedSince != 2 {
		t.Fatalf("second sign-in: %+v %+v", got, got.Previous)
	}
	if len(got.Recent) != 2 || !got.Recent[0].Current || got.Recent[0].UA != uaSafari || got.Recent[1].Current {
		t.Fatalf("recent: %+v", got.Recent)
	}
	// The first device still sees its own sign-in as current, and the
	// one before it (none) as previous.
	first.do("GET", "/api/v1/auth/signins", nil).json(t, fresh(&got))
	if got.Previous != nil || !got.Recent[1].Current || got.Recent[0].Current {
		t.Fatalf("first device: %+v", got)
	}

	// Only the last ten are listed.
	for i := 0; i < 11; i++ {
		signInAs(e, "hist@example.com", testPassword, "curl/8")
	}
	third, _ := signInAs(e, "hist@example.com", testPassword, strings.Repeat("x", 500)+"\tend")
	third.do("GET", "/api/v1/auth/signins", nil).json(t, fresh(&got))
	if len(got.Recent) != 10 || got.Previous == nil || got.Previous.UA != "curl/8" || got.FailedSince != 0 {
		t.Fatalf("ten: %d %+v", len(got.Recent), got.Previous)
	}
	// User agents are one line of at most 200 characters.
	if ua := got.Recent[0].UA; len([]rune(ua)) > maxSignInUA || strings.ContainsAny(ua, "\t\n") {
		t.Fatalf("long user agent kept: %q", ua)
	}
}

func TestSignIns_FreshAndOldSessions(t *testing.T) {
	e := newEnv(t)
	c := e.user("fresh@example.com", auth.RoleAnalyst)
	var me meResponse
	c.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if !me.FreshSignIn {
		t.Fatal("not fresh right after sign-in")
	}
	e.srv.now = func() time.Time { return time.Now().Add(freshSignIn + time.Minute) }
	c.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if me.FreshSignIn || me.SignedInAt == 0 {
		t.Fatalf("an hour later: %+v", me)
	}
	e.srv.now = time.Now

	// A sign-in recorded before sessions were marked (no fingerprint): the
	// previous one is the newest older than the session.
	u, _ := e.st.GetUserByEmail(context.Background(), "fresh@example.com")
	old := &store.AuditEvent{ID: "old-signin", TS: u.CreatedAt - 1, Actor: u.Email, Action: "auth.login", TargetType: "user", TargetID: u.ID,
		IP: "192.0.2.7", Outcome: "success", Detail: `{"method":"password"}`}
	if err := e.st.AppendAudit(context.Background(), old); err != nil {
		t.Fatal(err)
	}
	// MFA failures count; another account's never.
	for _, ev := range []*store.AuditEvent{
		{ID: "f1", Actor: u.Email, Action: "auth.mfa", Outcome: "failure"},
		{ID: "f2", Actor: "someone@example.com", Action: "auth.login", Outcome: "failure"},
		{ID: "f3", Actor: u.Email, Action: "auth.lockout", Outcome: "locked"},
	} {
		if err := e.st.AppendAudit(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	// A session whose own sign-in is not in the log (signed in before
	// sign-ins carried the session's fingerprint).
	token := "an-old-session-token"
	se := &store.Session{ID: auth.HashToken(token), UserID: u.ID, CreatedAt: time.Now().UnixMilli(), ExpiresAt: time.Now().Add(time.Hour).UnixMilli(), MFAOK: true, CSRF: "x"}
	if err := e.st.CreateSession(context.Background(), se); err != nil {
		t.Fatal(err)
	}
	oldc := e.client()
	oldc.headers["Cookie"] = sessionCookie + "=" + token
	var got signInsResponse
	oldc.do("GET", "/api/v1/auth/signins", nil).json(t, fresh(&got))
	if got.Previous == nil || got.Previous.UA == "" || got.FailedSince != 1 {
		t.Fatalf("old session: %+v %+v", got, got.Previous)
	}
	for _, r := range got.Recent {
		if r.Current {
			t.Fatalf("old session has a current sign-in: %+v", got.Recent)
		}
	}
	// The newest older than the session is c's own sign-in; with the
	// fingerprint, c's previous is the one recorded before the account.
	c.do("GET", "/api/v1/auth/signins", nil).json(t, fresh(&got))
	if got.Previous == nil || got.Previous.IP != "192.0.2.7" || got.FailedSince != 1 {
		t.Fatalf("with fingerprint: %+v %+v", got, got.Previous)
	}
}

func TestSignIns_Security(t *testing.T) {
	e := newEnv(t)
	c := e.user("mine@example.com", auth.RolePresenter)
	// Signed in only; nobody sees someone else's history.
	if r := e.client().do("GET", "/api/v1/auth/signins", nil); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	var got signInsResponse
	c.do("GET", "/api/v1/auth/signins", nil).json(t, fresh(&got))
	for _, s := range got.Recent {
		if s.UA != "Go-http-client/1.1" {
			t.Fatalf("someone else's sign-in: %+v", s)
		}
	}
	if len(got.Recent) != 1 {
		t.Fatalf("recent: %+v", got.Recent)
	}
	// Not before two-step verification is complete.
	m := newEnv(t, func(c *config.Config) { c.Auth.RequireMFARoles = []string{auth.RolePresenter} })
	pc := m.user("pending@example.com", auth.RolePresenter)
	if r := pc.do("GET", "/api/v1/auth/signins", nil); r.code != 403 {
		t.Fatalf("MFA pending: %d %s", r.code, r.body)
	}
}

// fresh empties v before it is decoded into again (a decoded slice would
// keep fields that the next answer leaves out).
func fresh(v *signInsResponse) *signInsResponse {
	*v = signInsResponse{}
	return v
}

func TestSessionMark(t *testing.T) {
	a, b := sessionMark("one"), sessionMark("two")
	if a == b || len(a) != 16 || strings.Contains(a, "one") || a != sessionMark("one") {
		t.Fatalf("marks: %q %q", a, b)
	}
}
