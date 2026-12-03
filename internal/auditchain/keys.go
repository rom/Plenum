package auditchain

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrBadKey marks a key that cannot be parsed.
var ErrBadKey = errors.New("not an Ed25519 key")

// ParsePrivateKey accepts a PEM "PRIVATE KEY" (PKCS#8) block, or base64 of
// a 32-byte seed or a 64-byte private key.
func ParsePrivateKey(data []byte) (ed25519.PrivateKey, error) {
	if blk, _ := pem.Decode(data); blk != nil {
		k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrBadKey, err)
		}
		if ek, ok := k.(ed25519.PrivateKey); ok {
			return ek, nil
		}
		return nil, ErrBadKey
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		return nil, ErrBadKey
	}
	switch len(raw) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(raw), nil
	case ed25519.PrivateKeySize:
		return ed25519.NewKeyFromSeed(raw[:ed25519.SeedSize]), nil
	}
	return nil, ErrBadKey
}

// ParsePublicKey accepts a PEM "PUBLIC KEY" (PKIX) block or base64 of the
// 32 raw bytes.
func ParsePublicKey(data []byte) (ed25519.PublicKey, error) {
	if blk, _ := pem.Decode(data); blk != nil {
		k, err := x509.ParsePKIXPublicKey(blk.Bytes)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrBadKey, err)
		}
		if ek, ok := k.(ed25519.PublicKey); ok {
			return ek, nil
		}
		return nil, ErrBadKey
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, ErrBadKey
	}
	return ed25519.PublicKey(raw), nil
}

// MarshalPrivateKey encodes a key as PEM PKCS#8.
func MarshalPrivateKey(k ed25519.PrivateKey) []byte {
	der, _ := x509.MarshalPKCS8PrivateKey(k) // cannot fail for Ed25519
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

// MarshalPublicKey encodes a public key as PEM PKIX.
func MarshalPublicKey(k ed25519.PublicKey) []byte {
	der, _ := x509.MarshalPKIXPublicKey(k) // cannot fail for Ed25519
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

// GenerateKeyFile creates a new key at path (mode 0600, never overwriting)
// and writes the public key next to it as path + ".pub".
func GenerateKeyFile(path string) (ed25519.PrivateKey, error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- operator supplied path
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(MarshalPrivateKey(key)); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path+".pub", MarshalPublicKey(pub), 0o644); err != nil { // #nosec G306 -- public key
		return nil, err
	}
	return key, nil
}

// LoadKey reads the signing key at path. When the file does not exist and
// generate is set, a new key is created. An empty path returns nil (exports
// are unsigned).
func LoadKey(path string, generate bool) (ed25519.PrivateKey, bool, error) {
	if path == "" {
		return nil, false, nil
	}
	b, err := os.ReadFile(path) // #nosec G304 -- operator supplied path
	if errors.Is(err, os.ErrNotExist) && generate {
		k, err := GenerateKeyFile(path)
		return k, true, err
	}
	if err != nil {
		return nil, false, err
	}
	if len(b) > maxSmallFile {
		return nil, false, ErrBadKey
	}
	k, err := ParsePrivateKey(b)
	return k, false, err
}
