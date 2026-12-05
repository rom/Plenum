package server

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

func TestLogin_Negative(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	cases := []struct {
		body any
		code int
	}{
		{map[string]string{"email": "admin@example.com", "password": "wrong password!"}, 401},
		{map[string]string{"email": "nobody@example.com", "password": testPassword}, 401},
		{map[string]string{"email": "", "password": ""}, 401},
		{`{"email":"a"`, 400},
		{`{"email":"a","password":"b","extra":1}`, 400},
		{`{"email":"a","password":"b"} {}`, 400},
		{strings.Repeat("x", 5000), 400},
	}
	for i, tc := range cases {
		if r := c.do("POST", "/api/v1/auth/login", tc.body); r.code != tc.code {
			t.Errorf("case %d: got %d %s", i, r.code, r.body)
		}
	}
	r := c.raw("POST", "/api/v1/auth/login", strings.NewReader(`{}`), map[string]string{"Content-Type": "text/plain"})
	if r.code != 400 {
		t.Fatalf("wrong content type: %d", r.code)
	}
	r = c.raw("POST", "/api/v1/auth/login", strings.NewReader(`{}`), map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"})
	if r.code != 403 {
		t.Fatalf("cross-origin login: %d", r.code)
	}
	// Failed logins are audited without revealing whether the user exists.
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "auth.login"})
	failures := 0
	for _, ev := range evs {
		if ev.Outcome == "failure" {
			failures++
		}
	}
	if failures < 3 {
		t.Fatalf("failures not audited: %d", failures)
	}
}

func TestLogin_Lockout(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	for i := 0; i < maxFailed; i++ {
		c.do("POST", "/api/v1/auth/login", map[string]string{"email": "admin@example.com", "password": "nope nope nope"})
	}
	// Even the right password is refused while locked.
	if r := c.do("POST", "/api/v1/auth/login", map[string]string{"email": "admin@example.com", "password": testPassword}); r.code != 401 {
		t.Fatalf("locked account logged in: %d", r.code)
	}
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "auth.lockout"})
	if len(evs) != 1 {
		t.Fatal("lockout not audited")
	}
	e.srv.now = func() time.Time { return time.Now().Add(lockDuration + time.Minute) }
	if r := c.do("POST", "/api/v1/auth/login", map[string]string{"email": "admin@example.com", "password": testPassword}); r.code != 200 {
		t.Fatalf("lock did not expire: %d", r.code)
	}
}

func TestLogin_RateLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.RateLimit.Enabled = true; c.RateLimit.LoginPerMinutePerIP = 2 })
	c := e.client()
	limited := false
	for i := 0; i < 10; i++ {
		if r := c.do("POST", "/api/v1/auth/login", map[string]string{"email": "x@y.z", "password": "p"}); r.code == 429 {
			limited = r.header.Get("Retry-After") != ""
			break
		}
	}
	if !limited {
		t.Fatal("login not rate limited")
	}
}

func TestLogin_DisabledUser(t *testing.T) {
	e := newEnv(t)
	u, _ := e.st.GetUserByEmail(context.Background(), "admin@example.com")
	u.Disabled = true
	e.st.UpdateUser(context.Background(), u)
	// Existing session stops working immediately.
	if r := e.admin.do("GET", "/api/v1/auth/me", nil); r.code != 401 {
		t.Fatalf("disabled user session still valid: %d", r.code)
	}
	if r := e.client().do("POST", "/api/v1/auth/login", map[string]string{"email": "admin@example.com", "password": testPassword}); r.code != 401 {
		t.Fatal("disabled user logged in")
	}
}

func TestLocalLoginDisabled(t *testing.T) {
	idp := newIdP(t)
	e := newEnv(t, func(c *config.Config) {
		c.Auth.LocalEnabled = false
		c.Auth.OIDC = config.OIDC{Enabled: true, Issuer: idp.srv.URL, ClientID: "plenum", RedirectURL: "http://x/cb", DefaultRole: "presenter", Name: "SSO"}
	})
	_ = e
	c := e.client()
	if r := c.do("POST", "/api/v1/auth/login", map[string]string{"email": "a@b.c", "password": "x"}); r.code != 404 {
		t.Fatal(r.code)
	}
}

func TestSessionAndCSRF_Security(t *testing.T) {
	e := newEnv(t)
	c := e.admin
	if r := c.do("GET", "/api/v1/auth/me", nil); r.code != 200 || !strings.Contains(string(r.body), `"admin"`) {
		t.Fatal(r.code)
	}
	// Session cookie flags.
	r := e.client().do("POST", "/api/v1/auth/login", map[string]string{"email": "admin@example.com", "password": testPassword})
	sc := r.header.Get("Set-Cookie")
	if !strings.Contains(sc, "HttpOnly") || !strings.Contains(sc, "SameSite=Strict") {
		t.Fatalf("cookie flags: %s", sc)
	}
	// Missing CSRF token.
	saved := c.csrf
	c.csrf = ""
	if r := c.do("POST", "/api/v1/presentations", map[string]string{"title": "x"}); r.code != 403 || r.errCode() != "csrf" {
		t.Fatalf("missing csrf: %d", r.code)
	}
	c.csrf = "wrong"
	if r := c.do("POST", "/api/v1/presentations", map[string]string{"title": "x"}); r.code != 403 {
		t.Fatal("wrong csrf accepted")
	}
	c.csrf = saved
	if r := c.raw("POST", "/api/v1/presentations", strings.NewReader(`{"title":"x"}`), map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}); r.code != 403 {
		t.Fatal("cross-origin write accepted")
	}
	if r := c.raw("POST", "/api/v1/presentations", strings.NewReader(`{"title":"x"}`), map[string]string{"Content-Type": "application/json", "Origin": e.ts.URL}); r.code != 201 {
		t.Fatalf("same-origin write refused: %d %s", r.code, r.body)
	}
	// Garbage and oversized cookies are rejected.
	for _, v := range []string{"garbage", strings.Repeat("a", 200)} {
		r := e.client().raw("GET", "/api/v1/auth/me", nil, map[string]string{"Cookie": sessionCookie + "=" + v})
		if r.code != 401 {
			t.Fatalf("cookie %q: %d", v[:5], r.code)
		}
	}
	// Logout invalidates the session server side.
	if r := c.do("POST", "/api/v1/auth/logout", nil); r.code != 204 {
		t.Fatal(r.code)
	}
	if r := c.do("GET", "/api/v1/auth/me", nil); r.code != 401 {
		t.Fatal("session alive after logout")
	}
}

func TestMFA_FullFlow(t *testing.T) {
	e := newEnv(t)
	c := e.user("mfa@example.com", auth.RolePresenter)
	if r := c.do("POST", "/api/v1/auth/mfa/enable", map[string]string{"code": "123456"}); r.code != 400 {
		t.Fatalf("enable without setup: %d", r.code)
	}
	var setup map[string]string
	r := c.do("POST", "/api/v1/auth/mfa/setup", nil)
	r.json(t, &setup)
	if setup["secret"] == "" || !strings.HasPrefix(setup["uri"], "otpauth://totp/") || !strings.Contains(setup["qr_svg"], "<svg") {
		t.Fatalf("%v", setup)
	}
	if r := c.do("POST", "/api/v1/auth/mfa/enable", map[string]string{"code": "000000"}); r.code != 401 {
		t.Fatalf("wrong code: %d", r.code)
	}
	now := time.Now()
	code, _ := auth.TOTPCode(setup["secret"], now)
	if r := c.do("POST", "/api/v1/auth/mfa/enable", map[string]string{"code": code}); r.code != 200 {
		t.Fatalf("enable: %d %s", r.code, r.body)
	}
	c.do("POST", "/api/v1/auth/logout", nil)

	// New login: password alone is not enough.
	c2 := e.client()
	c2.do("POST", "/api/v1/auth/login", map[string]string{"email": "mfa@example.com", "password": testPassword})
	c2.refreshCSRF()
	var me meResponse
	c2.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if !me.MFAPending || me.MFAEnrollment {
		t.Fatalf("%+v", me)
	}
	if r := c2.do("GET", "/api/v1/presentations", nil); r.code != 403 || r.errCode() != "mfa_required" {
		t.Fatalf("access without MFA: %d", r.code)
	}
	if r := c2.do("POST", "/api/v1/auth/mfa/setup", nil); r.code != 403 {
		t.Fatal("re-enrolment without verifying current factor")
	}
	if r := c2.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": "abcdef"}); r.code != 401 {
		t.Fatal("non-numeric code accepted")
	}
	// The code used at enrolment cannot be replayed.
	if r := c2.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": code}); r.code != 401 {
		t.Fatal("TOTP replay accepted")
	}
	next, _ := auth.TOTPCode(setup["secret"], now.Add(30*time.Second))
	e.srv.now = func() time.Time { return now.Add(30 * time.Second) }
	if r := c2.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": next}); r.code != 200 {
		t.Fatalf("verify: %d %s", r.code, r.body)
	}
	if r := c2.do("GET", "/api/v1/presentations", nil); r.code != 200 {
		t.Fatalf("after MFA: %d", r.code)
	}
	// Disable requires the password.
	if r := c2.do("POST", "/api/v1/auth/mfa/disable", map[string]string{"password": "nope"}); r.code != 401 {
		t.Fatal(r.code)
	}
	if r := c2.do("POST", "/api/v1/auth/mfa/disable", map[string]string{"password": testPassword}); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := c2.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": "123456"}); r.code != 400 {
		t.Fatal("verify without enrolment")
	}
}

// TestMFA_AppAlgorithm enrols with authenticator apps that compute codes
// with SHA256 or SHA512 although the QR code asks for SHA1 (FreeOTP 2.x
// does): enrolment finds the algorithm and stores it, and sign-in then
// accepts codes of that algorithm only. Re-enrolment starts afresh.
func TestMFA_AppAlgorithm(t *testing.T) {
	e := newEnv(t)
	now := time.Unix(1_900_000_000, 0)
	e.srv.now = func() time.Time { return now }
	for i, alg := range []string{auth.TOTPSHA256, auth.TOTPSHA512, auth.TOTPSHA1} {
		email := []string{"sha256@example.com", "sha512@example.com", "sha1@example.com"}[i]
		c := e.user(email, auth.RolePresenter)
		var setup map[string]string
		c.do("POST", "/api/v1/auth/mfa/setup", nil).json(t, &setup)
		if !strings.Contains(setup["uri"], "algorithm=SHA1") {
			t.Fatalf("the QR code should still ask for SHA1: %s", setup["uri"])
		}
		code, _ := auth.TOTPCodeWith(alg, setup["secret"], now)
		if r := c.do("POST", "/api/v1/auth/mfa/enable", map[string]string{"code": code}); r.code != 200 {
			t.Fatalf("%s enable: %d %s", alg, r.code, r.body)
		}
		u, err := e.srv.store.GetUserByEmail(context.Background(), email)
		if err != nil || u.TOTPAlgo != alg || !u.MFAEnabled {
			t.Fatalf("%s stored as %q (%v)", alg, u.TOTPAlgo, err)
		}

		later := now.Add(60 * time.Second)
		e.srv.now = func() time.Time { return later }
		c2 := e.client()
		c2.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": testPassword})
		c2.refreshCSRF()
		for _, other := range auth.TOTPAlgorithms {
			oc, _ := auth.TOTPCodeWith(other, setup["secret"], later)
			want, _ := auth.TOTPCodeWith(alg, setup["secret"], later)
			if other == alg || oc == want {
				continue
			}
			if r := c2.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": oc}); r.code != 401 {
				t.Fatalf("%s account accepted a %s code at sign-in", alg, other)
			}
		}
		good, _ := auth.TOTPCodeWith(alg, setup["secret"], later)
		if r := c2.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": good}); r.code != 200 {
			t.Fatalf("%s sign-in: %d %s", alg, r.code, r.body)
		}
		// A new setup forgets the old algorithm until the next enrolment.
		c2.do("POST", "/api/v1/auth/mfa/setup", nil).json(t, &setup)
		if u, _ := e.srv.store.GetUserByEmail(context.Background(), email); u.TOTPAlgo != "" || u.MFAEnabled {
			t.Fatalf("%s: setup kept %q", alg, u.TOTPAlgo)
		}
		// Disabling clears it too.
		code, _ = auth.TOTPCodeWith(alg, setup["secret"], later)
		if r := c2.do("POST", "/api/v1/auth/mfa/enable", map[string]string{"code": code}); r.code != 200 {
			t.Fatalf("%s re-enable: %d", alg, r.code)
		}
		if r := c2.do("POST", "/api/v1/auth/mfa/disable", map[string]string{"password": testPassword}); r.code != 200 {
			t.Fatal(r.code)
		}
		if u, _ := e.srv.store.GetUserByEmail(context.Background(), email); u.TOTPAlgo != "" || u.TOTPSecret != "" {
			t.Fatalf("%s: disable kept %q", alg, u.TOTPAlgo)
		}
		e.srv.now = func() time.Time { return now }
	}
}

// TestMFA_EnrolledBeforeAlgorithmStored keeps accounts enrolled before the
// algorithm was stored (empty) on SHA1.
func TestMFA_EnrolledBeforeAlgorithmStored(t *testing.T) {
	e := newEnv(t)
	now := time.Unix(1_900_000_000, 0)
	e.srv.now = func() time.Time { return now }
	e.user("old@example.com", auth.RolePresenter)
	u, _ := e.srv.store.GetUserByEmail(context.Background(), "old@example.com")
	u.TOTPSecret, u.MFAEnabled, u.TOTPAlgo = auth.NewTOTPSecret(), true, ""
	if err := e.srv.store.UpdateUser(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	c := e.client()
	c.do("POST", "/api/v1/auth/login", map[string]string{"email": "old@example.com", "password": testPassword})
	c.refreshCSRF()
	sha256Code, _ := auth.TOTPCodeWith(auth.TOTPSHA256, u.TOTPSecret, now)
	sha1Code, _ := auth.TOTPCode(u.TOTPSecret, now)
	if sha256Code != sha1Code {
		if r := c.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": sha256Code}); r.code != 401 {
			t.Fatal("SHA256 code accepted for an account enrolled with SHA1")
		}
	}
	if r := c.do("POST", "/api/v1/auth/mfa/verify", map[string]string{"code": sha1Code}); r.code != 200 {
		t.Fatalf("SHA1 sign-in: %d %s", r.code, r.body)
	}
}

func TestMFA_RequiredByPolicy(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Auth.RequireMFARoles = []string{"admin"} })
	c := e.admin
	var me meResponse
	c.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if !me.MFAEnrollment || !me.MFAPending {
		t.Fatalf("enrolment not forced: %+v", me)
	}
	if r := c.do("GET", "/api/v1/admin/users", nil); r.code != 403 {
		t.Fatal("admin without MFA")
	}
	var setup map[string]string
	c.do("POST", "/api/v1/auth/mfa/setup", nil).json(t, &setup)
	code, _ := auth.TOTPCode(setup["secret"], time.Now())
	if r := c.do("POST", "/api/v1/auth/mfa/enable", map[string]string{"code": code}); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := c.do("GET", "/api/v1/admin/users", nil); r.code != 200 {
		t.Fatalf("after enrolment: %d", r.code)
	}
	if r := c.do("POST", "/api/v1/auth/mfa/disable", map[string]string{"password": testPassword}); r.code != 403 {
		t.Fatal("policy MFA disabled")
	}
}

func TestPasswordChange(t *testing.T) {
	e := newEnv(t)
	c := e.user("pw@example.com", auth.RolePresenter)
	other := e.client()
	other.do("POST", "/api/v1/auth/login", map[string]string{"email": "pw@example.com", "password": testPassword})
	if r := c.do("POST", "/api/v1/auth/password", map[string]string{"current": "bad", "new": "a much better passphrase"}); r.code != 401 {
		t.Fatal(r.code)
	}
	if r := c.do("POST", "/api/v1/auth/password", map[string]string{"current": testPassword, "new": "short"}); r.code != 400 || r.errCode() != "password_policy" {
		t.Fatal(r.code)
	}
	if r := c.do("POST", "/api/v1/auth/password", map[string]string{"current": testPassword, "new": "a much better passphrase"}); r.code != 204 {
		t.Fatal(r.code)
	}
	if r := c.do("GET", "/api/v1/auth/me", nil); r.code != 200 {
		t.Fatal("current session must survive")
	}
	if r := other.do("GET", "/api/v1/auth/me", nil); r.code != 401 {
		t.Fatal("other sessions must be revoked")
	}
	if r := e.client().do("POST", "/api/v1/auth/login", map[string]string{"email": "pw@example.com", "password": "a much better passphrase"}); r.code != 200 {
		t.Fatal("new password does not work")
	}
}

func oidcEnv(t *testing.T, idp *fakeIdP, mod func(*config.OIDC)) *env {
	return newEnv(t, func(c *config.Config) {
		c.Auth.OIDC = config.OIDC{Enabled: true, Name: "Contoso SSO", Issuer: idp.srv.URL, ClientID: "plenum", ClientSecret: "s",
			RedirectURL: "http://localhost/api/v1/auth/oidc/callback", Scopes: []string{"openid", "email"}, RoleClaim: "groups",
			RoleMapping: map[string]string{"plenum-admins": "admin"}, DefaultRole: "presenter", TrustMFAClaim: true, LinkByEmail: true}
		if mod != nil {
			mod(&c.Auth.OIDC)
		}
	})
}

func TestOIDC_Flow(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, nil)
	var info map[string]any
	e.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if info["oidc"] != "Contoso SSO" {
		t.Fatal(info["oidc"])
	}
	c := e.client()
	r := idp.login(t, c, "good-code")
	if r.code != 302 || r.header.Get("Location") != "/dashboard" {
		t.Fatalf("callback: %d %s %s", r.code, r.header.Get("Location"), r.body)
	}
	c.refreshCSRF()
	var me meResponse
	c.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if me.User.Email != "sso@example.com" || me.User.Role != "presenter" {
		t.Fatalf("%+v", me.User)
	}
	// Second login with admin group: same user, role updated, MFA via amr.
	idp.claims = map[string]any{"groups": []any{"plenum-admins"}, "amr": []any{"pwd", "mfa"}}
	c2 := e.client()
	idp.login(t, c2, "good-code")
	c2.refreshCSRF()
	c2.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if me.User.Role != "admin" || me.User.ID == "" {
		t.Fatalf("%+v", me.User)
	}
	users, _ := e.st.ListUsers(context.Background())
	if len(users) != 2 { // bootstrap admin + one SSO user
		t.Fatalf("duplicate SSO user: %d", len(users))
	}
}

func TestOIDC_Negative(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, nil)
	c := e.client()
	if r := c.raw("GET", "/api/v1/auth/oidc/callback?state=x&code=y", nil, nil); !strings.Contains(r.header.Get("Location"), "sso_state") {
		t.Fatal("missing state cookie accepted")
	}
	if r := idp.login(t, c, "bad-code"); !strings.Contains(r.header.Get("Location"), "sso_failed") {
		t.Fatalf("bad code: %s", r.header.Get("Location"))
	}
	// State mismatch.
	c.raw("GET", "/api/v1/auth/oidc/start", nil, nil)
	if r := c.raw("GET", "/api/v1/auth/oidc/callback?state=other&code=good-code", nil, nil); !strings.Contains(r.header.Get("Location"), "sso_state") {
		t.Fatal("state mismatch accepted")
	}
	// Tampered cookie.
	c2 := e.client()
	r := c2.raw("GET", "/api/v1/auth/oidc/callback?state=x", nil, map[string]string{"Cookie": oidcCookie + "=forged.mac"})
	if !strings.Contains(r.header.Get("Location"), "sso_state") {
		t.Fatal("forged cookie accepted")
	}
	// IdP returned an error.
	c3 := e.client()
	start := c3.raw("GET", "/api/v1/auth/oidc/start", nil, nil)
	state := strings.Split(strings.Split(start.header.Get("Location"), "state=")[1], "&")[0]
	if r := c3.raw("GET", "/api/v1/auth/oidc/callback?state="+state+"&error=access_denied", nil, nil); !strings.Contains(r.header.Get("Location"), "sso_denied") {
		t.Fatal(r.header.Get("Location"))
	}
	// Expired state.
	c4 := e.client()
	start = c4.raw("GET", "/api/v1/auth/oidc/start", nil, nil)
	state = strings.Split(strings.Split(start.header.Get("Location"), "state=")[1], "&")[0]
	e.srv.now = func() time.Time { return time.Now().Add(time.Hour) }
	if r := c4.raw("GET", "/api/v1/auth/oidc/callback?state="+state+"&code=good-code", nil, nil); !strings.Contains(r.header.Get("Location"), "sso_expired") {
		t.Fatal(r.header.Get("Location"))
	}
	e.srv.now = time.Now
	// Unverified e-mail is refused.
	idp.claims = map[string]any{"email_verified": false}
	if r := idp.login(t, e.client(), "good-code"); !strings.Contains(r.header.Get("Location"), "sso_failed") {
		t.Fatal("unverified e-mail accepted")
	}
	idp.claims = map[string]any{}
	// A disabled account cannot sign in through SSO.
	idp.login(t, e.client(), "good-code")
	u, _ := e.st.GetUserByEmail(context.Background(), "sso@example.com")
	u.Disabled = true
	e.st.UpdateUser(context.Background(), u)
	if r := idp.login(t, e.client(), "good-code"); !strings.Contains(r.header.Get("Location"), "sso_disabled") {
		t.Fatal("disabled SSO account signed in")
	}
}

func TestOIDC_EmailLinking_Security(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, nil)
	// A local account with the same e-mail is linked on first SSO login...
	idp.claims = map[string]any{"email": "admin@example.com"}
	if r := idp.login(t, e.client(), "good-code"); r.header.Get("Location") != "/dashboard" {
		t.Fatal(r.header.Get("Location"))
	}
	u, _ := e.st.GetUserByEmail(context.Background(), "admin@example.com")
	if !strings.HasSuffix(u.OIDCSubject, "|user-1") || u.Role != "presenter" {
		t.Fatalf("%+v", u)
	}
	// ...but a different subject claiming the same e-mail is refused.
	idp.claims = map[string]any{"email": "admin@example.com", "sub": "attacker"}
	if r := idp.login(t, e.client(), "good-code"); !strings.Contains(r.header.Get("Location"), "sso_account") {
		t.Fatalf("account takeover via e-mail: %s", r.header.Get("Location"))
	}
}

func TestOIDC_LinkByEmailDisabled_Security(t *testing.T) {
	idp := newIdP(t)
	e := oidcEnv(t, idp, func(o *config.OIDC) { o.LinkByEmail = false })
	idp.claims = map[string]any{"email": "admin@example.com"}
	if r := idp.login(t, e.client(), "good-code"); !strings.Contains(r.header.Get("Location"), "sso_account") {
		t.Fatalf("linking must be refused: %s", r.header.Get("Location"))
	}
	idp.claims = map[string]any{}
	if r := idp.login(t, e.client(), "good-code"); r.header.Get("Location") != "/dashboard" {
		t.Fatal("new SSO users are still created")
	}
}

func TestOIDC_Unavailable(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Auth.OIDC = config.OIDC{Enabled: true, Issuer: "http://127.0.0.1:1", ClientID: "x", RedirectURL: "http://x", DefaultRole: "presenter"}
	})
	r := e.client().raw("GET", "/api/v1/auth/oidc/start", nil, nil)
	if r.code != http.StatusFound || !strings.Contains(r.header.Get("Location"), "sso_unavailable") {
		t.Fatalf("%d %s", r.code, r.header.Get("Location"))
	}
	e2 := newEnv(t)
	for _, p := range []string{"/api/v1/auth/oidc/start", "/api/v1/auth/oidc/callback"} {
		if r := e2.client().raw("GET", p, nil, nil); r.code != 404 {
			t.Fatalf("%s without OIDC: %d", p, r.code)
		}
	}
}
