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

// RFC 7636 Appendix B. (The verifier is the base64url of the 32 octets listed there.)
func TestPKCEChallenge_RFC7636Vector(t *testing.T) {
	if got := PKCEChallenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("got %s", got)
	}
	if PKCEChallenge("") != "47DEQpj8HBSa-_TImW-5JCeuQeRkm5NMpJWZG3hSuFU" {
		t.Error("empty verifier")
	}
	if strings.ContainsAny(PKCEChallenge("åäö😀"), "+/=") {
		t.Error("not base64url without padding")
	}
}

func TestMapRole_Logical(t *testing.T) {
	o := &OIDCProvider{cfg: config.OIDC{RoleMapping: map[string]string{
		"staff": "presenter", "audit": "auditor", "it-admins": "admin", "weird": "superuser",
	}}}
	cases := []struct {
		groups   []string
		fallback string
		want     string
	}{
		{nil, "presenter", "presenter"},
		{[]string{}, "", ""},
		{[]string{"unknown"}, "auditor", "auditor"},
		{[]string{"audit"}, "presenter", "auditor"},
		{[]string{"audit", "staff"}, "", "presenter"},
		{[]string{"staff", "it-admins", "audit"}, "", "admin"},
		{[]string{"it-admins", "staff"}, "", "admin"},
		{[]string{"IT-ADMINS"}, "presenter", "presenter"}, // case-sensitive
		{[]string{"weird"}, "presenter", "presenter"},     // unknown mapped role never wins
		{[]string{" staff"}, "x", "x"},
	}
	for _, c := range cases {
		if got := o.MapRole(c.groups, c.fallback); got != c.want {
			t.Errorf("MapRole(%v, %q) = %q, want %q", c.groups, c.fallback, got, c.want)
		}
	}
}

// --- Fake identity provider ----------------------------------------------------

type fakeIdP struct {
	srv      *httptest.Server
	key      *rsa.PrivateKey
	signWith *rsa.PrivateKey // override to produce bad signatures
	mu       sync.Mutex
	claims   map[string]map[string]any // code -> claims
	noIDTok  map[string]bool
	verifier map[string]string // code -> expected PKCE verifier
	failDisc bool
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIdP{key: key, claims: map[string]map[string]any{}, noIDTok: map[string]bool{}, verifier: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		if f.failDisc {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": f.srv.URL, "authorization_endpoint": f.srv.URL + "/authorize",
			"token_endpoint": f.srv.URL + "/token", "jwks_uri": f.srv.URL + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1", "use": "sig", "alg": "RS256",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		code := r.Form.Get("code")
		f.mu.Lock()
		claims, ok := f.claims[code]
		wantVerifier := f.verifier[code]
		noID := f.noIDTok[code]
		f.mu.Unlock()
		if !ok || r.Form.Get("grant_type") != "authorization_code" || (wantVerifier != "" && r.Form.Get("code_verifier") != wantVerifier) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		resp := map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600}
		if !noID {
			resp["id_token"] = f.sign(t, claims)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIdP) sign(t *testing.T, claims map[string]any) string {
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
	body, _ := json.Marshal(claims)
	input := b64(hdr) + "." + b64(body)
	h := sha256.Sum256([]byte(input))
	k := f.key
	if f.signWith != nil {
		k = f.signWith
	}
	sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, h[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + b64(sig)
}

func (f *fakeIdP) base(over map[string]any) map[string]any {
	now := time.Now()
	c := map[string]any{
		"iss": f.srv.URL, "sub": "user-1", "aud": "plenum", "exp": now.Add(time.Hour).Unix(),
		"iat": now.Unix(), "nonce": "n-123", "email": "asa@example.se", "name": "Åsa Öberg",
		"email_verified": true,
	}
	for k, v := range over {
		if v == nil {
			delete(c, k)
		} else {
			c[k] = v
		}
	}
	return c
}

func (f *fakeIdP) code(code string, claims map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.claims[code] = claims
	f.verifier[code] = "verifier-" + code
}

func newProvider(t *testing.T, f *fakeIdP, mod func(*config.OIDC)) *OIDCProvider {
	t.Helper()
	cfg := config.Default().Auth.OIDC
	cfg.Issuer, cfg.ClientID, cfg.ClientSecret = f.srv.URL, "plenum", "secret"
	cfg.RedirectURL = "https://plenum.example/cb"
	cfg.DisplayName = "Fake IdP"
	if mod != nil {
		mod(&cfg)
	}
	p, err := NewOIDCProvider(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOIDC_NewProvider_AuthURL(t *testing.T) {
	f := newFakeIdP(t)
	p := newProvider(t, f, func(c *config.OIDC) { c.Scopes = []string{"email"} })
	if p.DisplayName() != "Fake IdP" {
		t.Error("display name")
	}
	u, err := url.Parse(p.AuthURL("st", "no", "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Path != "/authorize" || q.Get("state") != "st" || q.Get("nonce") != "no" ||
		q.Get("code_challenge") != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" || q.Get("code_challenge_method") != "S256" ||
		q.Get("client_id") != "plenum" || q.Get("response_type") != "code" {
		t.Errorf("auth url: %s", u)
	}
	if q.Get("scope") != "openid email" {
		t.Errorf("openid scope not prepended: %q", q.Get("scope"))
	}
	if strings.Contains(u.String(), "secret") || strings.Contains(u.String(), "verifier") && !strings.Contains(u.String(), "code_challenge") {
		t.Error("secret or verifier leaked into auth URL")
	}
	p2 := newProvider(t, f, nil)
	if q := mustQuery(t, p2.AuthURL("s", "n", "v")); q.Get("scope") != "openid profile email" {
		t.Errorf("scope duplicated: %q", q.Get("scope"))
	}
}

func mustQuery(t *testing.T, s string) url.Values {
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

func TestOIDC_NewProvider_Negative(t *testing.T) {
	f := newFakeIdP(t)
	f.failDisc = true
	if _, err := NewOIDCProvider(context.Background(), config.OIDC{Issuer: f.srv.URL, ClientID: "x"}); err == nil {
		t.Error("failed discovery accepted")
	}
	f.failDisc = false
	// Issuer mismatch (discovery document names a different issuer).
	if _, err := NewOIDCProvider(context.Background(), config.OIDC{Issuer: f.srv.URL + "/", ClientID: "x"}); err == nil {
		t.Error("issuer mismatch accepted")
	}
	if _, err := NewOIDCProvider(context.Background(), config.OIDC{Issuer: "http://127.0.0.1:1", ClientID: "x"}); err == nil {
		t.Error("unreachable issuer accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewOIDCProvider(ctx, config.OIDC{Issuer: f.srv.URL, ClientID: "x"}); err == nil {
		t.Error("cancelled context ignored")
	}
}

func TestOIDC_Exchange_Logical(t *testing.T) {
	f := newFakeIdP(t)
	p := newProvider(t, f, func(c *config.OIDC) { c.AllowedDomains = []string{"example.se"} })

	f.code("ok", f.base(map[string]any{"groups": []any{"staff", 42, "it-admins"}, "amr": []any{"pwd", "mfa"}}))
	id, err := p.Exchange(context.Background(), "ok", "n-123", "verifier-ok")
	if err != nil {
		t.Fatal(err)
	}
	if id.Subject != "user-1" || id.Issuer != f.srv.URL || id.Email != "asa@example.se" || id.Name != "Åsa Öberg" ||
		!id.Verified || !id.MFA || len(id.Groups) != 2 {
		t.Errorf("identity: %+v", id)
	}
	if p.MapRole(id.Groups, "presenter") != "presenter" { // default config has no mapping
		t.Error("map role")
	}

	f.code("str", f.base(map[string]any{"groups": "single", "acr": "urn:x:MFA:level2", "email_verified": nil}))
	id, err = p.Exchange(context.Background(), "str", "n-123", "verifier-str")
	if err != nil || len(id.Groups) != 1 || id.Groups[0] != "single" || !id.MFA || id.Verified {
		t.Errorf("string group / acr: %v %+v", err, id)
	}

	f.code("nomfa", f.base(map[string]any{"amr": []any{"pwd", 7}, "acr": "basic", "groups": map[string]any{"x": 1}}))
	id, err = p.Exchange(context.Background(), "nomfa", "n-123", "verifier-nomfa")
	if err != nil || id.MFA || len(id.Groups) != 0 {
		t.Errorf("no mfa: %v %+v", err, id)
	}
}

func TestOIDC_Exchange_Negative_Security(t *testing.T) {
	f := newFakeIdP(t)
	p := newProvider(t, f, func(c *config.OIDC) { c.AllowedDomains = []string{"example.se"} })
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	now := time.Now()
	cases := map[string]struct {
		claims   map[string]any
		nonce    string
		verifier string
		badSig   bool
		noID     bool
		want     string
	}{
		"nonce mismatch":     {f.base(nil), "other", "", false, false, "nonce"},
		"missing nonce":      {f.base(map[string]any{"nonce": nil}), "n-123", "", false, false, "nonce"},
		"wrong audience":     {f.base(map[string]any{"aud": "someone-else"}), "n-123", "", false, false, "verify id_token"},
		"wrong issuer":       {f.base(map[string]any{"iss": "https://evil.example"}), "n-123", "", false, false, "verify id_token"},
		"expired":            {f.base(map[string]any{"exp": now.Add(-time.Hour).Unix()}), "n-123", "", false, false, "verify id_token"},
		"bad signature":      {f.base(nil), "n-123", "", true, false, "verify id_token"},
		"no id token":        {f.base(nil), "n-123", "", false, true, "no id_token"},
		"pkce mismatch":      {f.base(nil), "n-123", "wrong-verifier", false, false, "token exchange"},
		"domain not allowed": {f.base(map[string]any{"email": "eve@evil.example"}), "n-123", "", false, false, "domain"},
		"subdomain trick":    {f.base(map[string]any{"email": "eve@example.se.evil.example"}), "n-123", "", false, false, "domain"},
		"no at sign":         {f.base(map[string]any{"email": "example.se"}), "n-123", "", false, false, "domain"},
		"no email":           {f.base(map[string]any{"email": nil}), "n-123", "", false, false, "domain"},
	}
	i := 0
	for name, c := range cases {
		i++
		t.Run(name, func(t *testing.T) {
			code := "c" + string(rune('a'+i))
			f.code(code, c.claims)
			f.mu.Lock()
			f.noIDTok[code] = c.noID
			f.mu.Unlock()
			if c.badSig {
				f.signWith = other
				defer func() { f.signWith = nil }()
			}
			v := c.verifier
			if v == "" {
				v = "verifier-" + code
			}
			_, err := p.Exchange(context.Background(), code, c.nonce, v)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want error containing %q", err, c.want)
			}
		})
	}
	if _, err := p.Exchange(context.Background(), "unknown-code", "n", "v"); err == nil {
		t.Error("unknown code accepted")
	}
	// Without a domain allow-list, a missing email is still refused.
	open := newProvider(t, f, nil)
	f.code("noemail", f.base(map[string]any{"email": nil}))
	if _, err := open.Exchange(context.Background(), "noemail", "n-123", "verifier-noemail"); err == nil || !strings.Contains(err.Error(), "email claim") {
		t.Errorf("missing email: %v", err)
	}
	// Domain comparison is case-insensitive on the email side.
	f.code("upper", f.base(map[string]any{"email": "Asa@EXAMPLE.SE"}))
	if _, err := p.Exchange(context.Background(), "upper", "n-123", "verifier-upper"); err != nil {
		t.Errorf("upper-case domain: %v", err)
	}
}
