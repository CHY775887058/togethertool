package session

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"

	"togethertool/internal/crypto"
)

const (
	MsgReady            uint16 = 0x0002
	MsgHeartbeat        uint16 = 0x0003
	MsgHeartbeatAck     uint16 = 0x0004
	MsgTransferOffer    uint16 = 0x0100
	MsgTransferAccept   uint16 = 0x0101
	MsgTransferReject   uint16 = 0x0102
	MsgChunkData        uint16 = 0x0103
	MsgChunkAck         uint16 = 0x0104
	MsgTransferComplete uint16 = 0x0105
	MsgTransferVerify   uint16 = 0x0106
	MsgTransferCancel   uint16 = 0x0107
	MsgResumeRequest    uint16 = 0x0200
	MsgResumeAccept     uint16 = 0x0201
	MsgReverseOffer     uint16 = 0x0300
	MsgReverseAccept    uint16 = 0x0301
	MsgReverseReject    uint16 = 0x0302
	MsgSpeedTestRequest uint16 = 0x0400
	MsgSpeedTestAccept  uint16 = 0x0401
	MsgSpeedTestData    uint16 = 0x0402
	MsgSpeedTestResult  uint16 = 0x0403
	MsgSpeedTestAck     uint16 = 0x0404

	// 握手后信息交换
	MsgPeerInfo uint16 = 0x0500

	// 共享清单协议
	MsgShareUpdate     uint16 = 0x0600 // 添加/移除共享文件
	MsgDownloadRequest uint16 = 0x0601 // 请求下载共享文件
	MsgDownloadReject  uint16 = 0x0602 // 拒绝下载请求（文件已移除）
)

// Wire format:
// [4-byte total length (big-endian)] [2-byte message type (big-endian, plaintext)] [16-byte GCM tag] [encrypted payload]
// total_length = 2 (msg type) + 16 (tag) + len(encrypted_payload)
// AAD = message type (2 bytes big-endian)
// Nonce = GenerateNonce(sessionID, counter) where counter increments: send=0,2,4... recv=1,3,5...

const (
	lengthFieldSize = 4
	typeFieldSize   = 2
	minPayloadSize  = crypto.GCMTagSize // at minimum the GCM tag must be present
	maxTotalLength  = 1 << 24           // 16 MB safety limit
)

// Message represents a typed message on the encrypted channel.
type Message struct {
	Type    uint16
	Payload []byte
}

// WriteMessage encrypts and writes a message to the connection.
// It increments the counter by 2 after a successful write.
func WriteMessage(conn net.Conn, msg *Message, key []byte, sessionID []byte, counter *uint64) error {
	// Build AAD from message type.
	var aad [2]byte
	binary.BigEndian.PutUint16(aad[:], msg.Type)

	// Generate nonce from sessionID and counter.
	nonce := crypto.GenerateNonce(sessionID, *counter)

	// Encrypt: result is tag(16) + ciphertext.
	encrypted, err := crypto.AESGCMEncrypt(key, nonce, msg.Payload, aad[:])
	if err != nil {
		return fmt.Errorf("encrypting message: %w", err)
	}

	// total_length = 2 (msg type) + len(encrypted)
	totalLength := uint32(typeFieldSize + len(encrypted))
	if totalLength > maxTotalLength {
		return fmt.Errorf("message too large: %d bytes", totalLength)
	}

	// Write: [4-byte total length] [2-byte msg type] [encrypted payload]
	var header [lengthFieldSize + typeFieldSize]byte
	binary.BigEndian.PutUint32(header[:lengthFieldSize], totalLength)
	binary.BigEndian.PutUint16(header[lengthFieldSize:], msg.Type)

	if _, err := conn.Write(header[:]); err != nil {
		return fmt.Errorf("writing header: %w", err)
	}
	if _, err := conn.Write(encrypted); err != nil {
		return fmt.Errorf("writing encrypted payload: %w", err)
	}

	*counter += 2
	return nil
}

// ReadMessage reads and decrypts a message from the connection.
// It increments the counter by 2 after a successful read.
func ReadMessage(conn net.Conn, key []byte, sessionID []byte, counter *uint64) (*Message, error) {
	// Read the 4-byte total length.
	var lenBuf [lengthFieldSize]byte
	if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
		return nil, fmt.Errorf("reading length: %w", err)
	}
	totalLength := binary.BigEndian.Uint32(lenBuf[:])

	if totalLength < typeFieldSize+minPayloadSize {
		return nil, fmt.Errorf("invalid total length: %d (minimum %d)", totalLength, typeFieldSize+minPayloadSize)
	}
	if totalLength > maxTotalLength {
		return nil, fmt.Errorf("total length too large: %d", totalLength)
	}

	// Read the rest: [2-byte msg type] [encrypted payload].
	rest := make([]byte, totalLength)
	if _, err := io.ReadFull(conn, rest); err != nil {
		return nil, fmt.Errorf("reading message body: %w", err)
	}

	msgType := binary.BigEndian.Uint16(rest[:typeFieldSize])
	encrypted := rest[typeFieldSize:]

	// Build AAD from message type.
	var aad [2]byte
	binary.BigEndian.PutUint16(aad[:], msgType)

	// Generate nonce from sessionID and counter.
	nonce := crypto.GenerateNonce(sessionID, *counter)

	// Decrypt: input is tag(16) + ciphertext.
	plaintext, err := crypto.AESGCMDecrypt(key, nonce, encrypted, aad[:])
	if err != nil {
		return nil, fmt.Errorf("decrypting message: %w", err)
	}

	*counter += 2
	return &Message{
		Type:    msgType,
		Payload: plaintext,
	}, nil
}
