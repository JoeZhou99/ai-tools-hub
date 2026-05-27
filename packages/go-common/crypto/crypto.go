// Package crypto wraps a minimal AES-GCM seal/open with HKDF key derivation
// from the service's SESSION_SECRET. Used to encrypt Feishu refresh tokens
// before they hit the users table — we don't want a stolen DB dump to give
// an attacker 30 days of API access against Feishu.
//
// HKDF lets us derive a stable encryption key from SESSION_SECRET without
// requiring a separate env var; an operator who wants independent rotation
// can set TOKEN_ENCRYPTION_KEY directly.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
)

// Cipher seals and opens short opaque strings. Methods are safe for
// concurrent use; the underlying *cipher.AEAD is goroutine-safe.
type Cipher struct {
	aead cipher.AEAD
}

// New derives a 32-byte AES-256 key from `secret` using HKDF-SHA256 with the
// caller-supplied `info` as the domain-separation tag. Using a distinct
// `info` per use site means key material derived for refresh tokens cannot
// be confused with material derived for any future ciphertext purpose.
func New(secret []byte, info string) (*Cipher, error) {
	if len(secret) < 16 {
		return nil, errors.New("crypto: secret must be >= 16 bytes")
	}
	key, err := hkdf.Key(sha256.New, secret, nil, info, 32)
	if err != nil {
		return nil, fmt.Errorf("hkdf: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("gcm: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Seal returns nonce || ciphertext || tag, ready to write to a bytea column.
// A fresh random nonce is used on every call.
func (c *Cipher) Seal(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, plaintext, nil), nil
}

// Open reverses Seal. Returns an error on any tampering (auth tag mismatch),
// short input, or wrong key.
func (c *Cipher) Open(sealed []byte) ([]byte, error) {
	ns := c.aead.NonceSize()
	if len(sealed) < ns {
		return nil, errors.New("crypto: ciphertext shorter than nonce")
	}
	nonce, body := sealed[:ns], sealed[ns:]
	return c.aead.Open(nil, nonce, body, nil)
}
