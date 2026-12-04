package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

// ErrSealed is returned when a sealed value cannot be opened (another
// master secret, or tampering).
var ErrSealed = errors.New("auth: sealed value cannot be opened")

// sealKey derives a purpose-bound AES-256 key from the master secret, as
// the LTI tool keys do (internal/lti/keys.go): the database alone never
// reveals a sealed value.
func sealKey(master []byte, purpose string) []byte {
	m := hmac.New(sha256.New, master)
	m.Write([]byte("plenum/seal/" + purpose))
	return m.Sum(nil)
}

func sealGCM(master []byte, purpose string) (cipher.AEAD, error) {
	block, err := aes.NewCipher(sealKey(master, purpose))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// SealString encrypts plaintext with AES-256-GCM under a key derived from
// master and purpose. aad (for example the setting's name) is bound to
// the ciphertext, so a sealed value cannot be moved to another name.
func SealString(master []byte, purpose, aad, plaintext string) (string, error) {
	gcm, err := sealGCM(master, purpose)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return "v1." + base64.RawStdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plaintext), []byte(aad))), nil
}

// OpenString decrypts a value sealed by SealString.
func OpenString(master []byte, purpose, aad, sealed string) (string, error) {
	raw, ok := strings.CutPrefix(sealed, "v1.")
	if !ok {
		return "", ErrSealed
	}
	b, err := base64.RawStdEncoding.DecodeString(raw)
	if err != nil {
		return "", ErrSealed
	}
	gcm, err := sealGCM(master, purpose)
	if err != nil {
		return "", err
	}
	if len(b) < gcm.NonceSize() {
		return "", ErrSealed
	}
	out, err := gcm.Open(nil, b[:gcm.NonceSize()], b[gcm.NonceSize():], []byte(aad))
	if err != nil {
		return "", ErrSealed
	}
	return string(out), nil
}
