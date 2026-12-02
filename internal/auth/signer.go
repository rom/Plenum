package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrBadToken is returned for tokens that fail verification.
var ErrBadToken = errors.New("invalid token")

// Signer produces and verifies HMAC-SHA256 signed tokens of the form
// "<payload>.<mac>". Payloads must not contain '.'.
type Signer struct {
	key []byte
}

// NewSigner derives a signer for a purpose from the master secret, so that
// tokens for one purpose cannot be replayed for another.
func NewSigner(master []byte, purpose string) *Signer {
	m := hmac.New(sha256.New, master)
	m.Write([]byte("plenum/" + purpose))
	return &Signer{key: m.Sum(nil)}
}

func (s *Signer) mac(payload string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:24])
}

// Sign returns payload.mac.
func (s *Signer) Sign(payload string) string { return payload + "." + s.mac(payload) }

// Verify returns the payload of a valid token.
func (s *Signer) Verify(token string) (string, error) {
	if len(token) > 4096 {
		return "", ErrBadToken
	}
	i := strings.LastIndexByte(token, '.')
	if i <= 0 {
		return "", ErrBadToken
	}
	payload, mac := token[:i], token[i+1:]
	if !hmac.Equal([]byte(mac), []byte(s.mac(payload))) {
		return "", ErrBadToken
	}
	return payload, nil
}

// HashToken returns a stable non-reversible identifier for a secret token,
// used as the database key of operator sessions.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])[:43]
}

// LoadOrCreateSecret returns the configured secret, or reads/creates a
// random secret in dir/secret.key with mode 0600.
func LoadOrCreateSecret(configured, dir string) ([]byte, error) {
	if configured != "" {
		return []byte(configured), nil
	}
	path := filepath.Join(dir, "secret.key")
	if b, err := os.ReadFile(path); err == nil { // #nosec G304 -- operator controlled data dir
		s := strings.TrimSpace(string(b))
		if len(s) < 32 {
			return nil, errors.New("auth: secret.key is too short")
		}
		return []byte(s), nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	s := RandomToken(48)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304
	if err != nil {
		return nil, err
	}
	if _, err := f.WriteString(s + "\n"); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return []byte(s), nil
}
