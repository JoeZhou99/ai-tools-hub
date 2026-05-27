package crypto

import (
	"bytes"
	"testing"
)

func TestCipherRoundTrip(t *testing.T) {
	c, err := New([]byte("dev-secret-please-rotate-in-production-stack"), "test")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	plain := []byte("super-secret-feishu-refresh-token-value")
	sealed, err := c.Seal(plain)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if bytes.Equal(sealed, plain) {
		t.Fatalf("ciphertext equals plaintext")
	}
	got, err := c.Open(sealed)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("roundtrip mismatch: got %q want %q", got, plain)
	}
}

func TestCipherTamperDetection(t *testing.T) {
	c, _ := New([]byte("dev-secret-please-rotate-in-production-stack"), "test")
	sealed, _ := c.Seal([]byte("hello"))
	// Flip a bit in the auth tag.
	sealed[len(sealed)-1] ^= 1
	if _, err := c.Open(sealed); err == nil {
		t.Fatalf("expected error on tampered ciphertext")
	}
}

func TestDifferentInfoYieldsDifferentKey(t *testing.T) {
	a, _ := New([]byte("dev-secret-please-rotate-in-production-stack"), "info-a")
	b, _ := New([]byte("dev-secret-please-rotate-in-production-stack"), "info-b")
	sealed, _ := a.Seal([]byte("hello"))
	if _, err := b.Open(sealed); err == nil {
		t.Fatalf("Cipher with different info should not open A's ciphertext")
	}
}

func TestNonceIsRandom(t *testing.T) {
	c, _ := New([]byte("dev-secret-please-rotate-in-production-stack"), "test")
	a, _ := c.Seal([]byte("same"))
	b, _ := c.Seal([]byte("same"))
	if bytes.Equal(a, b) {
		t.Fatalf("two seals of the same plaintext produced identical ciphertext")
	}
}
