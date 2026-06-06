package card

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const CardVersion uint8 = 2

const (
	NATPublic         uint8 = 0
	NATFullCone       uint8 = 1
	NATAddrRestricted uint8 = 2
	NATPortRestricted uint8 = 3
	NATSymmetric      uint8 = 4
	NATUnknown        uint8 = 5
)

const (
	ProtoTCP  uint8 = 0x01
	ProtoQUIC uint8 = 0x02
)

const (
	maxLANAddrs = 4
	maxAddrLen  = 255
)

// ConnectionCard carries only the information required to establish a connection.
// Optional metadata (DeviceName, NATType, etc.) is exchanged during handshake.
type ConnectionCard struct {
	Version        uint8
	ListenPort     uint16
	LANAddrs       []string // max 4, IP only (port = ListenPort)
	PublicAddr     string
	TLSFingerprint [4]byte
	PublicKey      [32]byte // X25519 ECDH long-term public key
}

// MarshalBinary serializes the ConnectionCard into a compact binary format:
//
//	[Version][ListenPort][LANAddrsCount][LANAddrs...][PublicAddrLen][PublicAddr][TLSFingerprint][PublicKey]
func (c *ConnectionCard) MarshalBinary() ([]byte, error) {
	if len(c.LANAddrs) > maxLANAddrs {
		return nil, fmt.Errorf("too many LAN addresses: %d, max %d", len(c.LANAddrs), maxLANAddrs)
	}
	if len(c.PublicAddr) > maxAddrLen {
		return nil, fmt.Errorf("public address too long: %d bytes, max %d", len(c.PublicAddr), maxAddrLen)
	}
	for i, addr := range c.LANAddrs {
		if len(addr) > maxAddrLen {
			return nil, fmt.Errorf("LAN address[%d] too long: %d bytes, max %d", i, len(addr), maxAddrLen)
		}
	}

	size := 1 + // Version
		2 + // ListenPort
		1 // LANAddrsCount
	for _, addr := range c.LANAddrs {
		size += 1 + len(addr) // AddrLen + Addr
	}
	size += 1 + len(c.PublicAddr) + // PublicAddrLen + PublicAddr
		4 + // TLSFingerprint
		32 // PublicKey

	buf := make([]byte, 0, size)

	// Version
	buf = append(buf, c.Version)

	// ListenPort (big-endian)
	var portBuf [2]byte
	binary.BigEndian.PutUint16(portBuf[:], c.ListenPort)
	buf = append(buf, portBuf[:]...)

	// LANAddrs
	buf = append(buf, uint8(len(c.LANAddrs)))
	for _, addr := range c.LANAddrs {
		buf = append(buf, uint8(len(addr)))
		buf = append(buf, addr...)
	}

	// PublicAddr
	buf = append(buf, uint8(len(c.PublicAddr)))
	buf = append(buf, c.PublicAddr...)

	// TLSFingerprint
	buf = append(buf, c.TLSFingerprint[:]...)

	// PublicKey
	buf = append(buf, c.PublicKey[:]...)

	return buf, nil
}

// UnmarshalBinary deserializes a byte slice into the ConnectionCard.
func (c *ConnectionCard) UnmarshalBinary(data []byte) error {
	// Minimum size: Version(1) + ListenPort(2) + LANAddrsCount(1) + PublicAddrLen(1) + TLSFingerprint(4) + PublicKey(32) = 41
	if len(data) < 41 {
		return errors.New("card data too short")
	}

	off := 0

	// Version
	c.Version = data[off]
	off++

	// ListenPort
	c.ListenPort = binary.BigEndian.Uint16(data[off : off+2])
	off += 2

	// LANAddrs
	lanCount := int(data[off])
	off++
	if lanCount > maxLANAddrs {
		return fmt.Errorf("too many LAN addresses: %d, max %d", lanCount, maxLANAddrs)
	}
	c.LANAddrs = make([]string, 0, lanCount)
	for i := 0; i < lanCount; i++ {
		if off >= len(data) {
			return fmt.Errorf("invalid LAN address[%d] length byte", i)
		}
		addrLen := int(data[off])
		off++
		if off+addrLen > len(data) {
			return fmt.Errorf("invalid LAN address[%d] data", i)
		}
		c.LANAddrs = append(c.LANAddrs, string(data[off:off+addrLen]))
		off += addrLen
	}

	// PublicAddr
	if off >= len(data) {
		return errors.New("missing public address length")
	}
	pubAddrLen := int(data[off])
	off++
	if off+pubAddrLen > len(data) {
		return errors.New("invalid public address length")
	}
	c.PublicAddr = string(data[off : off+pubAddrLen])
	off += pubAddrLen

	// TLSFingerprint
	if off+4 > len(data) {
		return errors.New("invalid TLS fingerprint")
	}
	copy(c.TLSFingerprint[:], data[off:off+4])
	off += 4

	// PublicKey
	if off+32 > len(data) {
		return errors.New("invalid public key")
	}
	copy(c.PublicKey[:], data[off:off+32])
	off += 32

	return nil
}
