package server

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

var linkRe = regexp.MustCompile(`https?://[^\s]+/reset-password#([^\s]+)`)

// tokenFrom extracts the one-time token from the last e-mail to addr.
func (e *env) tokenFrom(addr string) string {
	e.t.Helper()
	e.srv.FlushMail(5 * time.Second)
	msgs := e.mail.To(addr)
	if len(msgs) == 0 {
		e.t.Fatalf("no e-mail to %s", addr)
	}
	m := linkRe.FindStringSubmatch(msgs[len(msgs)-1].Text)
	if m == nil {
		e.t.Fatalf("no link in %q", msgs[len(msgs)-1].Text)
	}
	q, _ := url.ParseQuery(m[1])
	return q.Get("token")
}

func forgot(c *client, email string) resp {
	return c.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": email, "language": "sv"})
}

func reset(c *client, token, pw string) resp {
	return c.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": token, "password": pw})
}

const newPassword = "a brand new passphrase"

func TestPasswordReset_Flow(t *testing.T) {
	e := newEnv(t, withMail)
	ada := e.user("ada@x.se", auth.RolePresenter)
	anon := e.client()
	if r := forgot(anon, " ADA@x.se "); r.code != 202 {
		t.Fatalf("forgot: %d %s", r.code, r.body)
	}
	tok := e.tokenFrom("ada@x.se")
	msg := e.mail.To("ada@x.se")[0]
	if !strings.Contains(msg.Subject, "lösenord") || !strings.HasPrefix(linkRe.FindString(msg.Text), e.cfg.Server.PublicURL+"/reset-password#token=") {
		t.Fatalf("e-mail: %q %q", msg.Subject, msg.Text)
	}
	// The token is stored only as selector + hash.
	sel, ver, ok := auth.SplitOneTimeToken(tok)
	if !ok {
		t.Fatal("malformed token in link")
	}
	st, err := e.st.GetUserToken(context.Background(), sel)
	if err != nil || st.VerifierHash == ver || strings.Contains(st.VerifierHash, ver) {
		t.Fatal("verifier stored in clear", err)
	}
	if exp := time.Duration(st.ExpiresAt-st.CreatedAt) * time.Millisecond; exp != 30*time.Minute {
		t.Fatalf("lifetime %v", exp)
	}
	// Weak password: refused without burning the token.
	if r := reset(anon, tok, "short"); r.code != 400 || r.errCode() != "password_policy" {
		t.Fatalf("weak: %d %s", r.code, r.body)
	}
	if r := reset(anon, tok, newPassword); r.code != 204 {
		t.Fatalf("reset: %d %s", r.code, r.body)
	}
	// Existing sessions are gone; the old password fails, the new works.
	if r := ada.do("GET", "/api/v1/auth/me", nil); r.code != 401 {
		t.Fatal("session survived reset", r.code)
	}
	if r := e.client().do("POST", "/api/v1/auth/login", map[string]string{"email": "ada@x.se", "password": testPassword}); r.code != 401 {
		t.Fatal("old password works")
	}
	if r := e.client().do("POST", "/api/v1/auth/login", map[string]string{"email": "ada@x.se", "password": newPassword}); r.code != 200 {
		t.Fatal("new password fails", r.code)
	}
	// Single use.
	if r := reset(anon, tok, "another new passphrase"); r.code != 400 || r.errCode() != "invalid_token" {
		t.Fatalf("reuse: %d %s", r.code, r.body)
	}
	for _, a := range []string{"auth.password_forgot", "auth.password_reset"} {
		evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: a})
		if len(evs) == 0 || evs[0].Outcome != "failure" && a == "auth.password_reset" && len(evs) == 1 {
			t.Errorf("%s not audited: %+v", a, evs)
		}
	}
	// The audit log never contains the token.
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{})
	for _, ev := range evs {
		if strings.Contains(ev.Detail, ver) || strings.Contains(ev.Detail, sel) {
			t.Fatal("token in audit log")
		}
	}
	if strings.Contains(e.logText(), ver) {
		t.Fatal("token in logs")
	}
}

func TestPasswordReset_Expiry(t *testing.T) {
	e := newEnv(t, withMail)
	e.user("ada@x.se", auth.RolePresenter)
	forgot(e.client(), "ada@x.se")
	tok := e.tokenFrom("ada@x.se")
	e.srv.now = func() time.Time { return time.Now().Add(30*time.Minute + time.Second) }
	if r := reset(e.client(), tok, newPassword); r.code != 400 || r.errCode() != "invalid_token" {
		t.Fatalf("expired: %d %s", r.code, r.body)
	}
	// Just before expiry it works.
	e.srv.now = time.Now
	forgot(e.client(), "ada@x.se")
	tok = e.tokenFrom("ada@x.se")
	e.srv.now = func() time.Time { return time.Now().Add(29 * time.Minute) }
	if r := reset(e.client(), tok, newPassword); r.code != 204 {
		t.Fatalf("before expiry: %d %s", r.code, r.body)
	}
	// Expired tokens are purged by maintenance.
	e.srv.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	e.srv.purgeTokens(context.Background())
	if n, _ := e.st.PurgeUserTokens(context.Background(), time.Now().Add(3*time.Hour).UnixMilli()); n != 0 {
		t.Fatal("purge left tokens", n)
	}
}

func TestPasswordReset_NewLinkInvalidatesOld(t *testing.T) {
	e := newEnv(t, withMail)
	e.user("ada@x.se", auth.RolePresenter)
	forgot(e.client(), "ada@x.se")
	first := e.tokenFrom("ada@x.se")
	forgot(e.client(), "ada@x.se")
	second := e.tokenFrom("ada@x.se")
	if first == second {
		t.Fatal("same token twice")
	}
	if r := reset(e.client(), first, newPassword); r.code != 400 {
		t.Fatal("old link still valid", r.code)
	}
	if r := reset(e.client(), second, newPassword); r.code != 204 {
		t.Fatal("new link", r.code)
	}
}

// TestPasswordReset_NoEnumeration: existing, unknown, disabled and SSO-only
// addresses get byte-identical answers; only real local accounts get mail.
func TestPasswordReset_NoEnumeration(t *testing.T) {
	e := newEnv(t, withMail)
	e.user("ada@x.se", auth.RolePresenter)
	e.user("off@x.se", auth.RolePresenter)
	u, _ := e.st.GetUserByEmail(context.Background(), "off@x.se")
	u.Disabled = true
	e.st.UpdateUser(context.Background(), u)
	sso := &store.User{ID: "ssouser000000001", Email: "sso@x.se", Role: auth.RolePresenter, OIDCSubject: "iss|1"}
	e.st.CreateUser(context.Background(), sso)
	var bodies []string
	for _, addr := range []string{"ada@x.se", "nobody@x.se", "off@x.se", "sso@x.se"} {
		r := forgot(e.client(), addr)
		if r.code != 202 {
			t.Fatalf("%s: %d", addr, r.code)
		}
		bodies = append(bodies, string(r.body)+r.header.Get("Content-Type")+r.header.Get("Content-Length"))
	}
	for _, b := range bodies[1:] {
		if b != bodies[0] {
			t.Fatalf("responses differ: %q vs %q", b, bodies[0])
		}
	}
	e.srv.FlushMail(5 * time.Second)
	if all := e.mail.Messages(); len(all) != 1 || all[0].To != "ada@x.se" {
		t.Fatalf("mail sent to: %+v", all)
	}
	// Malformed addresses are a 400 regardless of existence.
	for _, bad := range []string{"", "no-at", "a@", strings.Repeat("a", 400) + "@x.se"} {
		if r := forgot(e.client(), bad); r.code != 400 {
			t.Errorf("%q: %d", bad, r.code)
		}
	}
}

func TestPasswordReset_Negative(t *testing.T) {
	e := newEnv(t, withMail)
	e.user("ada@x.se", auth.RolePresenter)
	forgot(e.client(), "ada@x.se")
	tok := e.tokenFrom("ada@x.se")
	sel, ver, _ := auth.SplitOneTimeToken(tok)
	flip := func(s string) string {
		b := []byte(s)
		if b[5] == 'A' {
			b[5] = 'B'
		} else {
			b[5] = 'A'
		}
		return string(b)
	}
	c := e.client()
	for _, bad := range []string{"", "x", sel, sel + "." + flip(ver), flip(sel) + "." + ver, tok + "x", " " + tok,
		strings.Repeat("A", 16) + "." + strings.Repeat("A", 43), "'; DROP TABLE users; --", tok + "\x00", strings.ToUpper(tok)} {
		if r := reset(c, bad, newPassword); r.code != 400 || r.errCode() != "invalid_token" {
			t.Errorf("%q: %d %s", bad, r.code, r.body)
		}
	}
	for _, body := range []any{`{"token":1}`, `{"token":"x","password":"y","z":1}`, `{`, strings.Repeat("x", 5000)} {
		if r := c.do("POST", "/api/v1/auth/password/reset", body); r.code != 400 && r.code != 413 {
			t.Errorf("%v: %d", body, r.code)
		}
	}
	if r := c.raw("POST", "/api/v1/auth/password/reset", strings.NewReader(`{}`), map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}); r.code != 403 {
		t.Fatalf("cross-origin reset: %d", r.code)
	}
	if r := c.raw("POST", "/api/v1/auth/password/forgot", strings.NewReader(`{}`), map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}); r.code != 403 {
		t.Fatalf("cross-origin forgot: %d", r.code)
	}
	if r := c.do("POST", "/api/v1/auth/password/forgot", `{"email":"ada@x.se","x":1}`); r.code != 400 {
		t.Fatalf("unknown field: %d", r.code)
	}
	// The real token still works after all those attempts.
	if r := reset(c, tok, newPassword); r.code != 204 {
		t.Fatalf("token burnt by bad attempts: %d", r.code)
	}
	// A token for a user disabled after it was issued is refused.
	forgot(e.client(), "ada@x.se")
	tok = e.tokenFrom("ada@x.se")
	u, _ := e.st.GetUserByEmail(context.Background(), "ada@x.se")
	u.Disabled = true
	e.st.UpdateUser(context.Background(), u)
	if r := reset(c, tok, "yet another passphrase"); r.code != 400 {
		t.Fatalf("disabled user reset: %d", r.code)
	}
	// ...and for a deleted user.
	u.Disabled = false
	e.st.UpdateUser(context.Background(), u)
	forgot(e.client(), "ada@x.se")
	tok = e.tokenFrom("ada@x.se")
	sel, _, _ = auth.SplitOneTimeToken(tok)
	st, _ := e.st.GetUserToken(context.Background(), sel)
	e.st.DeleteUser(context.Background(), st.UserID)
	if r := reset(c, tok, "yet another passphrase"); r.code != 400 {
		t.Fatalf("deleted user reset: %d", r.code)
	}
}

func TestPasswordReset_Concurrent(t *testing.T) {
	e := newEnv(t, withMail)
	e.user("ada@x.se", auth.RolePresenter)
	forgot(e.client(), "ada@x.se")
	tok := e.tokenFrom("ada@x.se")
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if reset(e.client(), tok, newPassword).code == 204 {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d concurrent resets succeeded", ok)
	}
}

func TestPasswordReset_Disabled(t *testing.T) {
	// No SMTP: the feature is off and says so.
	e := newEnv(t)
	var info map[string]any
	e.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if info["password_reset"] != false || info["mail"] != false {
		t.Fatalf("info: %v", info)
	}
	if r := forgot(e.client(), "admin@example.com"); r.code != 404 || r.errCode() != "disabled" {
		t.Fatalf("forgot without mail: %d", r.code)
	}
	if r := e.admin.do("POST", "/api/v1/admin/users", map[string]any{"email": "new@x.se", "role": "presenter", "invite": true}); r.code != 409 || r.errCode() != "mail_disabled" {
		t.Fatalf("invite without mail: %d %s", r.code, r.body)
	}
	if r := e.admin.do("POST", "/api/v1/admin/users/"+e.uid("admin@example.com")+"/invite", map[string]any{}); r.code != 409 {
		t.Fatalf("resend without mail: %d", r.code)
	}
	// Local login disabled: off too, even with mail.
	e2 := newEnv(t, withMail, func(c *config.Config) {
		c.Auth.LocalEnabled = false
		c.Auth.OIDC.Enabled = true
		c.Auth.OIDC.Issuer, c.Auth.OIDC.ClientID, c.Auth.OIDC.RedirectURL = "https://idp.invalid", "x", "https://x/cb"
	})
	e2.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if info["password_reset"] != false || info["mail"] != true {
		t.Fatalf("info: %v", info)
	}
	if r := forgot(e2.client(), "a@x.se"); r.code != 404 {
		t.Fatalf("forgot with local login off: %d", r.code)
	}
	if r := reset(e2.client(), "x", newPassword); r.code != 404 {
		t.Fatalf("reset with local login off: %d", r.code)
	}
}

func TestPasswordReset_RateLimits(t *testing.T) {
	e := newEnv(t, withMail, func(c *config.Config) { c.RateLimit.Enabled = true; c.RateLimit.LoginPerMinutePerIP = 4 })
	e.user("ada@x.se", auth.RolePresenter)
	// Per address: at most 3 e-mails, silently (same 202 answer).
	for i := 0; i < 5; i++ {
		if r := forgot(e.client(), "ada@x.se"); r.code != 202 && r.code != 429 {
			t.Fatalf("attempt %d: %d", i, r.code)
		}
	}
	e.srv.FlushMail(5 * time.Second)
	if n := len(e.mail.To("ada@x.se")); n > 3 || n == 0 {
		t.Fatalf("per-address limit: %d e-mails", n)
	}
	// Per IP: 429 once the bucket is empty.
	limited := false
	for i := 0; i < 20; i++ {
		if r := forgot(e.client(), "other"+string(rune('a'+i))+"@x.se"); r.code == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("per-IP limit missing")
	}
	if r := reset(e.client(), "x", newPassword); r.code != 429 {
		t.Fatalf("reset shares the IP budget: %d", r.code)
	}
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "auth.password_forgot"})
	found := false
	for _, ev := range evs {
		found = found || ev.Outcome == "rate_limited"
	}
	if !found {
		t.Fatal("address limit not audited")
	}
}

func TestInvite_Flow(t *testing.T) {
	e := newEnv(t, withMail)
	r := e.admin.do("POST", "/api/v1/admin/users", map[string]any{"email": "New@x.se", "name": "Nora", "role": "presenter", "invite": true, "language": "fi"})
	if r.code != 201 {
		t.Fatalf("invite: %d %s", r.code, r.body)
	}
	tok := e.tokenFrom("new@x.se")
	msg := e.mail.To("new@x.se")[0]
	if !strings.Contains(msg.Subject, "kutsuttu") || !strings.Contains(msg.Text, "72") || !strings.Contains(msg.Text, "invite=1") {
		t.Fatalf("invite e-mail: %q %q", msg.Subject, msg.Text)
	}
	// No password yet: login is impossible.
	if r := e.client().do("POST", "/api/v1/auth/login", map[string]string{"email": "new@x.se", "password": ""}); r.code != 401 {
		t.Fatal("login without password", r.code)
	}
	// Resend invalidates the first link.
	if r := e.admin.do("POST", "/api/v1/admin/users/"+e.uid("new@x.se")+"/invite", map[string]any{"language": "en"}); r.code != 202 {
		t.Fatalf("resend: %d %s", r.code, r.body)
	}
	tok2 := e.tokenFrom("new@x.se")
	if r := reset(e.client(), tok, newPassword); r.code != 400 {
		t.Fatal("first invite link still valid")
	}
	if r := reset(e.client(), tok2, newPassword); r.code != 204 {
		t.Fatalf("accept: %d %s", r.code, r.body)
	}
	if r := e.client().do("POST", "/api/v1/auth/login", map[string]string{"email": "new@x.se", "password": newPassword}); r.code != 200 {
		t.Fatal("login after accepting invite", r.code)
	}
	for _, a := range []string{"user.invite", "auth.invite_accept"} {
		if evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: a}); len(evs) == 0 {
			t.Errorf("%s not audited", a)
		}
	}
	// Invite tokens last invite_ttl, not the reset TTL.
	e.admin.do("POST", "/api/v1/admin/users/"+e.uid("new@x.se")+"/invite", map[string]any{})
	tok3 := e.tokenFrom("new@x.se")
	e.srv.now = func() time.Time { return time.Now().Add(71 * time.Hour) }
	if r := reset(e.client(), tok3, "third passphrase here"); r.code != 204 {
		t.Fatalf("invite within ttl: %d", r.code)
	}
}

func TestInvite_Negative(t *testing.T) {
	e := newEnv(t, withMail)
	cases := []struct {
		body any
		code int
	}{
		{map[string]any{"email": "a@x.se", "role": "presenter", "invite": true, "password": "a long enough password"}, 400},
		{map[string]any{"email": "a@x.se", "role": "presenter", "invite": true, "disabled": true}, 400},
		{map[string]any{"email": "bad", "role": "presenter", "invite": true}, 400},
		{map[string]any{"email": "b@x.se", "role": "root", "invite": true}, 400},
		{map[string]any{"email": "admin@example.com", "role": "presenter", "invite": true}, 409},
		{`{"email":"c@x.se","role":"presenter","invite":"yes"}`, 400},
	}
	for i, tc := range cases {
		if r := e.admin.do("POST", "/api/v1/admin/users", tc.body); r.code != tc.code {
			t.Errorf("case %d: %d %s", i, r.code, r.body)
		}
	}
	e.srv.FlushMail(5 * time.Second)
	if n := len(e.mail.Messages()); n != 0 {
		t.Fatalf("%d e-mails for failed invites", n)
	}
	if r := e.admin.do("POST", "/api/v1/admin/users/nope/invite", map[string]any{}); r.code != 404 {
		t.Fatalf("unknown user: %d", r.code)
	}
	if r := e.admin.do("POST", "/api/v1/admin/users/"+e.uid("admin@example.com")+"/invite", `{"x":1}`); r.code != 400 {
		t.Fatalf("bad body: %d", r.code)
	}
	p := e.user("p@x.se", auth.RolePresenter)
	if r := p.do("POST", "/api/v1/admin/users/"+e.uid("p@x.se")+"/invite", map[string]any{}); r.code != 403 {
		t.Fatalf("presenter invite: %d", r.code)
	}
	u, _ := e.st.GetUserByEmail(context.Background(), "p@x.se")
	u.Disabled = true
	e.st.UpdateUser(context.Background(), u)
	if r := e.admin.do("POST", "/api/v1/admin/users/"+u.ID+"/invite", map[string]any{}); r.code != 409 {
		t.Fatalf("disabled invite: %d", r.code)
	}
	// Admin setting a password revokes outstanding links.
	e.admin.do("POST", "/api/v1/admin/users", map[string]any{"email": "z@x.se", "role": "presenter", "invite": true})
	tok := e.tokenFrom("z@x.se")
	e.admin.do("PUT", "/api/v1/admin/users/"+e.uid("z@x.se"), map[string]any{"password": "admin chosen passphrase"})
	if r := reset(e.client(), tok, newPassword); r.code != 400 {
		t.Fatal("link survived admin password change", r.code)
	}
}

func TestMail_DeliveryFailureDoesNotLeak(t *testing.T) {
	e := newEnv(t, withMail)
	e.user("ada@x.se", auth.RolePresenter)
	e.mail.Fail = context.DeadlineExceeded
	e.srv.mailer.outbox.SetRetry(1, time.Millisecond)
	if r := forgot(e.client(), "ada@x.se"); r.code != 202 {
		t.Fatalf("forgot with broken SMTP: %d", r.code)
	}
	e.srv.FlushMail(5 * time.Second)
	if st := e.srv.mailer.outbox.Stats(); st.Failed != 1 {
		t.Fatalf("stats %+v", st)
	}
}

func TestBackground_Saturation(t *testing.T) {
	e := newEnv(t, withMail)
	block := make(chan struct{})
	for i := 0; i < cap(e.srv.mailer.slots); i++ {
		e.srv.background("block", func(context.Context) { <-block })
	}
	ran := false
	e.srv.background("extra", func(context.Context) { ran = true })
	if e.srv.FlushMail(20 * time.Millisecond) {
		t.Fatal("flush finished while jobs block")
	}
	close(block)
	if !e.srv.FlushMail(5*time.Second) || ran {
		t.Fatal("saturated job ran or flush stuck")
	}
	if !strings.Contains(e.logText(), "background job dropped") {
		t.Fatal("drop not logged")
	}
}
