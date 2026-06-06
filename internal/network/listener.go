package network

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

const (
	alpnProto    = "togethertool"
	maxPortTries = 10
)

// Listener manages TCP and QUIC listeners on the same port.
type Listener struct {
	tcpListener  net.Listener
	quicListener *quic.Listener
	port         uint16

	connCh    chan net.Conn
	closeCh   chan struct{}
	closeOnce sync.Once
	closeErr  error
}

// QuicStreamConn wraps a *quic.Stream to implement net.Conn.
type QuicStreamConn struct {
	*quic.Stream
	local  net.Addr
	remote net.Addr
}

func (c *QuicStreamConn) LocalAddr() net.Addr  { return c.local }
func (c *QuicStreamConn) RemoteAddr() net.Addr { return c.remote }

// IsQUICConn checks if a net.Conn is a QUIC stream connection.
func IsQUICConn(conn net.Conn) bool {
	_, ok := conn.(*QuicStreamConn)
	return ok
}

// NewListener creates a combined TCP+QUIC listener.
// If tlsCert and tlsKey are empty, a self-signed certificate is generated.
func NewListener(port uint16, tlsCert []byte, tlsKey []byte) (*Listener, error) {
	l := &Listener{
		connCh:  make(chan net.Conn, 16),
		closeCh: make(chan struct{}),
	}

	// Prepare TLS configuration.
	tlsConfig, err := buildTLSConfig(tlsCert, tlsKey)
	if err != nil {
		return nil, fmt.Errorf("building TLS config: %w", err)
	}

	// Try binding the port, with fallback to port+1 .. port+10.
	var tcpListener net.Listener
	var quicListener *quic.Listener
	var boundPort uint16

	for offset := 0; offset <= maxPortTries; offset++ {
		tryPort := int(port) + offset
		addr := fmt.Sprintf(":%d", tryPort)

		// Try TCP.
		tcpLn, tcpErr := net.Listen("tcp", addr)
		if tcpErr != nil {
			continue
		}

		// Try QUIC on the same port (UDP).
		udpAddr, _ := net.ResolveUDPAddr("udp", addr)
		udpConn, udpErr := net.ListenUDP("udp", udpAddr)
		if udpErr != nil {
			tcpLn.Close()
			continue
		}

		quicLn, quicErr := quic.Listen(udpConn, tlsConfig, &quic.Config{
			KeepAlivePeriod: 30 * time.Second,
			MaxIdleTimeout:  60 * time.Second,
		})
		if quicErr != nil {
			tcpLn.Close()
			udpConn.Close()
			continue
		}

		// Both succeeded.
		tcpListener = tcpLn
		quicListener = quicLn
		boundPort = uint16(tryPort)
		break
	}

	if tcpListener == nil || quicListener == nil {
		return nil, fmt.Errorf("failed to bind port %d-%d", port, port+maxPortTries)
	}

	l.tcpListener = tcpListener
	l.quicListener = quicListener
	l.port = boundPort

	// Start accepting connections.
	go l.acceptTCP()
	go l.acceptQUIC()

	return l, nil
}

// Accept waits for and returns the next connection (TCP or QUIC).
func (l *Listener) Accept() (net.Conn, error) {
	select {
	case conn, ok := <-l.connCh:
		if !ok {
			return nil, l.closeErr
		}
		return conn, nil
	case <-l.closeCh:
		return nil, l.closeErr
	}
}

// Close shuts down both TCP and QUIC listeners.
func (l *Listener) Close() error {
	l.closeOnce.Do(func() {
		close(l.closeCh)
		l.closeErr = errors.New("listener closed")

		if l.tcpListener != nil {
			l.tcpListener.Close()
		}
		if l.quicListener != nil {
			l.quicListener.Close()
		}
	})
	return nil
}

// Port returns the actual bound port.
func (l *Listener) Port() uint16 {
	return l.port
}

// acceptTCP accepts TCP connections and sends them to the channel.
func (l *Listener) acceptTCP() {
	for {
		conn, err := l.tcpListener.Accept()
		if err != nil {
			return
		}
		select {
		case l.connCh <- conn:
		case <-l.closeCh:
			conn.Close()
			return
		}
	}
}

// acceptQUIC accepts QUIC connections, opens the first stream, and sends a wrapped conn to the channel.
func (l *Listener) acceptQUIC() {
	for {
		qconn, err := l.quicListener.Accept(context.Background())
		if err != nil {
			return
		}

		// Accept the first stream on this QUIC connection.
		stream, err := qconn.AcceptStream(context.Background())
		if err != nil {
			qconn.CloseWithError(0, "")
			continue
		}

		conn := &QuicStreamConn{
			Stream: stream,
			local:  qconn.LocalAddr(),
			remote: qconn.RemoteAddr(),
		}

		select {
		case l.connCh <- conn:
		case <-l.closeCh:
			conn.Close()
			return
		}
	}
}

// buildTLSConfig creates a TLS configuration from the given cert/key bytes,
// or generates a self-signed certificate if they are empty.
func buildTLSConfig(tlsCert, tlsKey []byte) (*tls.Config, error) {
	var cert tls.Certificate

	if len(tlsCert) > 0 && len(tlsKey) > 0 {
		var err error
		cert, err = tls.X509KeyPair(tlsCert, tlsKey)
		if err != nil {
			return nil, fmt.Errorf("loading TLS key pair: %w", err)
		}
	} else {
		var err error
		cert, err = generateSelfSignedCert()
		if err != nil {
			return nil, fmt.Errorf("generating self-signed cert: %w", err)
		}
	}

	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{alpnProto},
		MinVersion:   tls.VersionTLS12,
	}, nil
}

// generateSelfSignedCert creates a self-signed TLS certificate.
func generateSelfSignedCert() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generating ECDSA key: %w", err)
	}

	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generating serial number: %w", err)
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}

	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("creating certificate: %w", err)
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("marshaling ECDSA key: %w", err)
	}

	var certPEM, keyPEM bytes.Buffer
	if err := pem.Encode(&certPEM, &pem.Block{Type: "CERTIFICATE", Bytes: certDER}); err != nil {
		return tls.Certificate{}, fmt.Errorf("encoding cert PEM: %w", err)
	}
	if err := pem.Encode(&keyPEM, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}); err != nil {
		return tls.Certificate{}, fmt.Errorf("encoding key PEM: %w", err)
	}

	return tls.X509KeyPair(certPEM.Bytes(), keyPEM.Bytes())
}
