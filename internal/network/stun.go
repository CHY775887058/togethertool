package network

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"

	"togethertool/internal/card"
)

// STUN constants (RFC 5389).
const (
	stunMagicCookie uint32 = 0x2112A442

	stunBindingRequest  uint16 = 0x0001
	stunBindingResponse uint16 = 0x0101

	attrMappedAddress     uint16 = 0x0001
	attrXORMappedAddress uint16 = 0x0020
	attrChangeRequest    uint16 = 0x0003

	stunHeaderSize = 20 // 2+2+4+12
	stunTxIDSize   = 12

	stunTimeout = 3 * time.Second
)

// STUN server list.
var stunServers = []string{
	"stun.l.google.com:19302",
	"stun1.l.google.com:19302",
	"stun.cloudflare.com:3478",
	"stun.miwifi.com:3478",
}

// stunMessage represents a STUN message.
type stunMessage struct {
	msgType uint16
	txID    [stunTxIDSize]byte
	attrs   []stunAttr
}

type stunAttr struct {
	attrType uint16
	value    []byte
}

// encode serializes the STUN message into bytes.
func (m *stunMessage) encode() []byte {
	// Calculate total attributes length.
	attrsLen := 0
	for _, a := range m.attrs {
		attrsLen += 4 + len(a.value) // type(2) + length(2) + value
		// Pad to 4-byte boundary.
		attrsLen += (4 - len(a.value)%4) % 4
	}

	buf := make([]byte, stunHeaderSize+attrsLen)

	// Message type.
	binary.BigEndian.PutUint16(buf[0:2], m.msgType)
	// Message length (not including 20-byte header).
	binary.BigEndian.PutUint16(buf[2:4], uint16(attrsLen))
	// Magic cookie.
	binary.BigEndian.PutUint32(buf[4:8], stunMagicCookie)
	// Transaction ID.
	copy(buf[8:20], m.txID[:])

	off := stunHeaderSize
	for _, a := range m.attrs {
		binary.BigEndian.PutUint16(buf[off:off+2], a.attrType)
		off += 2
		binary.BigEndian.PutUint16(buf[off:off+2], uint16(len(a.value)))
		off += 2
		copy(buf[off:], a.value)
		off += len(a.value)
		// Pad to 4-byte boundary.
		pad := (4 - len(a.value)%4) % 4
		off += pad
	}

	return buf
}

// decodeStunMessage parses a STUN message from bytes.
func decodeStunMessage(data []byte) (*stunMessage, error) {
	if len(data) < stunHeaderSize {
		return nil, errors.New("STUN message too short")
	}

	msg := &stunMessage{
		msgType: binary.BigEndian.Uint16(data[0:2]),
	}

	msgLen := int(binary.BigEndian.Uint16(data[2:4]))
	if len(data) < stunHeaderSize+msgLen {
		return nil, fmt.Errorf("STUN message truncated: have %d, need %d", len(data), stunHeaderSize+msgLen)
	}

	cookie := binary.BigEndian.Uint32(data[4:8])
	if cookie != stunMagicCookie {
		return nil, fmt.Errorf("invalid STUN magic cookie: %x", cookie)
	}

	copy(msg.txID[:], data[8:20])

	// Parse attributes.
	off := stunHeaderSize
	for off < stunHeaderSize+msgLen {
		if off+4 > len(data) {
			break
		}
		attrType := binary.BigEndian.Uint16(data[off : off+2])
		attrLen := int(binary.BigEndian.Uint16(data[off+2 : off+4]))
		off += 4

		if off+attrLen > len(data) {
			break
		}

		value := make([]byte, attrLen)
		copy(value, data[off:off+attrLen])
		msg.attrs = append(msg.attrs, stunAttr{attrType: attrType, value: value})

		off += attrLen
		// Pad to 4-byte boundary.
		off += (4 - attrLen%4) % 4
	}

	return msg, nil
}

// newBindingRequest creates a STUN Binding Request with a random transaction ID.
func newBindingRequest(changeIP, changePort bool) *stunMessage {
	var txID [stunTxIDSize]byte
	rand.Read(txID[:])

	msg := &stunMessage{
		msgType: stunBindingRequest,
		txID:    txID,
	}

	if changeIP || changePort {
		var flags uint32
		if changeIP {
			flags |= 0x00000004
		}
		if changePort {
			flags |= 0x00000002
		}
		val := make([]byte, 4)
		binary.BigEndian.PutUint32(val, flags)
		msg.attrs = append(msg.attrs, stunAttr{attrType: attrChangeRequest, value: val})
	}

	return msg
}

// parseMappedAddress extracts the IP and port from a MAPPED-ADDRESS attribute.
func parseMappedAddress(value []byte) (ip net.IP, port uint16, err error) {
	if len(value) < 4 {
		return nil, 0, errors.New("MAPPED-ADDRESS attribute too short")
	}
	family := value[1]
	port = binary.BigEndian.Uint16(value[2:4])
	switch family {
	case 0x01: // IPv4
		if len(value) < 8 {
			return nil, 0, errors.New("IPv4 MAPPED-ADDRESS too short")
		}
		ip = net.IP(value[4:8])
	case 0x02: // IPv6
		if len(value) < 20 {
			return nil, 0, errors.New("IPv6 MAPPED-ADDRESS too short")
		}
		ip = net.IP(value[4:20])
	default:
		return nil, 0, fmt.Errorf("unknown address family: %d", family)
	}
	return ip, port, nil
}

// parseXORMappedAddress extracts the IP and port from an XOR-MAPPED-ADDRESS attribute.
func parseXORMappedAddress(value []byte, txID [stunTxIDSize]byte) (ip net.IP, port uint16, err error) {
	if len(value) < 4 {
		return nil, 0, errors.New("XOR-MAPPED-ADDRESS attribute too short")
	}

	family := value[1]
	// XOR port with upper 16 bits of magic cookie.
	port = binary.BigEndian.Uint16(value[2:4]) ^ uint16(stunMagicCookie>>16)

	cookieBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(cookieBytes, stunMagicCookie)

	switch family {
	case 0x01: // IPv4
		if len(value) < 8 {
			return nil, 0, errors.New("IPv4 XOR-MAPPED-ADDRESS too short")
		}
		ip = make(net.IP, 4)
		for i := 0; i < 4; i++ {
			ip[i] = value[4+i] ^ cookieBytes[i]
		}
	case 0x02: // IPv6
		if len(value) < 20 {
			return nil, 0, errors.New("IPv6 XOR-MAPPED-ADDRESS too short")
		}
		ip = make(net.IP, 16)
		for i := 0; i < 4; i++ {
			ip[i] = value[4+i] ^ cookieBytes[i]
		}
		for i := 0; i < 12; i++ {
			ip[4+i] = value[8+i] ^ txID[i]
		}
	default:
		return nil, 0, fmt.Errorf("unknown address family: %d", family)
	}
	return ip, port, nil
}

// extractMappedAddr extracts the mapped address from a STUN response.
// It tries XOR-MAPPED-ADDRESS first, then falls back to MAPPED-ADDRESS.
func extractMappedAddr(msg *stunMessage) (net.IP, uint16, error) {
	// Try XOR-MAPPED-ADDRESS first (RFC 5389).
	for _, a := range msg.attrs {
		if a.attrType == attrXORMappedAddress {
			return parseXORMappedAddress(a.value, msg.txID)
		}
	}
	// Fallback to MAPPED-ADDRESS (RFC 3489).
	for _, a := range msg.attrs {
		if a.attrType == attrMappedAddress {
			return parseMappedAddress(a.value)
		}
	}
	return nil, 0, errors.New("no MAPPED-ADDRESS or XOR-MAPPED-ADDRESS attribute found")
}

// resolveSTUNServer resolves a STUN server address to a UDP address.
func resolveSTUNServer(addr string) (*net.UDPAddr, error) {
	return net.ResolveUDPAddr("udp", addr)
}

// stunTransaction sends a STUN request and reads the response.
// It uses the provided UDP connection (so the same local port can be reused).
func stunTransaction(conn *net.UDPConn, serverAddr *net.UDPAddr, req *stunMessage) (*stunMessage, error) {
	data := req.encode()

	if err := conn.SetReadDeadline(time.Now().Add(stunTimeout)); err != nil {
		return nil, fmt.Errorf("setting read deadline: %w", err)
	}

	if _, err := conn.WriteToUDP(data, serverAddr); err != nil {
		return nil, fmt.Errorf("sending STUN request: %w", err)
	}

	buf := make([]byte, 1500)
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			return nil, fmt.Errorf("reading STUN response: %w", err)
		}

		resp, err := decodeStunMessage(buf[:n])
		if err != nil {
			continue // skip invalid messages
		}

		// Check if this is a response to our request.
		if resp.msgType != stunBindingResponse {
			continue
		}
		if resp.txID != req.txID {
			continue
		}

		return resp, nil
	}
}

// STUNProbe discovers the public IP address and NAT type using STUN servers.
func STUNProbe() (publicAddr string, natType uint8, err error) {
	natType = card.NATUnknown

	// Resolve at least two STUN servers.
	var servers []*net.UDPAddr
	for _, s := range stunServers {
		addr, resolveErr := resolveSTUNServer(s)
		if resolveErr != nil {
			continue
		}
		servers = append(servers, addr)
		if len(servers) >= 2 {
			break
		}
	}
	if len(servers) < 1 {
		return "", card.NATUnknown, errors.New("no STUN servers reachable")
	}

	// Bind a local UDP socket.
	localAddr := &net.UDPAddr{IP: net.IPv4zero, Port: 0}
	conn, err := net.ListenUDP("udp", localAddr)
	if err != nil {
		return "", card.NATUnknown, fmt.Errorf("binding UDP socket: %w", err)
	}
	defer conn.Close()

	// Test I: Send Binding Request to first server, get mapped address.
	req1 := newBindingRequest(false, false)
	resp1, err := stunTransaction(conn, servers[0], req1)
	if err != nil {
		return "", card.NATUnknown, fmt.Errorf("STUN test I failed: %w", err)
	}

	mappedIP1, mappedPort1, err := extractMappedAddr(resp1)
	if err != nil {
		return "", card.NATUnknown, fmt.Errorf("extracting mapped address from test I: %w", err)
	}

	// Check if we have a public IP (no NAT).
	localIPs := getLocalIPs()
	isPublic := false
	for _, lip := range localIPs {
		if lip.Equal(mappedIP1) {
			isPublic = true
			break
		}
	}
	if isPublic {
		publicAddr = fmt.Sprintf("%s:%d", mappedIP1.String(), mappedPort1)
		return publicAddr, card.NATPublic, nil
	}

	publicAddr = fmt.Sprintf("%s:%d", mappedIP1.String(), mappedPort1)

	// Test II: Send Binding Request with CHANGE-REQUEST (change both IP and port).
	// If response received → Full Cone NAT.
	req2 := newBindingRequest(true, true)
	if err := conn.SetReadDeadline(time.Now().Add(stunTimeout)); err != nil {
		return publicAddr, card.NATUnknown, nil
	}
	if _, err := conn.WriteToUDP(req2.encode(), servers[0]); err == nil {
		buf := make([]byte, 1500)
		// Allow extra time for the changed-address response.
		conn.SetReadDeadline(time.Now().Add(stunTimeout))
		n, _, readErr := conn.ReadFromUDP(buf)
		if readErr == nil && n > 0 {
			resp, decodeErr := decodeStunMessage(buf[:n])
			if decodeErr == nil && resp.msgType == stunBindingResponse && resp.txID == req2.txID {
				return publicAddr, card.NATFullCone, nil
			}
		}
	}

	// Test III: Send Binding Request to a different server from the same local port.
	// If mapped address changes → Symmetric NAT.
	if len(servers) >= 2 {
		req3 := newBindingRequest(false, false)
		resp3, err := stunTransaction(conn, servers[1], req3)
		if err != nil {
			// Can't reach second server; default to Port Restricted.
			return publicAddr, card.NATPortRestricted, nil
		}

		mappedIP3, mappedPort3, err := extractMappedAddr(resp3)
		if err != nil {
			return publicAddr, card.NATPortRestricted, nil
		}

		if !mappedIP1.Equal(mappedIP3) || mappedPort1 != mappedPort3 {
			return publicAddr, card.NATSymmetric, nil
		}
	}

	// Test IV: Send Binding Request with CHANGE-REQUEST (change port only).
	// If response received → Address Restricted Cone.
	// Otherwise → Port Restricted Cone.
	req4 := newBindingRequest(false, true)
	if err := conn.SetReadDeadline(time.Now().Add(stunTimeout)); err != nil {
		return publicAddr, card.NATPortRestricted, nil
	}
	if _, err := conn.WriteToUDP(req4.encode(), servers[0]); err == nil {
		buf := make([]byte, 1500)
		conn.SetReadDeadline(time.Now().Add(stunTimeout))
		n, _, readErr := conn.ReadFromUDP(buf)
		if readErr == nil && n > 0 {
			resp, decodeErr := decodeStunMessage(buf[:n])
			if decodeErr == nil && resp.msgType == stunBindingResponse && resp.txID == req4.txID {
				return publicAddr, card.NATAddrRestricted, nil
			}
		}
	}

	// Default: Port Restricted Cone.
	return publicAddr, card.NATPortRestricted, nil
}

// getLocalIPs returns all local non-loopback IPv4 addresses.
func getLocalIPs() []net.IP {
	var ips []net.IP
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				continue
			}
			ipv4 := ip.To4()
			if ipv4 != nil {
				ips = append(ips, ipv4)
			}
		}
	}
	return ips
}
