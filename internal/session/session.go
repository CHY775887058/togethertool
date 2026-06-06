package session

import (
	"fmt"
	"net"
	"sync"
	"time"
)

const (
	counterOverflowLimit uint64 = 1 << 62 // Close session before counter overflow
)

// Session manages an encrypted channel over a connection.
type Session struct {
	conn        net.Conn
	key         []byte // AES-256-GCM key (32 bytes)
	sessionID   []byte // 16 bytes
	sendCounter uint64 // starts at 0, increments by 2
	recvCounter uint64 // starts at 1, increments by 2
	sendMu      sync.Mutex
	recvMu      sync.Mutex
	onClose     func()

	closed      bool
	closeMu     sync.Mutex
	closeOnce   sync.Once
	done        chan struct{}
	recvActivity chan struct{} // signaled when a message is received
}

// NewSession creates a new Session with the given connection, key, and session ID.
func NewSession(conn net.Conn, key []byte, sessionID []byte) *Session {
	return &Session{
		conn:         conn,
		key:          key,
		sessionID:    sessionID,
		sendCounter:  0,
		recvCounter:  1,
		done:         make(chan struct{}),
		recvActivity: make(chan struct{}, 1),
	}
}

// SendMessage sends an encrypted message. It is thread-safe and auto-increments the send counter.
func (s *Session) SendMessage(msg *Message) error {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()

	if s.isClosed() {
		return fmt.Errorf("session closed")
	}

	// Counter overflow protection.
	if s.sendCounter >= counterOverflowLimit {
		s.Close()
		return fmt.Errorf("send counter overflow, session closed")
	}

	err := WriteMessage(s.conn, msg, s.key, s.sessionID, &s.sendCounter)
	if err != nil {
		s.Close()
		return fmt.Errorf("sending message: %w", err)
	}

	return nil
}

// ReceiveMessage reads and decrypts a message. It is thread-safe and auto-increments the recv counter.
func (s *Session) ReceiveMessage() (*Message, error) {
	s.recvMu.Lock()
	defer s.recvMu.Unlock()

	if s.isClosed() {
		return nil, fmt.Errorf("session closed")
	}

	// Counter overflow protection.
	if s.recvCounter >= counterOverflowLimit {
		s.Close()
		return nil, fmt.Errorf("recv counter overflow, session closed")
	}

	msg, err := ReadMessage(s.conn, s.key, s.sessionID, &s.recvCounter)
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("receiving message: %w", err)
	}

	// Signal receive activity for heartbeat monitoring (non-blocking).
	select {
	case s.recvActivity <- struct{}{}:
	default:
	}

	// Auto-respond to heartbeat messages.
	if msg.Type == MsgHeartbeat {
		// Send heartbeat ack without holding recvMu (we're about to return).
		go func() {
			_ = s.SendMessage(&Message{Type: MsgHeartbeatAck})
		}()
	}

	return msg, nil
}

// Close closes the session and the underlying connection.
func (s *Session) Close() error {
	var err error
	s.closeOnce.Do(func() {
		s.closeMu.Lock()
		s.closed = true
		s.closeMu.Unlock()

		close(s.done)
		err = s.conn.Close()

		if s.onClose != nil {
			s.onClose()
		}
	})
	return err
}

// RemoteAddr returns the remote network address.
func (s *Session) RemoteAddr() net.Addr {
	return s.conn.RemoteAddr()
}

// Conn returns the underlying network connection.
func (s *Session) Conn() net.Conn {
	return s.conn
}

// SetOnClose sets a callback that is called when the session is closed.
func (s *Session) SetOnClose(fn func()) {
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	s.onClose = fn
}

// StartHeartbeat starts a goroutine that sends MsgHeartbeat every 15 seconds.
// If no message is received for 30 seconds, the session is closed.
func (s *Session) StartHeartbeat() {
	go func() {
		heartbeatTicker := time.NewTicker(15 * time.Second)
		defer heartbeatTicker.Stop()

		timeout := time.NewTimer(30 * time.Second)
		defer timeout.Stop()

		for {
			select {
			case <-heartbeatTicker.C:
				if err := s.SendMessage(&Message{Type: MsgHeartbeat}); err != nil {
					return
				}

			case <-s.recvActivity:
				// Reset the timeout timer on receive activity.
				if !timeout.Stop() {
					select {
					case <-timeout.C:
					default:
					}
				}
				timeout.Reset(30 * time.Second)

			case <-timeout.C:
				// No message received for 30 seconds, close the session.
				s.Close()
				return

			case <-s.done:
				return
			}
		}
	}()
}

// isClosed returns whether the session has been closed.
func (s *Session) isClosed() bool {
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	return s.closed
}
