package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/rom/plenum/internal/config"
)

// Identity is the result of a successful OIDC login.
type Identity struct {
	Subject string // "issuer|sub", stable per user
	Email   string
	Name    string
	Role    string
	MFA     bool
}

// OIDC is an OpenID Connect relying party. Provider discovery happens lazily
// so a temporarily unreachable IdP does not prevent the server starting.
type OIDC struct {
	cfg config.OIDC

	mu       sync.Mutex
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth    *oauth2.Config
}

// NewOIDC creates a relying party from configuration.
func NewOIDC(cfg config.OIDC) *OIDC { return &OIDC{cfg: cfg} }

// Name is the display name of the provider.
func (o *OIDC) Name() string { return o.cfg.Name }

func (o *OIDC) init(ctx context.Context) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider != nil {
		return nil
	}
	p, err := oidc.NewProvider(ctx, o.cfg.Issuer)
	if err != nil {
		return fmt.Errorf("oidc: discovery: %w", err)
	}
	o.provider = p
	o.verifier = p.Verifier(&oidc.Config{ClientID: o.cfg.ClientID})
	o.oauth = &oauth2.Config{
		ClientID:     o.cfg.ClientID,
		ClientSecret: o.cfg.ClientSecret,
		RedirectURL:  o.cfg.RedirectURL,
		Endpoint:     p.Endpoint(),
		Scopes:       o.cfg.Scopes,
	}
	return nil
}

// PKCEChallenge derives the S256 code challenge for a verifier.
func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// AuthURL returns the URL to redirect the browser to.
func (o *OIDC) AuthURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	if err := o.init(ctx); err != nil {
		return "", err
	}
	return o.oauth.AuthCodeURL(state,
		oidc.Nonce(nonce),
		oauth2.SetAuthURLParam("code_challenge", PKCEChallenge(verifier)),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	), nil
}

// Exchange redeems an authorization code and validates the ID token.
func (o *OIDC) Exchange(ctx context.Context, code, verifier, nonce string) (*Identity, error) {
	iss, sub, claims, err := o.exchangeClaims(ctx, code, verifier, nonce)
	if err != nil {
		return nil, err
	}
	return o.identity(iss, sub, claims)
}

// exchangeClaims redeems a code and returns the verified ID token's issuer,
// subject and claims.
func (o *OIDC) exchangeClaims(ctx context.Context, code, verifier, nonce string) (string, string, map[string]any, error) {
	if err := o.init(ctx); err != nil {
		return "", "", nil, err
	}
	tok, err := o.oauth.Exchange(ctx, code, oauth2.SetAuthURLParam("code_verifier", verifier))
	if err != nil {
		return "", "", nil, fmt.Errorf("oidc: exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return "", "", nil, errors.New("oidc: no id_token in response")
	}
	idt, err := o.verifier.Verify(ctx, raw)
	if err != nil {
		return "", "", nil, fmt.Errorf("oidc: verify: %w", err)
	}
	if idt.Nonce != nonce {
		return "", "", nil, errors.New("oidc: nonce mismatch")
	}
	var claims map[string]any
	if err := idt.Claims(&claims); err != nil {
		return "", "", nil, fmt.Errorf("oidc: claims: %w", err)
	}
	return idt.Issuer, idt.Subject, claims, nil
}

func claimStrings(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, x := range t {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// identity maps verified claims to an Identity, applying domain and role
// policy. Exposed for tests through the same package.
func (o *OIDC) identity(issuer, sub string, claims map[string]any) (*Identity, error) {
	email, _ := claims["email"].(string)
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil, errors.New("oidc: provider did not return an e-mail address")
	}
	if v, ok := claims["email_verified"].(bool); ok && !v {
		return nil, errors.New("oidc: e-mail address is not verified")
	}
	if len(o.cfg.AllowedDomains) > 0 {
		at := strings.LastIndexByte(email, '@')
		dom := email[at+1:]
		allowed := false
		for _, d := range o.cfg.AllowedDomains {
			if strings.EqualFold(d, dom) {
				allowed = true
			}
		}
		if !allowed {
			return nil, fmt.Errorf("oidc: domain %q is not allowed", dom)
		}
	}
	name, _ := claims["name"].(string)
	id := &Identity{Subject: issuer + "|" + sub, Email: email, Name: name, Role: o.cfg.DefaultRole}
	// Highest privilege mapping wins.
	rank := map[string]int{RoleAnalyst: 1, RolePresenter: 2, RoleAdmin: 3}
	best := 0
	for _, g := range claimStrings(claims[o.cfg.RoleClaim]) {
		if r, ok := o.cfg.RoleMapping[g]; ok && rank[r] > best {
			best, id.Role = rank[r], r
		}
	}
	if id.Role == "" {
		return nil, errors.New("oidc: user has no role mapping and no default role is configured")
	}
	if o.cfg.TrustMFAClaim {
		for _, m := range claimStrings(claims["amr"]) {
			switch m {
			case "mfa", "otp", "hwk", "swk", "fido", "sms", "totp":
				id.MFA = true
			}
		}
	}
	return id, nil
}
