package auth

import (
	"crypto/subtle"
	"strings"
)

// One-time tokens (password reset and invitation links) use the
// "selector.verifier" split: the selector is a random lookup key stored in
// clear, the verifier is stored only as a SHA-256 hash and is compared in
// constant time. A database leak therefore yields no usable links, and the
// lookup itself never compares secret material.

const (
	selectorBytes = 12 // 16 base64 characters
	verifierBytes = 32 // 43 base64 characters
)

// NewOneTimeToken returns the token to send to the user, the selector to
// store as the row key and the hash of the verifier to store with it.
func NewOneTimeToken() (token, selector, verifierHash string) {
	selector, verifier := RandomToken(selectorBytes), RandomToken(verifierBytes)
	return selector + "." + verifier, selector, HashToken(verifier)
}

// SplitOneTimeToken parses a token. It rejects anything that is not exactly
// two URL-safe base64 parts of the expected lengths, so malformed input never
// reaches the database.
func SplitOneTimeToken(token string) (selector, verifier string, ok bool) {
	selector, verifier, found := strings.Cut(token, ".")
	if !found || len(selector) != 16 || len(verifier) != 43 || !b64url(selector) || !b64url(verifier) {
		return "", "", false
	}
	return selector, verifier, true
}

// VerifierMatches compares a presented verifier with the stored hash in
// constant time.
func VerifierMatches(storedHash, verifier string) bool {
	got := HashToken(verifier)
	return len(storedHash) == len(got) && subtle.ConstantTimeCompare([]byte(storedHash), []byte(got)) == 1
}

func b64url(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}
