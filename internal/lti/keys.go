package lti

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// ToolAlg is the signing algorithm of the tool's keys. RS256 is the one
// algorithm every LMS supports (the LTI security framework requires it).
const ToolAlg = jose.RS256

// toolKeyBits is the RSA modulus size of tool keys.
const toolKeyBits = 2048

// ToolKey is one of the tool's signing keys.
type ToolKey struct {
	KID     string
	Private *rsa.PrivateKey
}

// ErrSealed is returned when a sealed private key cannot be opened (wrong
// master secret or tampered data).
var ErrSealed = errors.New("lti: sealed key cannot be opened")

// GenerateKey creates a new RSA tool key with a random key id.
func GenerateKey() (*ToolKey, error) {
	k, err := rsa.GenerateKey(rand.Reader, toolKeyBits)
	if err != nil {
		return nil, err
	}
	return &ToolKey{KID: kidFor(&k.PublicKey), Private: k}, nil
}

// kidFor derives the key id from the public key (RFC 7638 thumbprint), so
// the same key always has the same id.
func kidFor(pub *rsa.PublicKey) string {
	jwk := jose.JSONWebKey{Key: pub}
	tp, err := jwk.Thumbprint(crypto.SHA256)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(tp)[:22]
}

// PublicJWK is the key's public half as published in the JWKS.
func (k *ToolKey) PublicJWK() jose.JSONWebKey {
	return jose.JSONWebKey{Key: &k.Private.PublicKey, KeyID: k.KID, Algorithm: string(ToolAlg), Use: "sig"}
}

// PublicJSON is PublicJWK as JSON.
func (k *ToolKey) PublicJSON() (string, error) {
	b, err := json.Marshal(k.PublicJWK())
	return string(b), err
}

// wrapKey derives the key-encryption key from the master secret.
func wrapKey(master []byte) []byte {
	m := hmac.New(sha256.New, master)
	m.Write([]byte("plenum/lti-key-wrap"))
	return m.Sum(nil)
}

// Seal encrypts the private key with AES-256-GCM under a key derived from
// the server's master secret, so the database alone never reveals it.
// The key id is bound as additional data.
func (k *ToolKey) Seal(master []byte) (string, error) {
	der, err := x509.MarshalPKCS8PrivateKey(k.Private)
	if err != nil {
		return "", err
	}
	gcm, err := newGCM(master)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, der, []byte(k.KID))
	return "v1." + base64.RawStdEncoding.EncodeToString(out), nil
}

func newGCM(master []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(wrapKey(master))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// OpenKey decrypts a sealed private key.
func OpenKey(master []byte, kid, sealed string) (*ToolKey, error) {
	raw, ok := strings.CutPrefix(sealed, "v1.")
	if !ok {
		return nil, ErrSealed
	}
	b, err := base64.RawStdEncoding.DecodeString(raw)
	if err != nil {
		return nil, ErrSealed
	}
	gcm, err := newGCM(master)
	if err != nil {
		return nil, err
	}
	if len(b) < gcm.NonceSize() {
		return nil, ErrSealed
	}
	der, err := gcm.Open(nil, b[:gcm.NonceSize()], b[gcm.NonceSize():], []byte(kid))
	if err != nil {
		return nil, ErrSealed
	}
	pk, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, ErrSealed
	}
	rk, ok := pk.(*rsa.PrivateKey)
	if !ok {
		return nil, ErrSealed
	}
	return &ToolKey{KID: kid, Private: rk}, nil
}

// Sign serialises claims as a compact JWS signed with the key.
func (k *ToolKey) Sign(claims any) (string, error) {
	sig, err := jose.NewSigner(jose.SigningKey{Algorithm: ToolAlg, Key: k.Private},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader(jose.HeaderKey("kid"), k.KID))
	if err != nil {
		return "", err
	}
	return jwt.Signed(sig).Claims(claims).Serialize()
}

// JWKS builds the JSON Web Key Set of public keys (as stored JSON).
func JWKS(publicJSON []string) ([]byte, error) {
	set := jose.JSONWebKeySet{Keys: []jose.JSONWebKey{}}
	for _, p := range publicJSON {
		var k jose.JSONWebKey
		if err := json.Unmarshal([]byte(p), &k); err != nil {
			return nil, fmt.Errorf("lti: stored public key: %w", err)
		}
		set.Keys = append(set.Keys, k)
	}
	return json.Marshal(set)
}

// jti returns a random JWT id.
func jti() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func unix(t time.Time) int64 { return t.Unix() }
