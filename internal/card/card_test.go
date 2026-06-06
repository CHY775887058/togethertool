package card

import (
	"testing"
)

func TestCardMarshalUnmarshal(t *testing.T) {
	c := &ConnectionCard{
		Version:    CardVersion,
		ListenPort: 9527,
		LANAddrs:   []string{"192.168.1.100", "10.0.0.5"},
		PublicAddr: "203.0.113.50",
		TLSFingerprint: [4]byte{0xAA, 0xBB, 0xCC, 0xDD},
		PublicKey:  [32]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32},
	}

	data, err := c.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary failed: %v", err)
	}

	var c2 ConnectionCard
	if err := c2.UnmarshalBinary(data); err != nil {
		t.Fatalf("UnmarshalBinary failed: %v", err)
	}

	if c2.Version != c.Version {
		t.Errorf("Version mismatch: got %d, want %d", c2.Version, c.Version)
	}
	if c2.ListenPort != c.ListenPort {
		t.Errorf("ListenPort mismatch: got %d, want %d", c2.ListenPort, c.ListenPort)
	}
	if len(c2.LANAddrs) != len(c.LANAddrs) {
		t.Fatalf("LANAddrs count mismatch: got %d, want %d", len(c2.LANAddrs), len(c.LANAddrs))
	}
	for i, addr := range c2.LANAddrs {
		if addr != c.LANAddrs[i] {
			t.Errorf("LANAddrs[%d] mismatch: got %q, want %q", i, addr, c.LANAddrs[i])
		}
	}
	if c2.PublicAddr != c.PublicAddr {
		t.Errorf("PublicAddr mismatch: got %q, want %q", c2.PublicAddr, c.PublicAddr)
	}
	if c2.TLSFingerprint != c.TLSFingerprint {
		t.Errorf("TLSFingerprint mismatch: got %v, want %v", c2.TLSFingerprint, c.TLSFingerprint)
	}
	if c2.PublicKey != c.PublicKey {
		t.Errorf("PublicKey mismatch")
	}
}

func TestCardMarshalUnmarshalEmpty(t *testing.T) {
	c := &ConnectionCard{
		Version:    CardVersion,
		ListenPort: 8080,
		LANAddrs:   []string{"192.168.0.1"},
		PublicAddr: "",
	}

	data, err := c.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary failed: %v", err)
	}

	var c2 ConnectionCard
	if err := c2.UnmarshalBinary(data); err != nil {
		t.Fatalf("UnmarshalBinary failed: %v", err)
	}

	if c2.PublicAddr != "" {
		t.Errorf("PublicAddr should be empty, got %q", c2.PublicAddr)
	}
	if len(c2.LANAddrs) != 1 || c2.LANAddrs[0] != "192.168.0.1" {
		t.Errorf("LANAddrs mismatch: got %v", c2.LANAddrs)
	}
}

func TestCardMarshalUnmarshalInvalidData(t *testing.T) {
	var c ConnectionCard
	err := c.UnmarshalBinary([]byte{0x01, 0x02})
	if err == nil {
		t.Error("expected error for truncated data, got nil")
	}

	err = c.UnmarshalBinary([]byte{})
	if err == nil {
		t.Error("expected error for empty data, got nil")
	}
}

func TestCardSizeReduction(t *testing.T) {
	c := &ConnectionCard{
		Version:    CardVersion,
		ListenPort: 9527,
		LANAddrs:   []string{"192.168.1.100", "10.0.0.5", "172.16.0.1", "192.168.0.50"},
		PublicAddr: "203.0.113.50",
		TLSFingerprint: [4]byte{0xAA, 0xBB, 0xCC, 0xDD},
		PublicKey:  [32]byte{},
	}

	data, err := c.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary failed: %v", err)
	}

	// 精简后的 card 固定开销: Version(1) + ListenPort(2) + LANAddrsCount(1) + TLSFingerprint(4) + PublicKey(32) = 40
	// 加上变长部分: LANAddrs 和 PublicAddr
	// 典型大小约 80-100 字节（之前是 150+）
	t.Logf("Simplified card binary size: %d bytes", len(data))

	// 编码后
	encoded, err := EncodeCard(c)
	if err != nil {
		t.Fatalf("EncodeCard failed: %v", err)
	}
	t.Logf("Encoded card string length: %d chars", len(encoded))
}
