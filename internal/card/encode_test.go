package card

import (
	"strings"
	"testing"
)

func TestEncodeDecodeCard(t *testing.T) {
	c := &ConnectionCard{
		Version:    CardVersion,
		ListenPort: 9999,
		LANAddrs:   []string{"192.168.1.1"},
		PublicAddr: "1.2.3.4",
		TLSFingerprint: [4]byte{0x01, 0x02, 0x03, 0x04},
		PublicKey:  [32]byte{},
	}

	encoded, err := EncodeCard(c)
	if err != nil {
		t.Fatalf("EncodeCard failed: %v", err)
	}

	decoded, err := DecodeCard(encoded)
	if err != nil {
		t.Fatalf("DecodeCard failed: %v", err)
	}

	if decoded.Version != c.Version {
		t.Errorf("Version mismatch: got %d, want %d", decoded.Version, c.Version)
	}
	if decoded.ListenPort != c.ListenPort {
		t.Errorf("ListenPort mismatch: got %d, want %d", decoded.ListenPort, c.ListenPort)
	}
	if decoded.PublicAddr != c.PublicAddr {
		t.Errorf("PublicAddr mismatch: got %q, want %q", decoded.PublicAddr, c.PublicAddr)
	}
	if decoded.TLSFingerprint != c.TLSFingerprint {
		t.Errorf("TLSFingerprint mismatch")
	}
	if decoded.PublicKey != c.PublicKey {
		t.Errorf("PublicKey mismatch")
	}
}

func TestEncodeCardFormat(t *testing.T) {
	c := &ConnectionCard{
		Version:    CardVersion,
		ListenPort: 1234,
		LANAddrs:   []string{"10.0.0.1"},
		PublicAddr: "5.6.7.8",
		TLSFingerprint: [4]byte{0xFF, 0xEE, 0xDD, 0xCC},
		PublicKey:  [32]byte{},
	}

	encoded, err := EncodeCard(c)
	if err != nil {
		t.Fatalf("EncodeCard failed: %v", err)
	}

	// Check that dashes appear every 5 characters
	parts := strings.Split(encoded, "-")
	for i, part := range parts {
		if i < len(parts)-1 && len(part) != 5 {
			t.Errorf("part %d length: got %d, want 5 (encoded=%q)", i, len(part), encoded)
		}
	}

	// Verify only Base58 characters and dashes
	validChars := bitcoinAlphabet + "-"
	for i, ch := range encoded {
		if !strings.ContainsRune(validChars, ch) {
			t.Errorf("invalid character at position %d: %c", i, ch)
		}
	}
}
