package crypto

import (
	"crypto/rand"
	"testing"
)

func TestDeriveKey(t *testing.T) {
	sharedSecret := make([]byte, 32)
	if _, err := rand.Read(sharedSecret); err != nil {
		t.Fatalf("generating shared secret: %v", err)
	}

	salt := []byte("session-id-12345")
	key, err := DeriveKey(sharedSecret, salt, "test-info", 32)
	if err != nil {
		t.Fatalf("DeriveKey failed: %v", err)
	}

	if len(key) != 32 {
		t.Errorf("derived key length: got %d, want 32", len(key))
	}
}

func TestDeriveKeyDifferentSalt(t *testing.T) {
	sharedSecret := make([]byte, 32)
	if _, err := rand.Read(sharedSecret); err != nil {
		t.Fatalf("generating shared secret: %v", err)
	}

	key1, err := DeriveKey(sharedSecret, []byte("session-1"), "info", 32)
	if err != nil {
		t.Fatalf("DeriveKey with salt1 failed: %v", err)
	}

	key2, err := DeriveKey(sharedSecret, []byte("session-2"), "info", 32)
	if err != nil {
		t.Fatalf("DeriveKey with salt2 failed: %v", err)
	}

	if string(key1) == string(key2) {
		t.Error("different salts should produce different keys")
	}
}
