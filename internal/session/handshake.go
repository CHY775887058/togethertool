package session

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"

	"github.com/cloudflare/circl/dh/x25519"

	"togethertool/internal/crypto"
)

const (
	protocolVersion uint8 = 1

	handshakeInfo = "TogetherTool-v1"
	keyLength     = 32 // AES-256

	sessionIDLength = 16
	publicKeyLength = 32 // X25519
)

// HelloMsg is the HELLO message sent from receiver (client) to sharer (server).
type HelloMsg struct {
	Version         uint8  `json:"version"`
	CardFingerprint []byte `json:"card_fingerprint"` // SHA256(connection_card)[:4]
	PublicKey       []byte `json:"public_key"`       // X25519 public key (32 bytes)
}

// WelcomeMsg is the WELCOME message sent from sharer (server) to receiver (client).
type WelcomeMsg struct {
	Version   uint8  `json:"version"`
	Status    string `json:"status"` // "ok", "card_not_found", "version_mismatch"
	PublicKey []byte `json:"public_key"`
	SessionID []byte `json:"session_id"` // 16 bytes random
}

// writeHandshakeMsg writes a length-prefixed JSON handshake message.
func writeHandshakeMsg(conn net.Conn, v interface{}) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshaling handshake message: %w", err)
	}

	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(data)))

	if _, err := conn.Write(lenBuf[:]); err != nil {
		return fmt.Errorf("writing handshake length: %w", err)
	}
	if _, err := conn.Write(data); err != nil {
		return fmt.Errorf("writing handshake data: %w", err)
	}

	return nil
}

// readHandshakeMsg reads a length-prefixed JSON handshake message.
func readHandshakeMsg(conn net.Conn, v interface{}) error {
	var lenBuf [4]byte
	if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
		return fmt.Errorf("reading handshake length: %w", err)
	}

	length := binary.BigEndian.Uint32(lenBuf[:])
	if length > 1<<20 { // 1 MB safety limit for handshake messages
		return fmt.Errorf("handshake message too large: %d bytes", length)
	}

	data := make([]byte, length)
	if _, err := io.ReadFull(conn, data); err != nil {
		return fmt.Errorf("reading handshake data: %w", err)
	}

	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("unmarshaling handshake message: %w", err)
	}

	return nil
}

// computeSessionKey derives the AES-256-GCM session key from the shared secret and session ID.
func computeSessionKey(sharedSecret, sessionID []byte) ([]byte, error) {
	return crypto.DeriveKey(sharedSecret, sessionID, handshakeInfo, keyLength)
}

// CardFingerprint computes SHA256(cardData)[:4].
func CardFingerprint(cardData []byte) []byte {
	h := sha256.Sum256(cardData)
	fp := make([]byte, 4)
	copy(fp, h[:4])
	return fp
}

// deriveX25519PublicKey derives the X25519 public key from a private key.
func deriveX25519PublicKey(privateKey []byte) []byte {
	var priv x25519.Key
	copy(priv[:], privateKey)
	var pub x25519.Key
	x25519.KeyGen(&pub, &priv)
	result := make([]byte, x25519.Size)
	copy(result, pub[:])
	return result
}

// ServerHandshake performs the server-side (sharer) handshake.
// It reads the client's HELLO, validates the version, sends WELCOME,
// and returns an established Session.
// In lenient connection policy, card fingerprint verification is skipped —
// any client with the correct protocol version is accepted.
func ServerHandshake(conn net.Conn, myPrivateKey []byte) (*Session, error) {
	// 1. Read HELLO from client.
	var hello HelloMsg
	if err := readHandshakeMsg(conn, &hello); err != nil {
		return nil, fmt.Errorf("reading HELLO: %w", err)
	}

	// 2. Validate version.
	if hello.Version != protocolVersion {
		welcome := WelcomeMsg{
			Version: protocolVersion,
			Status:  "version_mismatch",
		}
		_ = writeHandshakeMsg(conn, &welcome)
		return nil, fmt.Errorf("version mismatch: client version %d, server version %d", hello.Version, protocolVersion)
	}

	// 3. Validate peer public key.
	if len(hello.PublicKey) != publicKeyLength {
		return nil, fmt.Errorf("invalid public key length: got %d, want %d", len(hello.PublicKey), publicKeyLength)
	}

	// 5. Generate session ID.
	sessionID := make([]byte, sessionIDLength)
	if _, err := rand.Read(sessionID); err != nil {
		return nil, fmt.Errorf("generating session ID: %w", err)
	}

	// 6. Compute shared secret.
	sharedSecret, err := crypto.ECDHSharedSecret(myPrivateKey, hello.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("computing shared secret: %w", err)
	}

	// 7. Derive session key.
	key, err := computeSessionKey(sharedSecret, sessionID)
	if err != nil {
		return nil, fmt.Errorf("deriving session key: %w", err)
	}

	// 8. Send WELCOME with our public key and session ID.
	myPublicKey := deriveX25519PublicKey(myPrivateKey)

	welcome := WelcomeMsg{
		Version:   protocolVersion,
		Status:    "ok",
		PublicKey: myPublicKey,
		SessionID: sessionID,
	}
	if err := writeHandshakeMsg(conn, &welcome); err != nil {
		return nil, fmt.Errorf("writing WELCOME: %w", err)
	}

	// 9. Create session.
	// Server uses odd counters for sending (1, 3, 5, ...) and even for receiving (0, 2, 4, ...).
	// This ensures client and server never reuse the same nonce.
	sess := NewSession(conn, key, sessionID)
	sess.sendCounter = 1
	sess.recvCounter = 0

	// 10. Wait for encrypted READY from client.
	msg, err := sess.ReceiveMessage()
	if err != nil {
		sess.Close()
		return nil, fmt.Errorf("reading READY: %w", err)
	}
	if msg.Type != MsgReady {
		sess.Close()
		return nil, fmt.Errorf("expected MsgReady (0x%04x), got 0x%04x", MsgReady, msg.Type)
	}

	// 11. Send encrypted READY back.
	if err := sess.SendMessage(&Message{Type: MsgReady}); err != nil {
		sess.Close()
		return nil, fmt.Errorf("sending READY ack: %w", err)
	}

	return sess, nil
}

// ClientHandshake performs the client-side (receiver) handshake.
// It sends HELLO, reads WELCOME, and returns an established Session.
// cardFingerprint is optional (can be nil) in lenient connection policy.
func ClientHandshake(conn net.Conn, myPrivateKey []byte, cardFingerprint []byte) (*Session, error) {
	// 1. Derive our public key.
	myPublicKey := deriveX25519PublicKey(myPrivateKey)

	// 2. Send HELLO.
	hello := HelloMsg{
		Version:         protocolVersion,
		CardFingerprint: cardFingerprint,
		PublicKey:       myPublicKey,
	}
	if err := writeHandshakeMsg(conn, &hello); err != nil {
		return nil, fmt.Errorf("writing HELLO: %w", err)
	}

	// 3. Read WELCOME.
	var welcome WelcomeMsg
	if err := readHandshakeMsg(conn, &welcome); err != nil {
		return nil, fmt.Errorf("reading WELCOME: %w", err)
	}

	// 4. Check status.
	if welcome.Status != "ok" {
		return nil, fmt.Errorf("server rejected handshake: %s", welcome.Status)
	}

	// 5. Validate version.
	if welcome.Version != protocolVersion {
		return nil, fmt.Errorf("version mismatch: server version %d, client version %d", welcome.Version, protocolVersion)
	}

	// 6. Validate peer public key.
	if len(welcome.PublicKey) != publicKeyLength {
		return nil, fmt.Errorf("invalid server public key length: got %d, want %d", len(welcome.PublicKey), publicKeyLength)
	}

	// 7. Validate session ID.
	if len(welcome.SessionID) != sessionIDLength {
		return nil, fmt.Errorf("invalid session ID length: got %d, want %d", len(welcome.SessionID), sessionIDLength)
	}

	// 8. Compute shared secret.
	sharedSecret, err := crypto.ECDHSharedSecret(myPrivateKey, welcome.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("computing shared secret: %w", err)
	}

	// 9. Derive session key.
	key, err := computeSessionKey(sharedSecret, welcome.SessionID)
	if err != nil {
		return nil, fmt.Errorf("deriving session key: %w", err)
	}

	// 10. Create session.
	sess := NewSession(conn, key, welcome.SessionID)

	// 11. Send encrypted READY.
	if err := sess.SendMessage(&Message{Type: MsgReady}); err != nil {
		sess.Close()
		return nil, fmt.Errorf("sending READY: %w", err)
	}

	// 12. Wait for encrypted READY from server.
	msg, err := sess.ReceiveMessage()
	if err != nil {
		sess.Close()
		return nil, fmt.Errorf("reading READY ack: %w", err)
	}
	if msg.Type != MsgReady {
		sess.Close()
		return nil, fmt.Errorf("expected MsgReady (0x%04x), got 0x%04x", MsgReady, msg.Type)
	}

	return sess, nil
}
