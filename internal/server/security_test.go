package server

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

type route struct{ method, path string }

// protectedRoutes lists every route that requires a login.
var protectedRoutes = []route{
	{"POST", "/api/v1/auth/logout"},
	{"POST", "/api/v1/auth/mfa/verify"},
	{"POST", "/api/v1/auth/mfa/setup"},
	{"POST", "/api/v1/auth/mfa/enable"},
	{"POST", "/api/v1/auth/mfa/disable"},
	{"POST", "/api/v1/auth/password"},
	{"GET", "/api/v1/slide-types"},
	{"GET", "/api/v1/presentations"},
	{"POST", "/api/v1/presentations"},
	{"POST", "/api/v1/presentations/import"},
	{"GET", "/api/v1/presentations/x"},
	{"PUT", "/api/v1/presentations/x"},
	{"DELETE", "/api/v1/presentations/x"},
	{"POST", "/api/v1/presentations/x/duplicate"},
	{"GET", "/api/v1/presentations/x/export"},
	{"POST", "/api/v1/presentations/x/slides"},
	{"PUT", "/api/v1/presentations/x/slides/y"},
	{"DELETE", "/api/v1/presentations/x/slides/y"},
	{"POST", "/api/v1/presentations/x/slides/y/duplicate"},
	{"PUT", "/api/v1/presentations/x/order"},
	{"GET", "/api/v1/templates"},
	{"POST", "/api/v1/templates/icebreaker/use"},
	{"POST", "/api/v1/generate/outline"},
	{"POST", "/api/v1/generate/pptx"},
	{"POST", "/api/v1/generate/conversation"},
	{"GET", "/api/v1/themes"},
	{"POST", "/api/v1/themes"},
	{"PUT", "/api/v1/themes/x"},
	{"DELETE", "/api/v1/themes/x"},
	{"GET", "/api/v1/assets"},
	{"POST", "/api/v1/assets"},
	{"DELETE", "/api/v1/assets/x"},
	{"POST", "/api/v1/presentations/x/sessions"},
	{"GET", "/api/v1/sessions"},
	{"GET", "/api/v1/sessions/x"},
	{"DELETE", "/api/v1/sessions/x"},
	{"POST", "/api/v1/sessions/x/control"},
	{"POST", "/api/v1/sessions/x/end"},
	{"GET", "/api/v1/sessions/x/stream"},
	{"GET", "/api/v1/sessions/x/results"},
	{"GET", "/api/v1/sessions/x/export"},
	{"POST", "/api/v1/sessions/x/to-slides"},
	{"GET", "/api/v1/admin/users"},
	{"POST", "/api/v1/admin/users"},
	{"PUT", "/api/v1/admin/users/x"},
	{"DELETE", "/api/v1/admin/users/x"},
	{"POST", "/api/v1/admin/users/x/reset-mfa"},
	{"GET", "/api/v1/admin/audit"},
	{"GET", "/api/v1/admin/audit/verify"},
	{"GET", "/api/v1/admin/overview"},
	{"GET", "/metrics"},
}

var adminRoutes = []route{
	{"GET", "/api/v1/admin/users"},
	{"POST", "/api/v1/admin/users"},
	{"PUT", "/api/v1/admin/users/x"},
	{"DELETE", "/api/v1/admin/users/x"},
	{"POST", "/api/v1/admin/users/x/reset-mfa"},
	{"GET", "/api/v1/admin/audit"},
	{"GET", "/api/v1/admin/audit/verify"},
	{"GET", "/api/v1/admin/overview"},
	{"GET", "/metrics"},
}

func TestSecurity_AuthN_EveryProtectedRouteRequiresLogin(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	anon := e.client()
	for _, rt := range protectedRoutes {
		r := anon.do(rt.method, rt.path, "{}")
		if r.code != http.StatusUnauthorized || r.errCode() != "unauthenticated" {
			t.Errorf("%s %s without login: %s", rt.method, rt.path, r)
		}
	}
	// A forged / garbage / oversized session cookie is the same as none.
	for _, v := range []string{"forged", strings.Repeat("a", 200), ""} {
		c := e.client()
		r := c.get("/api/v1/presentations", withHeader("Cookie", "plenum_session="+v))
		expect(t, r, http.StatusUnauthorized, "forged cookie "+truncate(v, 10))
	}
	expect(t, anon.get("/api/v1/auth/me"), http.StatusUnauthorized, "me without login")
}

func TestSecurity_CSRF_StateChangingRoutes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	good := c.csrf
	for _, rt := range protectedRoutes {
		if rt.method == "GET" {
			continue
		}
		c.csrf = ""
		r := c.do(rt.method, rt.path, "{}")
		if r.code != http.StatusForbidden || r.errCode() != "csrf" {
			t.Errorf("%s %s without CSRF token: %s", rt.method, rt.path, r)
		}
		c.csrf = "wrong-" + good
		r = c.do(rt.method, rt.path, "{}")
		if r.code != http.StatusForbidden || r.errCode() != "csrf" {
			t.Errorf("%s %s with wrong CSRF token: %s", rt.method, rt.path, r)
		}
	}
	c.csrf = good
	must(t, c.post("/api/v1/presentations", obj{"title": "ok"}), http.StatusCreated)
	// The CSRF token from another session is not accepted.
	other := e.presenter()
	c.csrf = other.csrf
	expect(t, c.post("/api/v1/presentations", obj{}), http.StatusForbidden, "csrf token of another session")
}

func TestSecurity_RBAC_PresenterCannotUseAdminRoutes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.presenter()
	for _, rt := range adminRoutes {
		r := c.do(rt.method, rt.path, "{}")
		if r.code != http.StatusForbidden || r.errCode() != "forbidden" {
			t.Errorf("presenter %s %s: %s", rt.method, rt.path, r)
		}
	}
	// Presenters cannot create instance-wide themes.
	expect(t, c.post("/api/v1/themes", obj{"name": "x", "config": obj{}, "shared": true}), http.StatusForbidden, "shared theme by presenter")
	// Denials are audited.
	ents, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "authz.denied"})
	if len(ents) == 0 {
		t.Error("no authz.denied audit entries")
	}
}

func TestSecurity_RBAC_Auditor(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.auditor()
	for _, p := range []string{"/api/v1/admin/audit", "/api/v1/admin/audit/verify", "/api/v1/admin/overview", "/metrics", "/api/v1/sessions?all=1"} {
		expect(t, a.get(p), http.StatusOK, "auditor GET "+p)
	}
	expect(t, a.post("/api/v1/presentations", obj{"title": "nope"}), http.StatusForbidden, "auditor create presentation")
	expect(t, a.get("/api/v1/presentations"), http.StatusForbidden, "auditor list presentations")
	expect(t, a.get("/api/v1/themes"), http.StatusForbidden, "auditor themes")
	expect(t, a.get("/api/v1/admin/users"), http.StatusForbidden, "auditor users")
	expect(t, a.post("/api/v1/admin/users", obj{"email": "x@example.com", "role": "admin"}), http.StatusForbidden, "auditor create user")
	// Auditors can read any session's results, but not control it.
	p := e.presenter()
	pr := p.importDeck(t, deck("d", mc("Q", "A", "B")))
	s := p.startSession(t, pr.ID)
	expect(t, a.get("/api/v1/sessions/"+s.ID), http.StatusOK, "auditor get session")
	expect(t, a.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK, "auditor results")
	expect(t, a.get("/api/v1/sessions/"+s.ID+"/export"), http.StatusOK, "auditor export")
	expect(t, a.control(t, s.ID, obj{"action": "next"}), http.StatusForbidden, "auditor control")
}

func TestSecurity_IDOR_CrossUserAccess(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	alice, bob, admin := e.presenter(), e.presenter(), e.admin()

	pa := alice.importDeck(t, deck("Alice deck", mc("Q1", "A", "B"), qa("Q&A", false)))
	slideA := pa.Slides[0].ID
	var theme struct{ ID string }
	must(t, alice.post("/api/v1/themes", obj{"name": "Alice theme", "config": obj{}}), http.StatusCreated).decode(t, &theme)
	var asset struct{ ID, URL string }
	must(t, alice.upload("/api/v1/assets", "file", "a.png", tinyPNG(), nil), http.StatusCreated).decode(t, &asset)
	sa := alice.startSession(t, pa.ID)

	pb := bob.importDeck(t, deck("Bob deck", mc("Q", "A", "B")))
	P := "/api/v1/presentations/"
	S := "/api/v1/sessions/"
	for _, rt := range []route{
		{"GET", P + pa.ID}, {"PUT", P + pa.ID}, {"DELETE", P + pa.ID},
		{"POST", P + pa.ID + "/duplicate"}, {"GET", P + pa.ID + "/export"},
		{"POST", P + pa.ID + "/slides"}, {"PUT", P + pa.ID + "/slides/" + slideA},
		{"DELETE", P + pa.ID + "/slides/" + slideA}, {"POST", P + pa.ID + "/slides/" + slideA + "/duplicate"},
		{"PUT", P + pa.ID + "/order"}, {"POST", P + pa.ID + "/sessions"},
		// Alice's slide through Bob's own presentation.
		{"PUT", P + pb.ID + "/slides/" + slideA}, {"DELETE", P + pb.ID + "/slides/" + slideA},
		{"POST", P + pb.ID + "/slides/" + slideA + "/duplicate"},
		{"PUT", "/api/v1/themes/" + theme.ID}, {"DELETE", "/api/v1/themes/" + theme.ID},
		{"DELETE", "/api/v1/assets/" + asset.ID},
		{"GET", S + sa.ID}, {"DELETE", S + sa.ID}, {"POST", S + sa.ID + "/control"}, {"POST", S + sa.ID + "/end"},
		{"GET", S + sa.ID + "/stream"}, {"GET", S + sa.ID + "/results"}, {"GET", S + sa.ID + "/export"},
		{"POST", S + sa.ID + "/to-slides"},
	} {
		body := `{"title":"pwned","type":"content","config":{"title":"x"},"action":"next","ids":[],"name":"x"}`
		if strings.Contains(rt.path, "/themes/") {
			body = `{"name":"pwned","config":{}}`
		} else if strings.HasSuffix(rt.path, "/control") {
			body = `{"action":"next"}`
		} else if strings.HasSuffix(rt.path, "/order") {
			body = `{"ids":[]}`
		} else if strings.Contains(rt.path, "/slides/") {
			body = `{"config":{"title":"pwned"}}`
		} else if rt.method == "PUT" || strings.HasSuffix(rt.path, "/slides") {
			body = `{"title":"pwned"}`
		}
		r := bob.do(rt.method, rt.path, body)
		if r.code != http.StatusNotFound {
			t.Errorf("bob %s %s: want 404, got %s", rt.method, rt.path, r)
		}
	}
	// Bob cannot attach Alice's private theme.
	expect(t, bob.post("/api/v1/presentations", obj{"title": "x", "theme_id": theme.ID}), http.StatusBadRequest, "create with foreign theme")
	expect(t, bob.put(P+pb.ID, obj{"theme_id": theme.ID}), http.StatusBadRequest, "update with foreign theme")

	// Listings are owner-scoped, even with ?all=1.
	for _, p := range []string{"/api/v1/presentations", "/api/v1/presentations?all=1", "/api/v1/sessions?all=1", "/api/v1/sessions?presentation=" + pa.ID, "/api/v1/themes", "/api/v1/assets"} {
		r := must(t, bob.get(p), http.StatusOK)
		for _, id := range []string{pa.ID, sa.ID, theme.ID, asset.ID} {
			if strings.Contains(string(r.body), id) {
				t.Errorf("bob's listing %s leaks %s", p, id)
			}
		}
	}

	// Nothing changed for Alice.
	var after presJSON
	must(t, alice.get(P+pa.ID), http.StatusOK).decode(t, &after)
	if after.Title != "Alice deck" || len(after.Slides) != 2 {
		t.Errorf("alice's deck modified: %+v", after)
	}

	// Admins can read and manage anyone's content.
	expect(t, admin.get(P+pa.ID), http.StatusOK, "admin get")
	expect(t, admin.put(P+pa.ID, obj{"title": "Moderated"}), http.StatusOK, "admin update")
	expect(t, admin.get(P+pa.ID+"/export"), http.StatusOK, "admin export deck")
	expect(t, admin.get(S+sa.ID), http.StatusOK, "admin get session")
	expect(t, admin.get(S+sa.ID+"/results"), http.StatusOK, "admin results")
	expect(t, admin.control(t, sa.ID, obj{"action": "reveal"}), http.StatusOK, "admin control")
	if !strings.Contains(string(must(t, admin.get("/api/v1/presentations?all=1"), http.StatusOK).body), pa.ID) {
		t.Error("admin ?all=1 does not list alice's deck")
	}
	if !strings.Contains(string(must(t, admin.get("/api/v1/sessions?all=1"), http.StatusOK).body), sa.ID) {
		t.Error("admin ?all=1 does not list alice's session")
	}
	// Personal themes stay personal even for admins (only shared themes are instance-managed).
	expect(t, admin.put("/api/v1/themes/"+theme.ID, obj{"name": "x", "config": obj{}}), http.StatusNotFound, "admin edit personal theme")
	expect(t, admin.del("/api/v1/assets/"+asset.ID), http.StatusOK, "admin delete asset")
	expect(t, admin.del(S+sa.ID), http.StatusOK, "admin delete session")
	expect(t, admin.del(P+pa.ID), http.StatusOK, "admin delete presentation")
}

func TestSecurity_Headers(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, p := range []string{"/healthz", "/api/v1/info", "/", "/api/v1/nope"} {
		r := e.client().get(p)
		h := r.hdr
		csp := h.Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-eval") || !strings.Contains(csp, "object-src 'none'") ||
			!strings.Contains(csp, "frame-ancestors 'self'") {
			t.Errorf("%s: weak CSP %q", p, csp)
		}
		for k, v := range map[string]string{
			"X-Content-Type-Options": "nosniff", "X-Frame-Options": "SAMEORIGIN",
			"Referrer-Policy": "strict-origin-when-cross-origin", "Cross-Origin-Opener-Policy": "same-origin",
		} {
			if h.Get(k) != v {
				t.Errorf("%s: %s=%q, want %q", p, k, h.Get(k), v)
			}
		}
		if h.Get("Strict-Transport-Security") != "" {
			t.Errorf("%s: HSTS sent over plain HTTP config", p)
		}
		if h.Get("X-Request-ID") == "" {
			t.Errorf("%s: no request id", p)
		}
		if h.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: CORS header without dev origin", p)
		}
	}
	// JSON API responses are never cached.
	if cc := e.client().get("/api/v1/info").hdr.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("api Cache-Control = %q", cc)
	}
}

func TestSecurity_HSTSAndSecureCookieWhenSecure(t *testing.T) {
	t.Parallel()
	yes := true
	e := newEnv(t, func(c *config.Config) { c.Auth.CookieSecure = &yes })
	if h := e.client().get("/healthz").hdr.Get("Strict-Transport-Security"); !strings.Contains(h, "max-age=") {
		t.Errorf("HSTS missing: %q", h)
	}
	u := e.user("presenter")
	_, r := e.login(u.Email, testPassword)
	must(t, r, http.StatusOK)
	var found bool
	for _, c := range r.cookies {
		if c.Name == "plenum_session" {
			found = true
			if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
				t.Errorf("session cookie flags: %+v", c)
			}
		}
	}
	if !found {
		t.Error("no session cookie")
	}
}

func TestSecurity_DevCORSOriginOnlyForConfiguredOrigin(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Server.DevCORSOrigin = "http://localhost:5173" })
	r := e.client().do("OPTIONS", "/api/v1/presentations", nil, withHeader("Origin", "http://localhost:5173"))
	expect(t, r, http.StatusNoContent, "preflight")
	if r.hdr.Get("Access-Control-Allow-Origin") != "http://localhost:5173" || r.hdr.Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("cors headers: %v", r.hdr)
	}
	if !strings.Contains(r.hdr.Get("Content-Security-Policy"), "connect-src 'self' http://localhost:5173") {
		t.Errorf("csp connect-src: %q", r.hdr.Get("Content-Security-Policy"))
	}
	r = e.client().get("/healthz", withHeader("Origin", "https://evil.example"))
	if r.hdr.Get("Access-Control-Allow-Origin") != "" {
		t.Error("CORS granted to foreign origin")
	}
}

func TestSecurity_SessionCookieFlagsAndLogout(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.user("presenter")
	c, r := e.login("  "+strings.ToUpper(u.Email)+" ", testPassword) // whitespace + case in email
	must(t, r, http.StatusOK)
	var sc *http.Cookie
	for _, x := range r.cookies {
		if x.Name == "plenum_session" {
			sc = x
		}
	}
	if sc == nil || !sc.HttpOnly || sc.SameSite != http.SameSiteLaxMode || sc.Path != "/" || sc.Secure {
		t.Fatalf("session cookie: %+v", sc)
	}
	// Session token is stored hashed only.
	if _, err := e.st.UserSessionByHash(context.Background(), sc.Value); err == nil {
		t.Error("raw session token usable as DB key")
	}
	var me meJSON
	must(t, c.get("/api/v1/auth/me"), http.StatusOK).decode(t, &me)
	if me.CSRF == "" || me.User.Email != u.Email {
		t.Errorf("me: %+v", me)
	}
	must(t, c.post("/api/v1/auth/logout", nil), http.StatusOK)
	expect(t, c.get("/api/v1/auth/me"), http.StatusUnauthorized, "me after logout")
	// Replaying the old cookie after logout does not work.
	old := e.client()
	expect(t, old.get("/api/v1/auth/me", withHeader("Cookie", "plenum_session="+sc.Value)), http.StatusUnauthorized, "replayed cookie")
	// Audit trail has the login and logout.
	for _, a := range []string{"auth.login", "auth.logout"} {
		if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: a}); len(l) == 0 {
			t.Errorf("no %s audit entry", a)
		}
	}
}

func TestSecurity_Login_UniformErrorAndDisabledUser(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.user("presenter")
	_, unknown := e.login("nobody@example.com", testPassword)
	_, wrong := e.login(u.Email, "Wrong-Password-1")
	if unknown.code != http.StatusUnauthorized || wrong.code != http.StatusUnauthorized || string(unknown.body) != string(wrong.body) {
		t.Errorf("non-uniform login errors: %s vs %s", unknown, wrong)
	}
	d := e.user("presenter")
	d.Disabled = true
	if err := e.st.UpdateUser(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	_, dis := e.login(d.Email, testPassword)
	if dis.code != http.StatusUnauthorized || string(dis.body) != string(wrong.body) {
		t.Errorf("disabled user login: %s", dis)
	}
	// A disabled user's existing session stops working too.
	c := e.as(d)
	expect(t, c.get("/api/v1/auth/me"), http.StatusUnauthorized, "disabled user's session")
	// Overlong credentials are rejected without hashing.
	_, long := e.login(strings.Repeat("a", 300)+"@example.com", "x")
	expect(t, long, http.StatusBadRequest, "overlong email")
	_, longPw := e.login(u.Email, strings.Repeat("p", 2000))
	expect(t, longPw, http.StatusBadRequest, "overlong password")
}

func TestSecurity_Login_Lockout(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Auth.LockoutThreshold = 2; c.Auth.LockoutDuration = time.Hour })
	u := e.user("presenter")
	for i := 0; i < 2; i++ {
		_, r := e.login(u.Email, "Wrong-Password-1")
		expect(t, r, http.StatusUnauthorized, "bad password")
	}
	_, r := e.login(u.Email, testPassword)
	expect(t, r, http.StatusUnauthorized, "correct password while locked out")
	if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "auth.lockout"}); len(l) != 1 {
		t.Errorf("lockout audit entries: %d", len(l))
	}
	// An admin password reset clears the lock.
	admin := e.admin()
	must(t, admin.put("/api/v1/admin/users/"+u.ID, obj{"password": "Another-Pass-77"}), http.StatusOK)
	_, r = e.login(u.Email, "Another-Pass-77")
	expect(t, r, http.StatusOK, "login after admin reset")
}

func TestSecurity_Login_RateLimit(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Limits.LoginPerMinute = 3 })
	c := e.client()
	for i := 0; i < 3; i++ {
		// Cheap requests still consume the per-IP budget.
		expect(t, c.post("/api/v1/auth/login", "x", withHeader("Content-Type", "text/plain")), http.StatusUnsupportedMediaType, "malformed login")
	}
	r := c.post("/api/v1/auth/login", obj{"email": "a@example.com", "password": "x"})
	expect(t, r, http.StatusTooManyRequests, "login flood")
	expect(t, c.get("/api/v1/auth/oidc/login"), http.StatusNotFound, "oidc disabled")
	if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "auth.login"}); len(l) == 0 || !strings.Contains(string(l[0].Details), "rate_limited") {
		t.Errorf("rate limit not audited: %+v", l)
	}
}

func TestSecurity_Login_PerAccountRateLimitBehindTrustedProxy(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) {
		c.Limits.LoginPerMinute = 2
		c.Server.TrustedProxies = []string{"127.0.0.0/8"}
	})
	c := e.client()
	codes := []int{}
	for i, ip := range []string{"198.51.100.1", "198.51.100.2", "198.51.100.3"} {
		r := c.post("/api/v1/auth/login", obj{"email": "victim@example.com", "password": "guess" + string(rune('0'+i))},
			withHeader("X-Forwarded-For", ip))
		codes = append(codes, r.code)
	}
	if codes[0] != 401 || codes[1] != 401 || codes[2] != 429 {
		t.Errorf("per-account limiter across IPs: %v", codes)
	}
}

func TestSecurity_LocalLoginDisabled(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Auth.LocalLogin = false })
	_, r := e.login("a@example.com", testPassword)
	expect(t, r, http.StatusForbidden, "local login disabled")
}

func TestSecurity_PasswordChange_RevokesOtherSessions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.user("presenter")
	s1, s2 := e.as(u), e.as(u)
	expect(t, s1.post("/api/v1/auth/password", obj{"current": "nope", "new": "Brand-New-Pass-9"}), http.StatusUnauthorized, "wrong current password")
	expect(t, s1.post("/api/v1/auth/password", obj{"current": testPassword, "new": "short"}), http.StatusBadRequest, "weak new password")
	r := must(t, s1.post("/api/v1/auth/password", obj{"current": testPassword, "new": "Brand-New-Pass-9"}), http.StatusOK)
	var me meJSON
	r.decode(t, &me)
	s1.csrf = me.CSRF
	expect(t, s2.get("/api/v1/auth/me"), http.StatusUnauthorized, "other session after password change")
	expect(t, s1.get("/api/v1/auth/me"), http.StatusOK, "current session after password change")
	expect(t, s1.post("/api/v1/presentations", obj{}), http.StatusCreated, "current session can still write")
	if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "auth.password_change"}); len(l) != 2 {
		t.Errorf("password change audit entries: %d", len(l))
	}
}

func TestSecurity_Metrics(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	anon := e.client()
	expect(t, anon.get("/metrics"), http.StatusUnauthorized, "metrics anonymous")
	expect(t, anon.get("/metrics", withHeader("Authorization", "Bearer wrong")), http.StatusUnauthorized, "metrics wrong token")
	expect(t, anon.get("/metrics", withHeader("Authorization", e.cfg.Monitoring.Token)), http.StatusUnauthorized, "metrics token without Bearer")
	r := must(t, anon.get("/metrics", withHeader("Authorization", "Bearer "+e.cfg.Monitoring.Token)), http.StatusOK)
	if !strings.HasPrefix(r.hdr.Get("Content-Type"), "text/plain") {
		t.Errorf("content-type %q", r.hdr.Get("Content-Type"))
	}
	for _, want := range []string{"plenum_http_requests_total{", "plenum_http_request_duration_seconds_bucket{", "plenum_live_rooms", "plenum_goroutines", `route="GET /healthz"`} {
		if want == `route="GET /healthz"` {
			anon.get("/healthz")
			r = anon.get("/metrics", withHeader("Authorization", "Bearer "+e.cfg.Monitoring.Token))
		}
		if !strings.Contains(string(r.body), want) {
			t.Errorf("metrics missing %q", want)
		}
	}
	expect(t, anon.get("/api/v1/admin/overview", withHeader("Authorization", "Bearer "+e.cfg.Monitoring.Token)), http.StatusOK, "overview with token")
	expect(t, e.admin().get("/metrics"), http.StatusOK, "metrics as admin")
	expect(t, e.presenter().get("/metrics"), http.StatusForbidden, "metrics as presenter")

	off := newEnv(t, func(c *config.Config) { c.Monitoring.MetricsEnabled = false; c.Monitoring.Token = "" })
	expect(t, off.client().get("/metrics", withHeader("Authorization", "Bearer ")), http.StatusUnauthorized, "empty token never matches")
	expect(t, off.admin().get("/metrics"), http.StatusNotFound, "metrics disabled")
}
