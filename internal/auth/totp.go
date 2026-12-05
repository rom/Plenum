package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- RFC 6238 TOTP uses HMAC-SHA1 for authenticator compatibility
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"hash"
	"net/url"
	"strings"
	"time"
)

// TOTP parameters (RFC 6238 defaults understood by all authenticator apps).
const (
	totpPeriod = 30
	totpDigits = 6
	totpSkew   = 1
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// TOTP hash algorithms (RFC 6238 allows HMAC-SHA1, -SHA256 and -SHA512).
// The provisioning URI asks for SHA1, which every authenticator app
// supports, but some apps compute codes with another algorithm anyway
// (FreeOTP 2.x offers only SHA256 when a key is entered by hand). Enrolment
// therefore accepts a code from any of them and remembers which one the
// user's app uses; sign-in then accepts that algorithm only.
const (
	TOTPSHA1   = "SHA1"
	TOTPSHA256 = "SHA256"
	TOTPSHA512 = "SHA512"
)

// TOTPAlgorithms lists the algorithms DetectTOTP tries, SHA1 first.
var TOTPAlgorithms = []string{TOTPSHA1, TOTPSHA256, TOTPSHA512}

// totpHash returns the hash for a stored algorithm name; empty (accounts
// enrolled before the algorithm was stored) means SHA1.
func totpHash(alg string) (func() hash.Hash, bool) {
	switch strings.ToUpper(alg) {
	case "", TOTPSHA1:
		return sha1.New, true
	case TOTPSHA256:
		return sha256.New, true
	case TOTPSHA512:
		return sha512.New, true
	}
	return nil, false
}

// NewTOTPSecret returns a random 160-bit base32 secret.
func NewTOTPSecret() string {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return b32.EncodeToString(b)
}

// TOTPURI returns the otpauth:// URI used to provision authenticator apps.
func TOTPURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	v := url.Values{}
	v.Set("secret", secret)
	v.Set("issuer", issuer)
	v.Set("algorithm", "SHA1")
	v.Set("digits", fmt.Sprint(totpDigits))
	v.Set("period", fmt.Sprint(totpPeriod))
	return "otpauth://totp/" + label + "?" + v.Encode()
}

// hotp computes an RFC 4226 one-time password with the given hash.
func hotp(h func() hash.Hash, key []byte, counter uint64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(h, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, code%mod)
}

// TOTPCode returns the HMAC-SHA1 code for secret at time t.
func TOTPCode(secret string, t time.Time) (string, error) {
	return TOTPCodeWith(TOTPSHA1, secret, t)
}

// TOTPCodeWith returns the code for secret at time t with algorithm alg.
func TOTPCodeWith(alg, secret string, t time.Time) (string, error) {
	h, ok := totpHash(alg)
	if !ok {
		return "", fmt.Errorf("totp: unknown algorithm %q", alg)
	}
	key, err := b32.DecodeString(strings.ToUpper(strings.TrimRight(secret, "=")))
	if err != nil {
		return "", fmt.Errorf("totp: bad secret: %w", err)
	}
	return hotp(h, key, uint64(t.Unix()/totpPeriod), totpDigits), nil
}

// VerifyTOTP checks an HMAC-SHA1 code; see VerifyTOTPWith.
func VerifyTOTP(secret, code string, t time.Time, lastStep int64) (step int64, ok bool) {
	return VerifyTOTPWith(TOTPSHA1, secret, code, t, lastStep)
}

// DetectTOTP is VerifyTOTP for enrolment: it accepts a code computed with
// any of TOTPAlgorithms and reports which one matched, so sign-in can use
// that algorithm only. alg is empty when no algorithm matched.
func DetectTOTP(secret, code string, t time.Time) (alg string, step int64, ok bool) {
	for _, a := range TOTPAlgorithms {
		if step, ok := VerifyTOTPWith(a, secret, code, t, 0); ok {
			return a, step, true
		}
	}
	return "", 0, false
}

// VerifyTOTPWith checks code against secret at time t with algorithm alg
// (empty means SHA1), allowing one step of clock skew. It returns the
// matched time step so callers can reject replays (a step <= the last
// accepted one). Step is 0 when verification fails.
func VerifyTOTPWith(alg, secret, code string, t time.Time, lastStep int64) (step int64, ok bool) {
	h, known := totpHash(alg)
	if !known {
		return 0, false
	}
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != totpDigits {
		return 0, false
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	key, err := b32.DecodeString(strings.ToUpper(strings.TrimRight(secret, "=")))
	if err != nil || len(key) == 0 {
		return 0, false
	}
	now := t.Unix() / totpPeriod
	for d := int64(-totpSkew); d <= totpSkew; d++ {
		s := now + d
		if s <= lastStep || s < 0 {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(hotp(h, key, uint64(s), totpDigits)), []byte(code)) == 1 {
			return s, true
		}
	}
	return 0, false
}
