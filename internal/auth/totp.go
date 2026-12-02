package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 TOTP mandates HMAC-SHA1 for authenticator compatibility.
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TOTP parameters compatible with common authenticator apps.
const (
	totpPeriod = 30
	totpDigits = 6
	totpSkew   = 1 // accept ±1 step for clock drift
)

// NewTOTPSecret returns a random base32 secret (160 bits).
func NewTOTPSecret() string {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
}

// TOTPURI builds an otpauth:// URI for QR enrollment.
func TOTPURI(issuer, account, secret string) string {
	v := url.Values{}
	v.Set("secret", secret)
	v.Set("issuer", issuer)
	v.Set("algorithm", "SHA1")
	v.Set("digits", fmt.Sprint(totpDigits))
	v.Set("period", fmt.Sprint(totpPeriod))
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + v.Encode()
}

func hotp(key []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	return fmt.Sprintf("%0*d", totpDigits, code%1000000)
}

// TOTPCode computes the code for a time (exported for tests and tooling).
func TOTPCode(secret string, t time.Time) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", err
	}
	return hotp(key, uint64(t.Unix()/totpPeriod)), nil
}

// VerifyTOTP checks a code with ±1 step tolerance. It returns the matched
// time-step so callers can reject replays of the same step.
func VerifyTOTP(secret, code string, now time.Time) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != totpDigits {
		return 0, false
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		return 0, false
	}
	step := now.Unix() / totpPeriod
	for d := -totpSkew; d <= totpSkew; d++ {
		s := step + int64(d)
		if subtle.ConstantTimeCompare([]byte(hotp(key, uint64(s))), []byte(code)) == 1 {
			return s, true
		}
	}
	return 0, false
}

// Sealer encrypts TOTP secrets at rest with AES-256-GCM.
type Sealer struct{ aead cipher.AEAD }

// NewSealer derives an AES-256 key from the given key material.
func NewSealer(keyMaterial string) (*Sealer, error) {
	if len(keyMaterial) < 32 {
		return nil, errors.New("encryption key must be at least 32 characters")
	}
	k := sha256.Sum256([]byte("plenum-totp-v1:" + keyMaterial))
	block, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead}, nil
}

// Seal encrypts plaintext; output is "v1:" + base64(nonce||ciphertext).
func (s *Sealer) Seal(plain string) (string, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := s.aead.Seal(nonce, nonce, []byte(plain), []byte("plenum-totp"))
	return "v1:" + base64.StdEncoding.EncodeToString(ct), nil
}

// Open decrypts a sealed value.
func (s *Sealer) Open(sealed string) (string, error) {
	if !strings.HasPrefix(sealed, "v1:") {
		return "", errors.New("unknown seal version")
	}
	raw, err := base64.StdEncoding.DecodeString(sealed[3:])
	if err != nil {
		return "", err
	}
	ns := s.aead.NonceSize()
	if len(raw) < ns {
		return "", errors.New("sealed value too short")
	}
	pt, err := s.aead.Open(nil, raw[:ns], raw[ns:], []byte("plenum-totp"))
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// NewRecoveryCodes generates n human-friendly one-time recovery codes and
// returns (plain codes, JSON of their hashes).
func NewRecoveryCodes(n int) ([]string, string) {
	const alphabet = "23456789abcdefghjkmnpqrstuvwxyz"
	codes := make([]string, n)
	hashes := make([]string, n)
	for i := range codes {
		b := make([]byte, 10)
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		var sb strings.Builder
		for j, c := range b {
			if j == 5 {
				sb.WriteByte('-')
			}
			sb.WriteByte(alphabet[int(c)%len(alphabet)])
		}
		codes[i] = sb.String()
		hashes[i] = HashToken(codes[i])
	}
	js, _ := json.Marshal(hashes)
	return codes, string(js)
}

// ConsumeRecoveryCode checks code against stored hashes; on success it
// returns the updated JSON without that code.
func ConsumeRecoveryCode(stored, code string) (string, bool) {
	var hashes []string
	if json.Unmarshal([]byte(stored), &hashes) != nil {
		return stored, false
	}
	h := HashToken(strings.ToLower(strings.TrimSpace(code)))
	for i, x := range hashes {
		if subtle.ConstantTimeCompare([]byte(x), []byte(h)) == 1 {
			hashes = append(hashes[:i], hashes[i+1:]...)
			js, _ := json.Marshal(hashes)
			return string(js), true
		}
	}
	return stored, false
}
