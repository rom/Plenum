package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/rom/plenum/internal/config"
)

// OIDCProvider wraps discovery, the OAuth2 config and ID token verification.
type OIDCProvider struct {
	cfg      config.OIDC
	provider *oidc.Provider
	oauth    *oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// OIDCIdentity is the normalised result of a successful login.
type OIDCIdentity struct {
	Issuer   string
	Subject  string
	Email    string
	Name     string
	Groups   []string
	MFA      bool // the IdP asserted multi-factor authentication (amr/acr)
	Verified bool
}

// NewOIDCProvider performs discovery against the issuer.
func NewOIDCProvider(ctx context.Context, cfg config.OIDC) (*OIDCProvider, error) {
	dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	p, err := oidc.NewProvider(dctx, cfg.Issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery: %w", err)
	}
	scopes := cfg.Scopes
	if !slices.Contains(scopes, oidc.ScopeOpenID) {
		scopes = append([]string{oidc.ScopeOpenID}, scopes...)
	}
	return &OIDCProvider{
		cfg:      cfg,
		provider: p,
		oauth: &oauth2.Config{
			ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, RedirectURL: cfg.RedirectURL,
			Endpoint: p.Endpoint(), Scopes: scopes,
		},
		verifier: p.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
	}, nil
}

// PKCEChallenge returns the S256 challenge for a verifier.
func PKCEChallenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// AuthURL builds the redirect URL with state, nonce and PKCE.
func (o *OIDCProvider) AuthURL(state, nonce, verifier string) string {
	return o.oauth.AuthCodeURL(state, oidc.Nonce(nonce),
		oauth2.SetAuthURLParam("code_challenge", PKCEChallenge(verifier)),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"))
}

// Exchange trades the code for tokens and verifies the ID token and nonce.
func (o *OIDCProvider) Exchange(ctx context.Context, code, nonce, verifier string) (*OIDCIdentity, error) {
	ectx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	tok, err := o.oauth.Exchange(ectx, code, oauth2.SetAuthURLParam("code_verifier", verifier))
	if err != nil {
		return nil, fmt.Errorf("token exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return nil, errors.New("no id_token in response")
	}
	idt, err := o.verifier.Verify(ectx, raw)
	if err != nil {
		return nil, fmt.Errorf("verify id_token: %w", err)
	}
	if idt.Nonce != nonce {
		return nil, errors.New("nonce mismatch")
	}
	var claims map[string]any
	if err := idt.Claims(&claims); err != nil {
		return nil, err
	}
	id := &OIDCIdentity{Issuer: idt.Issuer, Subject: idt.Subject}
	id.Email, _ = claims["email"].(string)
	id.Name, _ = claims["name"].(string)
	id.Verified, _ = claims["email_verified"].(bool)
	if v, ok := claims[o.cfg.RoleClaim]; ok {
		switch g := v.(type) {
		case []any:
			for _, x := range g {
				if s, ok := x.(string); ok {
					id.Groups = append(id.Groups, s)
				}
			}
		case string:
			id.Groups = append(id.Groups, g)
		}
	}
	if amr, ok := claims["amr"].([]any); ok {
		for _, m := range amr {
			if s, ok := m.(string); ok && (s == "mfa" || s == "otp" || s == "hwk" || s == "swk" || s == "fido") {
				id.MFA = true
			}
		}
	}
	if acr, ok := claims["acr"].(string); ok && strings.Contains(strings.ToLower(acr), "mfa") {
		id.MFA = true
	}
	if len(o.cfg.AllowedDomains) > 0 {
		at := strings.LastIndexByte(id.Email, '@')
		if at < 0 || !slices.Contains(o.cfg.AllowedDomains, strings.ToLower(id.Email[at+1:])) {
			return nil, errors.New("email domain not allowed")
		}
	}
	if id.Email == "" {
		return nil, errors.New("identity provider did not return an email claim")
	}
	return id, nil
}

// MapRole maps IdP groups to a Plenum role; highest privilege wins.
func (o *OIDCProvider) MapRole(groups []string, fallback string) string {
	rank := map[string]int{"auditor": 1, "presenter": 2, "admin": 3}
	best := ""
	for _, g := range groups {
		if r, ok := o.cfg.RoleMapping[g]; ok && rank[r] > rank[best] {
			best = r
		}
	}
	if best == "" {
		return fallback
	}
	return best
}

// DisplayName is the login button label.
func (o *OIDCProvider) DisplayName() string { return o.cfg.DisplayName }
