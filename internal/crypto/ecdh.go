package crypto

import (
	"fmt"

	"github.com/cloudflare/circl/dh/x25519"
)

// ECDHSharedSecret computes the X25519 shared secret between a private key
// and a peer's public key. Both keys must be 32 bytes.
func ECDHSharedSecret(privateKey, publicKey []byte) ([]byte, error) {
	if len(privateKey) != x25519.Size {
		return nil, fmt.Errorf("invalid private key size: got %d, want %d", len(privateKey), x25519.Size)
	}
	if len(publicKey) != x25519.Size {
		return nil, fmt.Errorf("invalid public key size: got %d, want %d", len(publicKey), x25519.Size)
	}

	var priv x25519.Key
	var pub x25519.Key
	copy(priv[:], privateKey)
	copy(pub[:], publicKey)

	var shared x25519.Key
	x25519.Shared(&shared, &priv, &pub)

	// Check for all-zero shared secret (indicates invalid point).
	var zero x25519.Key
	if shared == zero {
		return nil, fmt.Errorf("X25519 resulted in all-zero shared secret")
	}

	result := make([]byte, x25519.Size)
	copy(result, shared[:])

	return result, nil
}
