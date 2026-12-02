// Package auth implements operator authentication: password hashing,
// TOTP based MFA, role based access control, signed tokens and OIDC.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters (OWASP 2024 recommendation: m=19MiB, t=2, p=1).
type argonParams struct {
	memory  uint32
	time    uint32
	threads uint8
	keyLen  uint32
}

var defaultArgon = argonParams{memory: 19 * 1024, time: 2, threads: 1, keyLen: 32}

// MaxPasswordBytes bounds password input to keep hashing cost bounded.
const MaxPasswordBytes = 256

// ErrPasswordPolicy is returned when a password does not meet the policy.
var ErrPasswordPolicy = errors.New("password does not meet policy")

var common = map[string]bool{
	"password": true, "password1": true, "password123": true, "123456789012": true, "qwertyuiopas": true,
	"letmein12345": true, "administrator": true, "welcome12345": true, "plenumplenum": true,
	"lösenord1234": true, "salasana1234": true, "passord12345": true, "adgangskode1": true,
}

// commonBase catches a common word followed only by digits or symbols
// ("Password2024!").
var commonBase = map[string]bool{
	"password": true, "passw0rd": true, "lösenord": true, "losenord": true, "salasana": true, "passord": true,
	"adgangskode": true, "qwerty": true, "qwertyuiop": true, "welcome": true, "admin": true, "administrator": true,
	"letmein": true, "plenum": true, "sommar": true, "kesä": true, "summer": true, "winter": true, "vinter": true,
	"iloveyou": true, "abc": true, "": true,
}

// CheckPolicy validates a new password.
func CheckPolicy(pw string, minLen int) error {
	if !utf8.ValidString(pw) {
		return fmt.Errorf("%w: invalid characters", ErrPasswordPolicy)
	}
	if len(pw) > MaxPasswordBytes {
		return fmt.Errorf("%w: longer than %d bytes", ErrPasswordPolicy, MaxPasswordBytes)
	}
	if utf8.RuneCountInString(pw) < minLen {
		return fmt.Errorf("%w: at least %d characters required", ErrPasswordPolicy, minLen)
	}
	if strings.TrimSpace(pw) == "" {
		return fmt.Errorf("%w: blank", ErrPasswordPolicy)
	}
	lower := strings.ToLower(pw)
	if common[lower] || commonBase[strings.TrimRight(lower, "0123456789!?.#@$%&*-_ ")] {
		return fmt.Errorf("%w: too common", ErrPasswordPolicy)
	}
	distinct := map[rune]bool{}
	for _, r := range pw {
		distinct[r] = true
	}
	if len(distinct) < 4 {
		return fmt.Errorf("%w: too repetitive", ErrPasswordPolicy)
	}
	return nil
}

// HashPassword returns an encoded Argon2id hash.
func HashPassword(pw string) (string, error) {
	if len(pw) > MaxPasswordBytes {
		return "", ErrPasswordPolicy
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	p := defaultArgon
	key := argon2.IDKey([]byte(pw), salt, p.time, p.memory, p.threads, p.keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.memory, p.time, p.threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// dummyHash is verified against when a user does not exist so that login
// timing does not reveal which e-mail addresses are registered.
var dummyHash, _ = HashPassword("plenum-timing-equaliser")

// VerifyPassword checks pw against an encoded hash in constant time. An
// empty or malformed hash never verifies.
func VerifyPassword(encoded, pw string) bool {
	if len(pw) > MaxPasswordBytes {
		return false
	}
	if encoded == "" {
		encoded = dummyHash
		pw += "\x00never"
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	var p argonParams
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return false
	}
	if p.memory < 1024 || p.memory > 1<<20 || p.time < 1 || p.time > 10 || p.threads < 1 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 64 {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, p.time, p.memory, p.threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// RandomToken returns n random bytes encoded as URL-safe base64.
func RandomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
