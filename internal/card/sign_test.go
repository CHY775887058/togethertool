package card

import (
	"testing"
)

func TestSignVerifyCardNoOp(t *testing.T) {
	c := &ConnectionCard{
		Version:    CardVersion,
		ListenPort: 9527,
		LANAddrs:   []string{"192.168.1.1"},
		PublicAddr: "1.2.3.4",
		TLSFingerprint: [4]byte{0x01, 0x02, 0x03, 0x04},
		PublicKey:  [32]byte{},
	}

	// SignCard is now a no-op
	if err := SignCard(c, nil); err != nil {
		t.Fatalf("SignCard failed: %v", err)
	}

	// VerifyCard always returns true
	if !VerifyCard(c, nil) {
		t.Error("VerifyCard should always return true in simplified card format")
	}
}
