package crypto

import (
	"crypto/rand"
	"testing"
)

func TestAESGCMEncryptDecrypt(t *testing.T) {
	key := make([]byte, AESKeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("generating key: %v", err)
	}

	nonce := make([]byte, GCMNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatalf("generating nonce: %v", err)
	}

	plaintext := []byte("hello world, this is a test of AES-256-GCM")
	aad := []byte("additional data")

	ciphertext, err := AESGCMEncrypt(key, nonce, plaintext, aad)
	if err != nil {
		t.Fatalf("AESGCMEncrypt failed: %v", err)
	}

	decrypted, err := AESGCMDecrypt(key, nonce, ciphertext, aad)
	if err != nil {
		t.Fatalf("AESGCMDecrypt failed: %v", err)
	}

	if string(decrypted) != string(plaintext) {
		t.Errorf("decrypted text mismatch: got %q, want %q", decrypted, plaintext)
	}
}

func TestAESGCMWrongKey(t *testing.T) {
	key1 := make([]byte, AESKeySize)
	key2 := make([]byte, AESKeySize)
	if _, err := rand.Read(key1); err != nil {
		t.Fatalf("generating key1: %v", err)
	}
	if _, err := rand.Read(key2); err != nil {
		t.Fatalf("generating key2: %v", err)
	}

	nonce := make([]byte, GCMNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatalf("generating nonce: %v", err)
	}

	plaintext := []byte("secret message")
	aad := []byte("aad")

	ciphertext, err := AESGCMEncrypt(key1, nonce, plaintext, aad)
	if err != nil {
		t.Fatalf("AESGCMEncrypt failed: %v", err)
	}

	_, err = AESGCMDecrypt(key2, nonce, ciphertext, aad)
	if err == nil {
		t.Error("expected error when decrypting with wrong key, got nil")
	}
}

func TestAESGCMWrongAAD(t *testing.T) {
	key := make([]byte, AESKeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("generating key: %v", err)
	}

	nonce := make([]byte, GCMNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatalf("generating nonce: %v", err)
	}

	plaintext := []byte("secret message")
	aad1 := []byte("correct-aad")
	aad2 := []byte("wrong-aad")

	ciphertext, err := AESGCMEncrypt(key, nonce, plaintext, aad1)
	if err != nil {
		t.Fatalf("AESGCMEncrypt failed: %v", err)
	}

	_, err = AESGCMDecrypt(key, nonce, ciphertext, aad2)
	if err == nil {
		t.Error("expected error when decrypting with wrong AAD, got nil")
	}
}

func TestGenerateNonce(t *testing.T) {
	sessionID := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08}
	counter := uint64(42)

	nonce := GenerateNonce(sessionID, counter)

	if len(nonce) != 12 {
		t.Errorf("nonce length: got %d, want 12", len(nonce))
	}

	// First 4 bytes should match sessionID[:4]
	for i := 0; i < 4; i++ {
		if nonce[i] != sessionID[i] {
			t.Errorf("nonce[%d]: got %02x, want %02x", i, nonce[i], sessionID[i])
		}
	}

	// Counter should be big-endian encoded in bytes 4-11
	var counterVal uint64
	for i := 0; i < 8; i++ {
		counterVal = (counterVal << 8) | uint64(nonce[4+i])
	}
	if counterVal != counter {
		t.Errorf("counter in nonce: got %d, want %d", counterVal, counter)
	}
}
