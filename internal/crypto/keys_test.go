package crypto

import (
	"testing"
)

func TestGenerateOrLoadKeys(t *testing.T) {
	tmpDir := t.TempDir()

	keys, err := GenerateOrLoadKeys(tmpDir)
	if err != nil {
		t.Fatalf("GenerateOrLoadKeys failed: %v", err)
	}

	// ECDH key sizes
	if len(keys.ECDH.PrivateKey) != 32 {
		t.Errorf("ECDH private key size: got %d, want 32", len(keys.ECDH.PrivateKey))
	}
	if len(keys.ECDH.PublicKey) != 32 {
		t.Errorf("ECDH public key size: got %d, want 32", len(keys.ECDH.PublicKey))
	}

	// Ed25519 key sizes
	if len(keys.Ed25519.PrivateKey) != 64 {
		t.Errorf("Ed25519 private key size: got %d, want 64", len(keys.Ed25519.PrivateKey))
	}
	if len(keys.Ed25519.PublicKey) != 32 {
		t.Errorf("Ed25519 public key size: got %d, want 32", len(keys.Ed25519.PublicKey))
	}

	// TLS cert non-empty
	if len(keys.TLSCert) == 0 {
		t.Error("TLS certificate is empty")
	}
}

func TestGenerateOrLoadKeysPersistence(t *testing.T) {
	tmpDir := t.TempDir()

	keys1, err := GenerateOrLoadKeys(tmpDir)
	if err != nil {
		t.Fatalf("first GenerateOrLoadKeys failed: %v", err)
	}

	keys2, err := GenerateOrLoadKeys(tmpDir)
	if err != nil {
		t.Fatalf("second GenerateOrLoadKeys failed: %v", err)
	}

	// Compare ECDH keys
	if string(keys1.ECDH.PrivateKey) != string(keys2.ECDH.PrivateKey) {
		t.Error("ECDH private key mismatch after reload")
	}
	if string(keys1.ECDH.PublicKey) != string(keys2.ECDH.PublicKey) {
		t.Error("ECDH public key mismatch after reload")
	}

	// Compare Ed25519 keys
	if string(keys1.Ed25519.PrivateKey) != string(keys2.Ed25519.PrivateKey) {
		t.Error("Ed25519 private key mismatch after reload")
	}
	if string(keys1.Ed25519.PublicKey) != string(keys2.Ed25519.PublicKey) {
		t.Error("Ed25519 public key mismatch after reload")
	}

	// Compare TLS cert
	if string(keys1.TLSCert) != string(keys2.TLSCert) {
		t.Error("TLS certificate mismatch after reload")
	}
}

func TestTLSFingerprint(t *testing.T) {
	tmpDir := t.TempDir()

	keys, err := GenerateOrLoadKeys(tmpDir)
	if err != nil {
		t.Fatalf("GenerateOrLoadKeys failed: %v", err)
	}

	fp1 := keys.TLSFingerprint()
	fp2 := keys.TLSFingerprint()

	if fp1 != fp2 {
		t.Errorf("TLSFingerprint not deterministic: %x vs %x", fp1, fp2)
	}
}
