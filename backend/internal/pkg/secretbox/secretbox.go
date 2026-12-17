// Package secretbox encrypts tenant secrets (WeChat and SMS credentials)
// for storage, with AES-256-GCM under a master key from the environment.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

// ErrNoKey means no master key is configured, so secrets can be neither
// stored nor read.
var ErrNoKey = errors.New("TENANT_SECRET_KEY is not set")

// Box seals and opens secrets. The zero value has no key.
type Box struct {
	aead cipher.AEAD
}

// New parses a 32-byte key given as base64 or hex. An empty key gives a Box
// without a key, whose Seal and Open return ErrNoKey.
func New(key string) (*Box, error) {
	if key == "" {
		return &Box{}, nil
	}
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != 32 {
		raw, err = hex.DecodeString(key)
	}
	if err != nil || len(raw) != 32 {
		return nil, fmt.Errorf("TENANT_SECRET_KEY must be 32 bytes in base64 or hex")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// HasKey reports whether secrets can be stored.
func (b *Box) HasKey() bool { return b != nil && b.aead != nil }

// Seal encrypts plaintext; the result is nonce || ciphertext.
func (b *Box) Seal(plaintext string) ([]byte, error) {
	if !b.HasKey() {
		return nil, ErrNoKey
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

// Open decrypts what Seal produced.
func (b *Box) Open(sealed []byte) (string, error) {
	if !b.HasKey() {
		return "", ErrNoKey
	}
	n := b.aead.NonceSize()
	if len(sealed) < n {
		return "", errors.New("secretbox: ciphertext too short")
	}
	plain, err := b.aead.Open(nil, sealed[:n], sealed[n:], nil)
	if err != nil {
		return "", errors.New("secretbox: cannot decrypt (wrong key?)")
	}
	return string(plain), nil
}
