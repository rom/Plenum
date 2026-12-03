package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"strings"
)

// Participant sign-in for presentations with participant_access "sso"
// (exam mode). This is deliberately separate from operator login: it never
// creates an account or an operator session. The only thing the server
// keeps is a pseudonymous, per-presentation participant id derived from the
// IdP subject with a keyed hash, so the same person gets the same id when
// they rejoin the same presentation and unrelated ids in different
// presentations.

// ParticipantIdentity is what a participant sign-in yields. It lives only
// for the duration of the callback request.
type ParticipantIdentity struct {
	Subject string // "issuer|sub"
	Email   string // lower-cased; "" when the IdP sent none
	// EmailVerified is false when the IdP said email_verified=false.
	EmailVerified bool
	Groups        []string
}

// ParticipantExchange redeems an authorization code for a participant. It
// applies none of the operator policies (role mapping, operator domains).
func (o *OIDC) ParticipantExchange(ctx context.Context, code, verifier, nonce, groupsClaim string) (*ParticipantIdentity, error) {
	iss, sub, claims, err := o.exchangeClaims(ctx, code, verifier, nonce)
	if err != nil {
		return nil, err
	}
	return participantIdentity(iss, sub, claims, groupsClaim), nil
}

func participantIdentity(iss, sub string, claims map[string]any, groupsClaim string) *ParticipantIdentity {
	email, _ := claims["email"].(string)
	id := &ParticipantIdentity{Subject: iss + "|" + sub, Email: strings.ToLower(strings.TrimSpace(email)), EmailVerified: true}
	if v, ok := claims["email_verified"].(bool); ok && !v {
		id.EmailVerified = false
	}
	if groupsClaim != "" {
		id.Groups = claimStrings(claims[groupsClaim])
	}
	return id
}

// pseudonymEnc matches model.NewID's alphabet, so a pseudonym is a valid
// participant id.
var pseudonymEnc = base32.NewEncoding("abcdefghijkmnpqrstuvwxyz23456789").WithPadding(base32.NoPadding)

// Pseudonym derives a 16-character id (80 bits) from parts with the
// signer's key: HMAC-SHA256(key, part0 NUL part1 …). It is stable for the
// same parts and the same master secret, and reveals nothing about them.
func (s *Signer) Pseudonym(parts ...string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(strings.Join(parts, "\x00")))
	return pseudonymEnc.EncodeToString(m.Sum(nil)[:10])
}

// EmailDomain returns the lower-cased domain of an e-mail address ("" if
// there is none).
func EmailDomain(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at < 1 || at == len(email)-1 {
		return ""
	}
	return strings.ToLower(email[at+1:])
}

// ParticipantAllowed applies a presentation's access policy to a signed-in
// participant: with allowed domains, the verified e-mail address must be
// in one of them (exact domain match); with allowed groups, the IdP groups
// must contain one of them. When both are set, both must hold.
func ParticipantAllowed(id *ParticipantIdentity, domains, groups []string) bool {
	if len(domains) > 0 {
		dom := EmailDomain(id.Email)
		ok := false
		for _, d := range domains {
			if id.EmailVerified && dom != "" && strings.EqualFold(d, dom) {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	if len(groups) > 0 {
		ok := false
		for _, want := range groups {
			for _, have := range id.Groups {
				if want == have {
					ok = true
				}
			}
		}
		if !ok {
			return false
		}
	}
	return true
}
