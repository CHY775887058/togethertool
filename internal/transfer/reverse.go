package transfer

import (
	"encoding/json"
	"fmt"

	"github.com/cloudflare/circl/dh/x25519"

	"togethertool/internal/card"
	"togethertool/internal/network"
	"togethertool/internal/session"
)

// ReverseOffer carries the network information and cryptographic keys
// that a peer sends when requesting a reverse connection.
type ReverseOffer struct {
	ListenPort     uint16   `json:"listen_port"`
	LANAddrs       []string `json:"lan_addrs"`
	PublicAddr     string   `json:"public_addr"`
	PublicKey      []byte   `json:"public_key"`      // X25519 ECDH public key (32 bytes)
	TLSFingerprint []byte   `json:"tls_fingerprint"` // 4 bytes
}

// ReverseManager handles reverse-share negotiation over an existing session.
type ReverseManager struct {
	session        *session.Session
	netInfo        *network.NetworkInfo
	ecdhPrivKey    []byte // X25519 private key for handshake
	ecdhPubKey     []byte // X25519 public key derived from private key
	tlsFingerprint [4]byte

	// OnReverseRequest is called when a reverse offer is received from the peer.
	OnReverseRequest func(offer *ReverseOffer)
	// OnReverseResult is called when the reverse connection attempt finishes.
	OnReverseResult func(success bool, sess *session.Session)
}

// NewReverseManager creates a new ReverseManager.
func NewReverseManager(sess *session.Session, netInfo *network.NetworkInfo, ecdhPrivKey []byte, tlsFP [4]byte) *ReverseManager {
	// Derive public key from private key
	var priv [32]byte
	copy(priv[:], ecdhPrivKey)
	pub := deriveX25519PubKey(priv)

	return &ReverseManager{
		session:        sess,
		netInfo:        netInfo,
		ecdhPrivKey:    ecdhPrivKey,
		ecdhPubKey:     pub,
		tlsFingerprint: tlsFP,
	}
}

// RequestReverse sends a MsgReverseOffer with the local network info and keys
// through the existing session, asking the peer to connect back to us.
func (rm *ReverseManager) RequestReverse() error {
	offer := &ReverseOffer{
		ListenPort:     rm.netInfo.ListenPort,
		LANAddrs:       rm.netInfo.LANAddrs,
		PublicAddr:     rm.netInfo.PublicAddr,
		PublicKey:      rm.ecdhPubKey,
		TLSFingerprint: rm.tlsFingerprint[:],
	}

	payload, err := json.Marshal(offer)
	if err != nil {
		return fmt.Errorf("marshaling reverse offer: %w", err)
	}

	if err := rm.session.SendMessage(&session.Message{
		Type:    session.MsgReverseOffer,
		Payload: payload,
	}); err != nil {
		return fmt.Errorf("sending reverse offer: %w", err)
	}

	return nil
}

// HandleReverseOffer parses an incoming MsgReverseOffer and notifies the UI
// via the OnReverseRequest callback.
func (rm *ReverseManager) HandleReverseOffer(msg *session.Message) error {
	var offer ReverseOffer
	if err := json.Unmarshal(msg.Payload, &offer); err != nil {
		return fmt.Errorf("parsing reverse offer: %w", err)
	}

	if rm.OnReverseRequest != nil {
		rm.OnReverseRequest(&offer)
	}

	return nil
}

// AcceptReverse sends MsgReverseAccept, then uses DialParallel to connect back
// to the peer using the addresses from the offer. A new Session is established
// over the reverse connection and returned via the OnReverseResult callback.
func (rm *ReverseManager) AcceptReverse(offer *ReverseOffer) error {
	// Send acceptance to the peer.
	if err := rm.session.SendMessage(&session.Message{
		Type:    session.MsgReverseAccept,
		Payload: nil,
	}); err != nil {
		return fmt.Errorf("sending reverse accept: %w", err)
	}

	// Build a ConnectionCard from the offer for DialParallel.
	peerCard := offerToCard(offer)

	conn, err := network.DialParallel(peerCard, rm.tlsFingerprint)
	if err != nil {
		if rm.OnReverseResult != nil {
			rm.OnReverseResult(false, nil)
		}
		return fmt.Errorf("dialing peer for reverse connection: %w", err)
	}

	// Compute the card fingerprint for the ClientHandshake.
	cardData, err := peerCard.MarshalBinary()
	if err != nil {
		conn.Close()
		if rm.OnReverseResult != nil {
			rm.OnReverseResult(false, nil)
		}
		return fmt.Errorf("marshaling peer card: %w", err)
	}
	_ = cardData // no longer needed for fingerprint

	// Perform client-side handshake to establish a new encrypted session.
	newSess, err := session.ClientHandshake(conn, rm.ecdhPrivKey, nil)
	if err != nil {
		conn.Close()
		if rm.OnReverseResult != nil {
			rm.OnReverseResult(false, nil)
		}
		return fmt.Errorf("handshake on reverse connection: %w", err)
	}

	if rm.OnReverseResult != nil {
		rm.OnReverseResult(true, newSess)
	}

	return nil
}

// RejectReverse sends MsgReverseReject to decline the reverse connection request.
func (rm *ReverseManager) RejectReverse() error {
	if err := rm.session.SendMessage(&session.Message{
		Type:    session.MsgReverseReject,
		Payload: nil,
	}); err != nil {
		return fmt.Errorf("sending reverse reject: %w", err)
	}
	return nil
}

// offerToCard converts a ReverseOffer into a ConnectionCard suitable for DialParallel.
func offerToCard(offer *ReverseOffer) *card.ConnectionCard {
	c := &card.ConnectionCard{
		Version:    card.CardVersion,
		ListenPort: offer.ListenPort,
		LANAddrs:   offer.LANAddrs,
		PublicAddr: offer.PublicAddr,
	}

	if len(offer.TLSFingerprint) >= 4 {
		copy(c.TLSFingerprint[:], offer.TLSFingerprint[:4])
	}
	if len(offer.PublicKey) >= 32 {
		copy(c.PublicKey[:], offer.PublicKey[:32])
	}

	return c
}

// deriveX25519PubKey derives the X25519 public key from a private key.
func deriveX25519PubKey(priv [32]byte) []byte {
	var pub x25519.Key
	var p x25519.Key
	copy(p[:], priv[:])
	x25519.KeyGen(&pub, &p)
	result := make([]byte, 32)
	copy(result, pub[:])
	return result
}
