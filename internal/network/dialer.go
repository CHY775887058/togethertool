package network

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/quic-go/quic-go"

	"togethertool/internal/card"
)

const dialTimeout = 3 * time.Second

// dialResult represents the outcome of a single dial attempt.
type dialResult struct {
	conn  net.Conn
	addr  string
	proto uint8 // card.ProtoTCP or card.ProtoQUIC
	scope int   // 0=LAN, 1=public (lower is higher priority)
	err   error
}

// dialTarget describes a single connection attempt target.
type dialTarget struct {
	network string // "tcp" or "quic"
	addr    string
	proto   uint8
	scope   int // 0=LAN, 1=public
}

// DialParallel attempts to connect to the peer described in the ConnectionCard.
// It tries all available addresses in parallel and returns the first successful connection.
// Priority: TCP(LAN) > QUIC(LAN) > TCP(public) > QUIC(public).
// Since the simplified card no longer carries NATType/UPnPPort/Protocols,
// we always try both TCP and QUIC on all addresses.
func DialParallel(c *card.ConnectionCard, tlsFingerprint [4]byte) (net.Conn, error) {
	var targets []dialTarget

	// Build LAN targets: try both TCP and QUIC.
	// Sort IPv4 addresses first for better compatibility.
	ipv4Addrs := make([]string, 0)
	ipv6Addrs := make([]string, 0)
	for _, ip := range c.LANAddrs {
		parsed := net.ParseIP(ip)
		if parsed != nil && parsed.To4() != nil {
			ipv4Addrs = append(ipv4Addrs, ip)
		} else {
			ipv6Addrs = append(ipv6Addrs, ip)
		}
	}
	// IPv4 first, then IPv6
	sortedLANAddrs := append(ipv4Addrs, ipv6Addrs...)

	for _, ip := range sortedLANAddrs {
		addr := net.JoinHostPort(ip, fmt.Sprintf("%d", c.ListenPort))
		targets = append(targets, dialTarget{network: "tcp", addr: addr, proto: card.ProtoTCP, scope: 0})
		targets = append(targets, dialTarget{network: "quic", addr: addr, proto: card.ProtoQUIC, scope: 0})
	}

	// Build public targets: try both TCP and QUIC on ListenPort.
	// IPv4 public address first.
	if c.PublicAddr != "" {
		pubAddr := c.PublicAddr
		if _, _, err := net.SplitHostPort(pubAddr); err != nil {
			pubAddr = net.JoinHostPort(pubAddr, fmt.Sprintf("%d", c.ListenPort))
		}
		targets = append(targets, dialTarget{network: "tcp", addr: pubAddr, proto: card.ProtoTCP, scope: 1})
		targets = append(targets, dialTarget{network: "quic", addr: pubAddr, proto: card.ProtoQUIC, scope: 1})
	}

	if len(targets) == 0 {
		return nil, errors.New("no dial targets from connection card")
	}

	// Launch all dials in parallel.
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout+1*time.Second)
	defer cancel()

	resultCh := make(chan dialResult, len(targets))
	var wg sync.WaitGroup

	for _, t := range targets {
		wg.Add(1)
		go func(target dialTarget) {
			defer wg.Done()
			dialOne(ctx, target, tlsFingerprint, resultCh)
		}(t)
	}

	// Close the result channel when all dials complete.
	go func() {
		wg.Wait()
		close(resultCh)
	}()

	// Collect results, preferring higher priority (lower scope + proto order).
	var successConns []dialResult
	var lastErr error

	for r := range resultCh {
		if r.err != nil {
			lastErr = r.err
			continue
		}
		successConns = append(successConns, r)
		// Return immediately on first LAN TCP success (highest priority).
		if r.proto == card.ProtoTCP && r.scope == 0 {
			closeExtras(successConns, r.conn)
			return r.conn, nil
		}
	}

	// Pick the best connection by priority.
	if len(successConns) > 0 {
		best := successConns[0]
		for _, c := range successConns[1:] {
			if c.scope < best.scope || (c.scope == best.scope && c.proto < best.proto) {
				best = c
			}
		}
		closeExtras(successConns, best.conn)
		return best.conn, nil
	}

	return nil, fmt.Errorf("all dial attempts failed: %w", lastErr)
}

// dialOne performs a single dial attempt and sends the result to resultCh.
func dialOne(ctx context.Context, target dialTarget, tlsFingerprint [4]byte, resultCh chan<- dialResult) {
	switch target.network {
	case "tcp":
		dialTCP(ctx, target, resultCh)
	case "quic":
		dialQUIC(ctx, target, tlsFingerprint, resultCh)
	default:
		resultCh <- dialResult{addr: target.addr, proto: target.proto, scope: target.scope, err: fmt.Errorf("unknown network: %s", target.network)}
	}
}

// dialTCP dials a TCP connection.
func dialTCP(ctx context.Context, target dialTarget, resultCh chan<- dialResult) {
	d := net.Dialer{Timeout: dialTimeout}
	conn, err := d.DialContext(ctx, "tcp", target.addr)
	if err != nil {
		resultCh <- dialResult{addr: target.addr, proto: target.proto, scope: target.scope, err: err}
		return
	}
	resultCh <- dialResult{conn: conn, addr: target.addr, proto: target.proto, scope: target.scope}
}

// dialQUIC dials a QUIC connection and opens a stream.
func dialQUIC(ctx context.Context, target dialTarget, tlsFingerprint [4]byte, resultCh chan<- dialResult) {
	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{alpnProto},
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("no peer certificates")
			}
			fingerprint := sha256.Sum256(cs.PeerCertificates[0].Raw)
			var actual [4]byte
			copy(actual[:], fingerprint[:4])
			if actual != tlsFingerprint {
				return fmt.Errorf("TLS fingerprint mismatch: got %x, want %x", actual, tlsFingerprint)
			}
			return nil
		},
	}

	quicConfig := &quic.Config{
		KeepAlivePeriod: 30 * time.Second,
		MaxIdleTimeout:  60 * time.Second,
	}

	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()

	qconn, err := quic.DialAddr(dialCtx, target.addr, tlsConfig, quicConfig)
	if err != nil {
		resultCh <- dialResult{addr: target.addr, proto: target.proto, scope: target.scope, err: err}
		return
	}

	stream, err := qconn.OpenStreamSync(dialCtx)
	if err != nil {
		qconn.CloseWithError(0, "")
		resultCh <- dialResult{addr: target.addr, proto: target.proto, scope: target.scope, err: err}
		return
	}

	conn := &QuicStreamConn{
		Stream: stream,
		local:  qconn.LocalAddr(),
		remote: qconn.RemoteAddr(),
	}

	resultCh <- dialResult{conn: conn, addr: target.addr, proto: target.proto, scope: target.scope}
}

// closeExtras closes all connections except the one to keep.
func closeExtras(results []dialResult, keep net.Conn) {
	for _, r := range results {
		if r.conn != nil && r.conn != keep {
			r.conn.Close()
		}
	}
}
