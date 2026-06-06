package crypto

import (
	"crypto/sha256"
	"fmt"
	"io"

	"golang.org/x/crypto/hkdf"
)

// DeriveKey derives a key of the specified length using HKDF-SHA256.
// salt can be nil (defaults to a string of zeros), but a non-nil salt is recommended.
// info provides context-specific separation between different derivations.
func DeriveKey(sharedSecret []byte, salt []byte, info string, length int) ([]byte, error) {
	if length <= 0 {
		return nil, fmt.Errorf("derive key: length must be positive, got %d", length)
	}
	if length > sha256.Size*255 {
		return nil, fmt.Errorf("derive key: length %d exceeds maximum %d", length, sha256.Size*255)
	}

	reader := hkdf.New(sha256.New, sharedSecret, salt, []byte(info))
	derived := make([]byte, length)
	if _, err := io.ReadFull(reader, derived); err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}

	return derived, nil
}
