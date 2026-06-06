package crypto

import (
	"crypto/rand"
	"testing"

	"github.com/cloudflare/circl/dh/x25519"
)

func TestECDHSharedSecret(t *testing.T) {
	// Generate two X25519 key pairs
	var priv1, pub1 x25519.Key
	var priv2, pub2 x25519.Key

	if _, err := rand.Read(priv1[:]); err != nil {
		t.Fatalf("generating priv1: %v", err)
	}
	x25519.KeyGen(&pub1, &priv1)

	if _, err := rand.Read(priv2[:]); err != nil {
		t.Fatalf("generating priv2: %v", err)
	}
	x25519.KeyGen(&pub2, &priv2)

	// Compute shared secret from both sides
	shared1, err := ECDHSharedSecret(priv1[:], pub2[:])
	if err != nil {
		t.Fatalf("ECDHSharedSecret side 1 failed: %v", err)
	}

	shared2, err := ECDHSharedSecret(priv2[:], pub1[:])
	if err != nil {
		t.Fatalf("ECDHSharedSecret side 2 failed: %v", err)
	}

	if string(shared1) != string(shared2) {
		t.Error("shared secrets from both sides do not match")
	}
}

func TestECDHSharedSecretDifferentPairs(t *testing.T) {
	var priv1, pub1 x25519.Key
	var priv2, pub2 x25519.Key
	var priv3, pub3 x25519.Key

	if _, err := rand.Read(priv1[:]); err != nil {
		t.Fatalf("generating priv1: %v", err)
	}
	x25519.KeyGen(&pub1, &priv1)

	if _, err := rand.Read(priv2[:]); err != nil {
		t.Fatalf("generating priv2: %v", err)
	}
	x25519.KeyGen(&pub2, &priv2)

	if _, err := rand.Read(priv3[:]); err != nil {
		t.Fatalf("generating priv3: %v", err)
	}
	x25519.KeyGen(&pub3, &priv3)

	// Pair (1,2) vs Pair (1,3) should produce different shared secrets
	shared12, err := ECDHSharedSecret(priv1[:], pub2[:])
	if err != nil {
		t.Fatalf("ECDHSharedSecret (1,2) failed: %v", err)
	}

	shared13, err := ECDHSharedSecret(priv1[:], pub3[:])
	if err != nil {
		t.Fatalf("ECDHSharedSecret (1,3) failed: %v", err)
	}

	if string(shared12) == string(shared13) {
		t.Error("different key pairs should produce different shared secrets")
	}
}
