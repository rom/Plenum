package auth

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
)

// fakeIdP is a minimal OpenID provider: discovery, JWKS and a token
// endpoint that issues RS256 ID tokens with configurable claims.
type fakeIdP struct {
	srv    *httptest.Server
	key    *rsa.PrivateKey
	mu     sync.Mutex
	claims map[string]any
	codes  map[string]string // code -> PKCE challenge
	nonce  string
}

func newFakeIdP(t *testing.T) *fakeIdP {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIdP{key: key, codes: map[string]string{}}
	mux := http.NewServeMux()
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	iss := f.srv.URL
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"issuer": iss, "authorization_endpoint": iss + "/authorize", "token_endpoint": iss + "/token",
			"jwks_uri": iss + "/jwks", "id_token_signing_alg_values_supported": []string{"RS256"},
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		b64 := base64.RawURLEncoding.EncodeToString
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1", "alg": "RS256", "use": "sig",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		f.mu.Lock()
		challenge, ok := f.codes[r.Form.Get("code")]
		claims := map[string]any{}
		for k, v := range f.claims {
			claims[k] = v
		}
		f.mu.Unlock()
		if !ok || PKCEChallenge(r.Form.Get("code_verifier")) != challenge {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return
		}
		base := map[string]any{"iss": iss, "aud": "plenum", "sub": "user-1", "exp": time.Now().Add(time.Hour).Unix(),
			"iat": time.Now().Unix(), "nonce": f.nonce}
		for k, v := range claims {
			base[k] = v
		}
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600}
		if _, omit := claims["__no_id_token"]; !omit {
			resp["id_token"] = f.sign(t, base)
		}
		json.NewEncoder(w).Encode(resp)
	})
	return f
}

func (f *fakeIdP) sign(t *testing.T, claims map[string]any) string {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	in := enc(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"}) + "." + enc(claims)
	sum := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return in + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func (f *fakeIdP) cfg() config.OIDC {
	return config.OIDC{Enabled: true, Name: "Test IdP", Issuer: f.srv.URL, ClientID: "plenum", ClientSecret: "s",
		RedirectURL: "https://plenum.test/cb", Scopes: []string{"openid", "email"}, RoleClaim: "groups",
		RoleMapping: map[string]string{"staff": "presenter", "it-admins": "admin", "auditors": "analyst"}, DefaultRole: ""}
}

// login runs AuthURL + Exchange as the browser and server would.
func (f *fakeIdP) login(t *testing.T, o *OIDC, claims map[string]any, nonceSeen string) (*Identity, error) {
	t.Helper()
	ctx := context.Background()
	verifier := RandomToken(32)
	u, err := o.AuthURL(ctx, "state-1", "nonce-1", verifier)
	if err != nil {
		return nil, err
	}
	pu, _ := url.Parse(u)
	q := pu.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("nonce") != "nonce-1" || q.Get("state") != "state-1" {
		t.Fatalf("auth url %s", u)
	}
	f.mu.Lock()
	f.codes["code-1"] = q.Get("code_challenge")
	f.claims = claims
	f.nonce = nonceSeen
	f.mu.Unlock()
	return o.Exchange(ctx, "code-1", verifier, "nonce-1")
}

func TestOIDC_Success(t *testing.T) {
	f := newFakeIdP(t)
	o := NewOIDC(f.cfg())
	if o.Name() != "Test IdP" {
		t.Fatal("name")
	}
	id, err := f.login(t, o, map[string]any{"email": "Ada@Example.COM", "email_verified": true, "name": "Ada", "groups": []any{"staff", "it-admins"}, "amr": []any{"pwd", "mfa"}}, "nonce-1")
	if err != nil {
		t.Fatal(err)
	}
	if id.Email != "ada@example.com" || id.Role != RoleAdmin || id.Name != "Ada" || id.Subject != f.srv.URL+"|user-1" {
		t.Fatalf("%+v", id)
	}
	if id.MFA {
		t.Fatal("MFA trusted without trust_mfa_claim")
	}
}

func TestOIDC_TrustMFA(t *testing.T) {
	f := newFakeIdP(t)
	c := f.cfg()
	c.TrustMFAClaim = true
	id, err := f.login(t, NewOIDC(c), map[string]any{"email": "a@x.se", "groups": "staff", "amr": "otp"}, "nonce-1")
	if err != nil || !id.MFA || id.Role != RolePresenter {
		t.Fatalf("%+v %v", id, err)
	}
	id, err = f.login(t, NewOIDC(c), map[string]any{"email": "a@x.se", "groups": "staff", "amr": []any{"pwd", 7}}, "nonce-1")
	if err != nil || id.MFA {
		t.Fatalf("pwd-only marked MFA: %+v %v", id, err)
	}
}

func TestOIDC_Negative(t *testing.T) {
	f := newFakeIdP(t)
	cases := map[string]struct {
		claims map[string]any
		nonce  string
		cfg    func(*config.OIDC)
	}{
		"nonce mismatch":   {map[string]any{"email": "a@x.se", "groups": "staff"}, "other", nil},
		"unverified email": {map[string]any{"email": "a@x.se", "email_verified": false, "groups": "staff"}, "nonce-1", nil},
		"no email":         {map[string]any{"groups": "staff"}, "nonce-1", nil},
		"no role":          {map[string]any{"email": "a@x.se", "groups": []any{"visitors"}}, "nonce-1", nil},
		"domain":           {map[string]any{"email": "a@evil.com", "groups": "staff"}, "nonce-1", func(c *config.OIDC) { c.AllowedDomains = []string{"example.com"} }},
		"wrong audience":   {map[string]any{"email": "a@x.se", "groups": "staff", "aud": "someone-else"}, "nonce-1", nil},
		"expired":          {map[string]any{"email": "a@x.se", "groups": "staff", "exp": time.Now().Add(-time.Hour).Unix()}, "nonce-1", nil},
		"no id token":      {map[string]any{"__no_id_token": true}, "nonce-1", nil},
	}
	for name, c := range cases {
		cfg := f.cfg()
		if c.cfg != nil {
			c.cfg(&cfg)
		}
		if id, err := f.login(t, NewOIDC(cfg), c.claims, c.nonce); err == nil {
			t.Errorf("%s: accepted %+v", name, id)
		}
	}
}

func TestOIDC_AllowedDomainAndDefaultRole(t *testing.T) {
	f := newFakeIdP(t)
	cfg := f.cfg()
	cfg.AllowedDomains = []string{"Example.com"}
	cfg.DefaultRole = RoleAnalyst
	id, err := f.login(t, NewOIDC(cfg), map[string]any{"email": "b@example.com"}, "nonce-1")
	if err != nil || id.Role != RoleAnalyst {
		t.Fatalf("%+v %v", id, err)
	}
}

func TestOIDC_BadCodeAndDiscoveryFailure(t *testing.T) {
	f := newFakeIdP(t)
	o := NewOIDC(f.cfg())
	if _, err := o.Exchange(context.Background(), "unknown", "v", "n"); err == nil || !strings.Contains(err.Error(), "exchange") {
		t.Fatalf("bad code: %v", err)
	}
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	cfg := f.cfg()
	cfg.Issuer = dead.URL
	o = NewOIDC(cfg)
	if _, err := o.AuthURL(context.Background(), "s", "n", "v"); err == nil {
		t.Fatal("discovery failure not reported")
	}
	if _, err := o.Exchange(context.Background(), "c", "v", "n"); err == nil {
		t.Fatal("discovery failure not reported on exchange")
	}
}

func TestClaimStrings(t *testing.T) {
	if got := claimStrings("a"); len(got) != 1 {
		t.Fatal()
	}
	if got := claimStrings([]any{"a", 1, "b"}); len(got) != 2 {
		t.Fatal(got)
	}
	if claimStrings(42) != nil {
		t.Fatal()
	}
}
