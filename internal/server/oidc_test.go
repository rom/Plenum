package server

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

var (
	idpKeyOnce sync.Once
	idpKey     *rsa.PrivateKey
)

// fakeIdP is a minimal OpenID Connect provider (discovery, JWKS, token endpoint).
type fakeIdP struct {
	srv         *httptest.Server
	mu          sync.Mutex
	claims      map[string]any
	tokenStatus int
}

func newFakeIdP(t *testing.T) *fakeIdP {
	idpKeyOnce.Do(func() {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		idpKey = k
	})
	f := &fakeIdP{tokenStatus: 200}
	mux := http.NewServeMux()
	b64 := base64.RawURLEncoding.EncodeToString
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		u := f.srv.URL
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": u, "authorization_endpoint": u + "/auth", "token_endpoint": u + "/token", "jwks_uri": u + "/jwks",
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "kid": "k1", "use": "sig", "alg": "RS256",
			"n": b64(idpKey.N.Bytes()), "e": b64(big.NewInt(int64(idpKey.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		claims, status := f.claims, f.tokenStatus
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if status != 200 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		out := map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600}
		if claims != nil {
			hdr := b64([]byte(`{"alg":"RS256","kid":"k1","typ":"JWT"}`))
			js, _ := json.Marshal(claims)
			signing := hdr + "." + b64(js)
			sum := sha256.Sum256([]byte(signing))
			sig, _ := rsa.SignPKCS1v15(rand.Reader, idpKey, crypto.SHA256, sum[:])
			out["id_token"] = signing + "." + b64(sig)
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIdP) config(c *config.Config) {
	c.Auth.OIDC.Enabled = true
	c.Auth.OIDC.Issuer = f.srv.URL
	c.Auth.OIDC.ClientID = "plenum"
	c.Auth.OIDC.ClientSecret = "secret"
	c.Auth.OIDC.RedirectURL = "http://plenum.test/api/v1/auth/oidc/callback"
	c.Auth.OIDC.RoleMapping = map[string]string{"plenum-admins": "admin", "plenum-auditors": "auditor"}
}

// login runs the browser flow and returns the client and the callback response.
func (f *fakeIdP) login(t *testing.T, e *env, claims map[string]any, mutate func(state, nonce string) (string, string)) (*client, *resp) {
	t.Helper()
	c := e.client()
	r := must(t, c.get("/api/v1/auth/oidc/login"), http.StatusFound)
	loc, err := url.Parse(r.hdr.Get("Location"))
	if err != nil || !strings.HasPrefix(loc.String(), f.srv.URL+"/auth") {
		t.Fatalf("redirect: %v %v", loc, err)
	}
	q := loc.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("client_id") != "plenum" {
		t.Errorf("auth request lacks PKCE/client: %v", q)
	}
	for _, ck := range r.cookies {
		if ck.Name == oidcCookie && (!ck.HttpOnly || ck.Path != "/api/v1/auth/oidc/") {
			t.Errorf("oidc cookie flags: %+v", ck)
		}
	}
	state, nonce := q.Get("state"), q.Get("nonce")
	if mutate != nil {
		state, nonce = mutate(state, nonce)
	}
	now := time.Now().Unix()
	full := map[string]any{"iss": f.srv.URL, "aud": "plenum", "iat": now, "exp": now + 300, "nonce": nonce}
	for k, v := range claims {
		full[k] = v
	}
	f.mu.Lock()
	f.claims = full
	f.mu.Unlock()
	cb := c.get("/api/v1/auth/oidc/callback?code=authcode&state=" + url.QueryEscape(state))
	return c, cb
}

func ssoFailed(r *resp) bool {
	return r.code == http.StatusFound && r.hdr.Get("Location") == "/login?error=sso"
}

func TestOIDC_LoginProvisioningLinkingAndRoles(t *testing.T) {
	t.Parallel()
	f := newFakeIdP(t)
	e := newEnv(t, f.config, func(c *config.Config) { c.Auth.MFA.RequiredRoles = []string{"admin"} })
	if info := e.client().get("/api/v1/info").m(t); info["oidc"] != true {
		t.Errorf("info.oidc: %v", info["oidc"])
	}

	// New user, auto-provisioned with a mapped role; IdP MFA is trusted.
	c, r := f.login(t, e, map[string]any{"sub": "u-1", "email": "Sso.User@Example.com", "email_verified": true, "name": "Sso User",
		"groups": []string{"staff", "plenum-admins"}, "amr": []string{"pwd", "mfa"}}, nil)
	if r.code != http.StatusFound || r.hdr.Get("Location") != "/app" {
		t.Fatalf("callback: %s %v", r, r.hdr)
	}
	var me meJSON
	must(t, c.get("/api/v1/auth/me"), http.StatusOK).decode(t, &me)
	if me.User.Role != "admin" || me.MFARequired || me.MFAEnrollment {
		t.Errorf("provisioned admin: %+v", me)
	}
	expect(t, c.get("/api/v1/admin/users"), http.StatusOK, "admin API via SSO")
	// Same subject again: existing account, no new user.
	_, r = f.login(t, e, map[string]any{"sub": "u-1", "email": "sso.user@example.com", "groups": "plenum-admins", "acr": "urn:mfa"}, nil)
	if r.hdr.Get("Location") != "/app" {
		t.Errorf("second login: %s", r)
	}
	// Without IdP MFA an admin must still enrol locally.
	c, _ = f.login(t, e, map[string]any{"sub": "u-1", "email": "sso.user@example.com", "groups": []string{"plenum-admins"}}, nil)
	must(t, c.get("/api/v1/auth/me"), http.StatusOK).decode(t, &me)
	if !me.MFAEnrollment {
		t.Errorf("admin without IdP MFA: %+v", me)
	}
	// Role sync: the IdP now says auditor.
	c, _ = f.login(t, e, map[string]any{"sub": "u-1", "email": "sso.user@example.com", "groups": []string{"plenum-auditors"}}, nil)
	must(t, c.get("/api/v1/auth/me"), http.StatusOK).decode(t, &me)
	if me.User.Role != "auditor" {
		t.Errorf("role not synced: %+v", me.User)
	}

	// Linking to an existing local account requires a verified email.
	local := e.user("presenter")
	_, r = f.login(t, e, map[string]any{"sub": "u-2", "email": local.Email, "email_verified": false}, nil)
	if !ssoFailed(r) {
		t.Errorf("unverified email linked: %s", r)
	}
	c, r = f.login(t, e, map[string]any{"sub": "u-2", "email": local.Email, "email_verified": true}, nil)
	if r.hdr.Get("Location") != "/app" {
		t.Fatalf("verified link: %s", r)
	}
	must(t, c.get("/api/v1/auth/me"), http.StatusOK).decode(t, &me)
	if me.User.ID != local.ID {
		t.Errorf("linked to %s, want %s", me.User.ID, local.ID)
	}
	// Disabled accounts are refused.
	local.Disabled = true
	linked, _ := e.st.UserByID(context.Background(), local.ID)
	linked.Disabled = true
	_ = e.st.UpdateUser(context.Background(), linked)
	_, r = f.login(t, e, map[string]any{"sub": "u-2", "email": local.Email}, nil)
	if !ssoFailed(r) {
		t.Errorf("disabled user logged in via SSO: %s", r)
	}
	for _, a := range []string{"user.provisioned", "user.role_sync"} {
		if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: a}); len(l) == 0 {
			t.Errorf("no %s audit entry", a)
		}
	}
}

func TestOIDC_NegativeCallbacks(t *testing.T) {
	t.Parallel()
	f := newFakeIdP(t)
	e := newEnv(t, f.config, func(c *config.Config) {
		c.Auth.OIDC.AutoProvision = false
		c.Auth.OIDC.AllowedDomains = []string{"example.com"}
	})
	ok := map[string]any{"sub": "x", "email": "new@example.com", "email_verified": true}
	// Not provisioned.
	if _, r := f.login(t, e, ok, nil); !ssoFailed(r) {
		t.Errorf("unprovisioned: %s", r)
	}
	// Wrong state (login CSRF).
	if _, r := f.login(t, e, ok, func(s, n string) (string, string) { return s + "x", n }); !ssoFailed(r) {
		t.Errorf("state mismatch: %s", r)
	}
	// Wrong nonce (token replay).
	if _, r := f.login(t, e, ok, func(s, n string) (string, string) { return s, "other" }); !ssoFailed(r) {
		t.Errorf("nonce mismatch: %s", r)
	}
	// Domain not allowed.
	if _, r := f.login(t, e, map[string]any{"sub": "y", "email": "a@evil.example"}, nil); !ssoFailed(r) {
		t.Errorf("foreign domain: %s", r)
	}
	// Token endpoint failure.
	f.mu.Lock()
	f.tokenStatus = 400
	f.mu.Unlock()
	if _, r := f.login(t, e, ok, nil); !ssoFailed(r) {
		t.Errorf("token error: %s", r)
	}
	f.mu.Lock()
	f.tokenStatus = 200
	f.mu.Unlock()
	// No state cookie at all / IdP-reported error.
	anon := e.client()
	if r := anon.get("/api/v1/auth/oidc/callback?state=a&code=b"); !ssoFailed(r) {
		t.Errorf("missing cookie: %s", r)
	}
	c := e.client()
	r := must(t, c.get("/api/v1/auth/oidc/login"), http.StatusFound)
	loc, _ := url.Parse(r.hdr.Get("Location"))
	if r := c.get("/api/v1/auth/oidc/callback?error=access_denied&state=" + loc.Query().Get("state")); !ssoFailed(r) {
		t.Errorf("idp error: %s", r)
	}
	// Malformed state cookie.
	bad := e.client()
	if r := bad.get("/api/v1/auth/oidc/callback?state=a", withHeader("Cookie", oidcCookie+"=a.b")); !ssoFailed(r) {
		t.Errorf("malformed cookie: %s", r)
	}
	if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "auth.login"}); len(l) < 8 {
		t.Errorf("failed SSO logins audited: %d", len(l))
	}
	// SSO disabled: endpoints are 404.
	plain := newEnv(t)
	expect(t, plain.client().get("/api/v1/auth/oidc/callback?state=x"), http.StatusNotFound, "callback without SSO")
}

func TestResilience_OIDCIssuerUnreachable(t *testing.T) {
	t.Parallel()
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	e := newEnv(t, func(c *config.Config) {
		c.Auth.OIDC.Enabled = true
		c.Auth.OIDC.Issuer = deadURL
		c.Auth.OIDC.ClientID = "plenum"
		c.Limits.LoginPerMinute = 5
	})
	r := e.client().get("/api/v1/auth/oidc/login")
	if r.code != http.StatusServiceUnavailable || strings.Contains(string(r.body), "127.0.0.1") {
		t.Errorf("oidc login with dead issuer: %s", r)
	}
	if r := e.client().get("/api/v1/auth/oidc/callback?state=s", withHeader("Cookie", oidcCookie+"=s.n.v")); !ssoFailed(r) {
		t.Errorf("callback with dead issuer: %s", r)
	}
	// Local login keeps working.
	u := e.user("presenter")
	_, lr := e.login(u.Email, testPassword)
	expect(t, lr, http.StatusOK, "local login while IdP is down")
	// The SSO start endpoint is rate limited like password login.
	c := e.client()
	saw := false
	for i := 0; i < 10; i++ {
		if c.get("/api/v1/auth/oidc/login").code == http.StatusTooManyRequests {
			saw = true
			break
		}
	}
	if !saw {
		t.Error("oidc login never rate limited")
	}
}
