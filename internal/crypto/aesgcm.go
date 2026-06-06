package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
)

const (
	// AESKeySize is the AES-256 key size in bytes.
	AESKeySize = 32
	// GCMNonceSize is the standard GCM nonce size in bytes.
	GCMNonceSize = 12
	// GCMTagSize is the GCM authentication tag size in bytes.
	GCMTagSize = 16
)

// AESGCMEncrypt encrypts plaintext using AES-256-GCM with the given key, nonce, and AAD.
// Returns tag(16 bytes) + ciphertext.
func AESGCMEncrypt(key, nonce, plaintext, aad []byte) ([]byte, error) {
	if len(key) != AESKeySize {
		return nil, fmt.Errorf("invalid key size: got %d, want %d", len(key), AESKeySize)
	}
	if len(nonce) != GCMNonceSize {
		return nil, fmt.Errorf("invalid nonce size: got %d, want %d", len(nonce), GCMNonceSize)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("creating AES cipher: %w", err)
	}

	aead, err := cipher.NewGCMWithTagSize(block, GCMTagSize)
	if err != nil {
		return nil, fmt.Errorf("creating GCM: %w", err)
	}

	// Seal appends the ciphertext to the dst prefix and returns tag + ciphertext.
	// We want tag(16) + ciphertext, so we use a custom layout.
	ciphertext := aead.Seal(nil, nonce, plaintext, aad)
	// GCM Seal returns ciphertext + tag, we need tag + ciphertext.
	tag := ciphertext[len(ciphertext)-GCMTagSize:]
	ct := ciphertext[:len(ciphertext)-GCMTagSize]

	result := make([]byte, 0, GCMTagSize+len(ct))
	result = append(result, tag...)
	result = append(result, ct...)

	return result, nil
}

// AESGCMDecrypt decrypts data using AES-256-GCM with the given key, nonce, and AAD.
// data must be tag(16 bytes) + ciphertext.
func AESGCMDecrypt(key, nonce, data, aad []byte) ([]byte, error) {
	if len(key) != AESKeySize {
		return nil, fmt.Errorf("invalid key size: got %d, want %d", len(key), AESKeySize)
	}
	if len(nonce) != GCMNonceSize {
		return nil, fmt.Errorf("invalid nonce size: got %d, want %d", len(nonce), GCMNonceSize)
	}
	if len(data) < GCMTagSize {
		return nil, fmt.Errorf("invalid data size: got %d, minimum %d", len(data), GCMTagSize)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("creating AES cipher: %w", err)
	}

	aead, err := cipher.NewGCMWithTagSize(block, GCMTagSize)
	if err != nil {
		return nil, fmt.Errorf("creating GCM: %w", err)
	}

	// Reconstruct GCM format: ciphertext + tag.
	tag := data[:GCMTagSize]
	ct := data[GCMTagSize:]
	gcmData := make([]byte, 0, len(ct)+GCMTagSize)
	gcmData = append(gcmData, ct...)
	gcmData = append(gcmData, tag...)

	plaintext, err := aead.Open(nil, nonce, gcmData, aad)
	if err != nil {
		return nil, fmt.Errorf("AES-GCM decryption failed: %w", err)
	}

	return plaintext, nil
}

// GenerateNonce creates a 12-byte nonce from a session ID and counter.
// Format: sessionID[:4] + 8-byte big-endian counter.
func GenerateNonce(sessionID []byte, counter uint64) []byte {
	nonce := make([]byte, GCMNonceSize)
	if len(sessionID) >= 4 {
		copy(nonce[:4], sessionID[:4])
	} else {
		copy(nonce[:4], sessionID)
	}
	binary.BigEndian.PutUint64(nonce[4:], counter)
	return nonce
}

// ConstantTimeCompare performs a constant-time comparison of two byte slices.
func ConstantTimeCompare(x, y []byte) bool {
	return subtle.ConstantTimeCompare(x, y) == 1
}
