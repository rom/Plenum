package lti

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	jose "github.com/go-jose/go-jose/v4"
)

// PlatformAlgs are the signature algorithms accepted from platforms.
// Symmetric algorithms (HS256, …) and "none" are never accepted: the
// platform's key is public, so an HMAC "signed" with it proves nothing.
var PlatformAlgs = []jose.SignatureAlgorithm{jose.RS256, jose.RS384, jose.RS512, jose.PS256, jose.ES256, jose.ES384}

// Validation errors. They are wrapped with details; use errors.Is.
var (
	ErrToken       = errors.New("lti: invalid id_token")
	ErrSignature   = errors.New("lti: bad id_token signature")
	ErrNonce       = errors.New("lti: nonce mismatch")
	ErrDeployment  = errors.New("lti: unknown deployment")
	ErrMessageType = errors.New("lti: unsupported message type")
	ErrVersion     = errors.New("lti: unsupported LTI version")
	ErrClaims      = errors.New("lti: missing or invalid claims")
)

// Limits of fetched documents and of the clock skew.
const (
	maxJWKSBytes = 256 << 10
	// MaxSkew is the tolerated clock difference for iat.
	MaxSkew = 2 * time.Minute
	// MaxTokenAge rejects id_tokens issued longer ago than this.
	MaxTokenAge = 10 * time.Minute
	// DefaultMinRefresh is the shortest interval between two JWKS fetches
	// caused by unknown key ids, so forged tokens cannot make Plenum
	// hammer a platform's JWKS endpoint.
	DefaultMinRefresh = 30 * time.Second
)

// KeySet caches a platform's JWKS and refetches it when a token names a
// key id it does not know (at most once per MinRefresh). It implements
// oidc.KeySet.
type KeySet struct {
	URL        string
	Client     *http.Client
	MinRefresh time.Duration
	Now        func() time.Time

	mu      sync.Mutex
	keys    []jose.JSONWebKey
	fetched time.Time
}

func (k *KeySet) now() time.Time {
	if k.Now != nil {
		return k.Now()
	}
	return time.Now()
}

// VerifySignature implements oidc.KeySet.
func (k *KeySet) VerifySignature(ctx context.Context, raw string) ([]byte, error) {
	jws, err := jose.ParseSigned(raw, PlatformAlgs)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSignature, err)
	}
	if len(jws.Signatures) != 1 {
		return nil, fmt.Errorf("%w: expected one signature", ErrSignature)
	}
	kid := jws.Signatures[0].Header.KeyID
	try := func(keys []jose.JSONWebKey) ([]byte, bool) {
		for i := range keys {
			if kid != "" && keys[i].KeyID != kid {
				continue
			}
			if keys[i].IsPublic() {
				if p, err := jws.Verify(&keys[i]); err == nil {
					return p, true
				}
			}
		}
		return nil, false
	}
	k.mu.Lock()
	keys := k.keys
	k.mu.Unlock()
	if p, ok := try(keys); ok {
		return p, nil
	}
	keys, err = k.refresh(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSignature, err)
	}
	if p, ok := try(keys); ok {
		return p, nil
	}
	return nil, ErrSignature
}

// refresh fetches the JWKS unless it was fetched within MinRefresh.
func (k *KeySet) refresh(ctx context.Context) ([]jose.JSONWebKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	min := k.MinRefresh
	if min == 0 {
		min = DefaultMinRefresh
	}
	if !k.fetched.IsZero() && k.now().Sub(k.fetched) < min {
		return k.keys, nil
	}
	k.fetched = k.now()
	keys, err := FetchJWKS(ctx, k.Client, k.URL)
	if err != nil {
		return k.keys, err
	}
	k.keys = keys
	return keys, nil
}

// FetchJWKS downloads a JSON Web Key Set (public keys only).
func FetchJWKS(ctx context.Context, c *http.Client, url string) ([]jose.JSONWebKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client(c).Do(req)
	if err != nil {
		return nil, fmt.Errorf("jwks: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJWKSBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxJWKSBytes {
		return nil, errors.New("jwks: too large")
	}
	var set jose.JSONWebKeySet
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("jwks: %w", err)
	}
	out := set.Keys[:0]
	for _, key := range set.Keys {
		if key.IsPublic() && (key.Use == "" || key.Use == "sig") {
			out = append(out, key)
		}
	}
	return out, nil
}

func client(c *http.Client) *http.Client {
	if c != nil {
		return c
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// Platform is what validation needs to know about a registration.
type Platform struct {
	Issuer      string
	ClientID    string
	Deployments []string
	Keys        oidc.KeySet
}

// sigCapture remembers the key set's error, which go-oidc flattens.
type sigCapture struct {
	ks  oidc.KeySet
	err error
}

func (s *sigCapture) VerifySignature(ctx context.Context, raw string) ([]byte, error) {
	if s.ks == nil {
		s.err = errors.New("no keys")
		return nil, s.err
	}
	p, err := s.ks.VerifySignature(ctx, raw)
	if err != nil {
		s.err = err
	}
	return p, err
}

// Validate checks an LTI id_token completely: signature (with the
// platform's keys, asymmetric algorithms only), iss, aud (and azp when
// there are several audiences), exp, iat (not in the future, not too old),
// nonce, deployment_id, message type and LTI version. It does not
// remember nonces: the caller marks the nonce as used (one-time) after
// Validate succeeds.
func Validate(ctx context.Context, p Platform, raw, nonce string, now time.Time) (*Launch, error) {
	if len(raw) > 64<<10 {
		return nil, fmt.Errorf("%w: too large", ErrToken)
	}
	algs := make([]string, len(PlatformAlgs))
	for i, a := range PlatformAlgs {
		algs[i] = string(a)
	}
	keys := &sigCapture{ks: p.Keys}
	v := oidc.NewVerifier(p.Issuer, keys, &oidc.Config{ClientID: p.ClientID, SupportedSigningAlgs: algs, Now: func() time.Time { return now }})
	idt, err := v.Verify(ctx, raw)
	if err != nil {
		if keys.err != nil {
			return nil, fmt.Errorf("%w: %v", ErrSignature, keys.err)
		}
		var exp *oidc.TokenExpiredError
		if errors.As(err, &exp) {
			return nil, fmt.Errorf("%w: expired", ErrToken)
		}
		return nil, fmt.Errorf("%w: %v", ErrToken, err)
	}
	var c rawClaims
	if err := idt.Claims(&c); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrClaims, err)
	}
	if len(idt.Audience) > 1 || c.Azp != "" {
		if c.Azp != p.ClientID {
			return nil, fmt.Errorf("%w: azp is not this tool", ErrToken)
		}
	}
	if c.Iat == nil {
		return nil, fmt.Errorf("%w: no iat", ErrToken)
	}
	iat := time.Unix(int64(*c.Iat), 0)
	if iat.After(now.Add(MaxSkew)) || now.Sub(iat) > MaxTokenAge {
		return nil, fmt.Errorf("%w: iat out of range", ErrToken)
	}
	if nonce == "" || c.Nonce != nonce {
		return nil, ErrNonce
	}
	if c.Sub == "" && c.MessageType == MsgResourceLink {
		return nil, fmt.Errorf("%w: anonymous launches are not supported", ErrClaims)
	}
	if c.DeploymentID == "" || !slices.Contains(p.Deployments, c.DeploymentID) {
		return nil, ErrDeployment
	}
	if c.Version != Version {
		return nil, ErrVersion
	}
	l := &Launch{Issuer: idt.Issuer, Subject: idt.Subject, ClientID: p.ClientID, DeploymentID: c.DeploymentID,
		MessageType: c.MessageType, Version: c.Version, Nonce: c.Nonce, TargetLink: c.TargetLink, Roles: c.Roles,
		Custom: customStrings(c.Custom), Name: c.Name, Email: c.Email, Locale: c.Locale, AGS: c.AGS, NRPS: c.NRPS}
	if c.Context != nil {
		l.Context = *c.Context
	}
	if c.LaunchPres != nil {
		l.Presentation = *c.LaunchPres
	}
	switch c.MessageType {
	case MsgResourceLink:
		if c.ResourceLink == nil || c.ResourceLink.ID == "" || len(c.ResourceLink.ID) > 255 {
			return nil, fmt.Errorf("%w: resource_link.id", ErrClaims)
		}
		l.ResourceLink = *c.ResourceLink
	case MsgDeepLinking:
		if c.DeepLink == nil || c.DeepLink.ReturnURL == "" {
			return nil, fmt.Errorf("%w: deep_linking_settings", ErrClaims)
		}
		l.DeepLink = c.DeepLink
	default:
		return nil, ErrMessageType
	}
	if len(l.Subject) > 255 || len(l.DeploymentID) > 255 || len(l.Context.ID) > 255 {
		return nil, fmt.Errorf("%w: identifier too long", ErrClaims)
	}
	return l, nil
}
