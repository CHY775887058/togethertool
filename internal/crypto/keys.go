package crypto

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/cloudflare/circl/dh/x25519"
	"github.com/cloudflare/circl/sign/ed25519"
)

// KeyPair holds a raw private/public key pair.
type KeyPair struct {
	PrivateKey []byte
	PublicKey  []byte
}

// LongTermKeys holds all long-term cryptographic key pairs for a node.
type LongTermKeys struct {
	ECDH   KeyPair // X25519 for key agreement
	Ed25519 KeyPair // Ed25519 for signatures
	TLS    KeyPair // ECDSA P-256 for TLS
	TLSCert []byte // PEM-encoded self-signed TLS certificate
}

// GenerateOrLoadKeys generates new long-term keys or loads existing ones from dataDir.
// On Windows, dataDir should typically be %APPDATA%/TogetherTool/keys/.
func GenerateOrLoadKeys(dataDir string) (*LongTermKeys, error) {
	keysDir := filepath.Join(dataDir, "keys")
	ecdhPrivPath := filepath.Join(keysDir, "ecdh_priv.key")
	ecdhPubPath := filepath.Join(keysDir, "ecdh_pub.key")
	edPrivPath := filepath.Join(keysDir, "ed25519_priv.key")
	edPubPath := filepath.Join(keysDir, "ed25519_pub.key")
	tlsPrivPath := filepath.Join(keysDir, "tls_priv.key")
	tlsPubPath := filepath.Join(keysDir, "tls_pub.key")
	tlsCertPath := filepath.Join(keysDir, "tls_cert.pem")

	// If all key files exist, load them.
	if fileExists(ecdhPrivPath) && fileExists(ecdhPubPath) &&
		fileExists(edPrivPath) && fileExists(edPubPath) &&
		fileExists(tlsPrivPath) && fileExists(tlsPubPath) &&
		fileExists(tlsCertPath) {

		ecdhPriv, err := os.ReadFile(ecdhPrivPath)
		if err != nil {
			return nil, fmt.Errorf("reading ECDH private key: %w", err)
		}
		ecdhPub, err := os.ReadFile(ecdhPubPath)
		if err != nil {
			return nil, fmt.Errorf("reading ECDH public key: %w", err)
		}
		edPriv, err := os.ReadFile(edPrivPath)
		if err != nil {
			return nil, fmt.Errorf("reading Ed25519 private key: %w", err)
		}
		edPub, err := os.ReadFile(edPubPath)
		if err != nil {
			return nil, fmt.Errorf("reading Ed25519 public key: %w", err)
		}
		tlsPriv, err := os.ReadFile(tlsPrivPath)
		if err != nil {
			return nil, fmt.Errorf("reading TLS private key: %w", err)
		}
		// 兼容旧版 DER 格式：如果不是 PEM 格式，转换为 PEM
		if !bytes.HasPrefix(tlsPriv, []byte("-----BEGIN")) {
			block := &pem.Block{Type: "EC PRIVATE KEY", Bytes: tlsPriv}
			tlsPriv = pem.EncodeToMemory(block)
		}
		tlsPub, err := os.ReadFile(tlsPubPath)
		if err != nil {
			return nil, fmt.Errorf("reading TLS public key: %w", err)
		}
		tlsCert, err := os.ReadFile(tlsCertPath)
		if err != nil {
			return nil, fmt.Errorf("reading TLS certificate: %w", err)
		}

		return &LongTermKeys{
			ECDH: KeyPair{
				PrivateKey: ecdhPriv,
				PublicKey:  ecdhPub,
			},
			Ed25519: KeyPair{
				PrivateKey: edPriv,
				PublicKey:  edPub,
			},
			TLS: KeyPair{
				PrivateKey: tlsPriv,
				PublicKey:  tlsPub,
			},
			TLSCert: tlsCert,
		}, nil
	}

	// Generate new keys.
	if err := os.MkdirAll(keysDir, 0700); err != nil {
		return nil, fmt.Errorf("creating keys directory: %w", err)
	}

	// Generate X25519 key pair.
	var ecdhPriv x25519.Key
	var ecdhPub x25519.Key
	if _, err := rand.Read(ecdhPriv[:]); err != nil {
		return nil, fmt.Errorf("generating ECDH private key: %w", err)
	}
	x25519.KeyGen(&ecdhPub, &ecdhPriv)

	// Generate Ed25519 key pair.
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generating Ed25519 key pair: %w", err)
	}

	// Generate ECDSA P-256 key pair and self-signed certificate.
	tlsPrivKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generating ECDSA P-256 key: %w", err)
	}
	tlsPubBytes, err := x509.MarshalPKIXPublicKey(&tlsPrivKey.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("marshaling TLS public key: %w", err)
	}
	tlsPrivDER, err := x509.MarshalECPrivateKey(tlsPrivKey)
	if err != nil {
		return nil, fmt.Errorf("marshaling TLS private key: %w", err)
	}
	tlsPrivPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "EC PRIVATE KEY",
		Bytes: tlsPrivDER,
	})

	certPEM, err := generateSelfSignedCert(tlsPrivKey)
	if err != nil {
		return nil, fmt.Errorf("generating self-signed certificate: %w", err)
	}

	keys := &LongTermKeys{
		ECDH: KeyPair{
			PrivateKey: ecdhPriv[:],
			PublicKey:  ecdhPub[:],
		},
		Ed25519: KeyPair{
			PrivateKey: edPriv[:],
			PublicKey:  edPub[:],
		},
		TLS: KeyPair{
			PrivateKey: tlsPrivPEM,
			PublicKey:  tlsPubBytes,
		},
		TLSCert: certPEM,
	}

	// Persist keys to disk.
	if err := os.WriteFile(ecdhPrivPath, keys.ECDH.PrivateKey, 0600); err != nil {
		return nil, fmt.Errorf("writing ECDH private key: %w", err)
	}
	if err := os.WriteFile(ecdhPubPath, keys.ECDH.PublicKey, 0644); err != nil {
		return nil, fmt.Errorf("writing ECDH public key: %w", err)
	}
	if err := os.WriteFile(edPrivPath, keys.Ed25519.PrivateKey, 0600); err != nil {
		return nil, fmt.Errorf("writing Ed25519 private key: %w", err)
	}
	if err := os.WriteFile(edPubPath, keys.Ed25519.PublicKey, 0644); err != nil {
		return nil, fmt.Errorf("writing Ed25519 public key: %w", err)
	}
	if err := os.WriteFile(tlsPrivPath, keys.TLS.PrivateKey, 0600); err != nil {
		return nil, fmt.Errorf("writing TLS private key: %w", err)
	}
	if err := os.WriteFile(tlsPubPath, keys.TLS.PublicKey, 0644); err != nil {
		return nil, fmt.Errorf("writing TLS public key: %w", err)
	}
	if err := os.WriteFile(tlsCertPath, keys.TLSCert, 0644); err != nil {
		return nil, fmt.Errorf("writing TLS certificate: %w", err)
	}

	return keys, nil
}

// TLSFingerprint returns the first 4 bytes of SHA-256 of the TLS certificate's public key.
func (k *LongTermKeys) TLSFingerprint() [4]byte {
	h := sha256.Sum256(k.TLS.PublicKey)
	var fp [4]byte
	copy(fp[:], h[:4])
	return fp
}

// generateSelfSignedCert creates a self-signed X.509 certificate using the given ECDSA P-256 key.
// The certificate is valid for 10 years and returned as PEM-encoded bytes.
func generateSelfSignedCert(privKey *ecdsa.PrivateKey) ([]byte, error) {
	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, fmt.Errorf("generating serial number: %w", err)
	}

	template := &x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"TogetherTool"},
			CommonName:   "TogetherTool",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &privKey.PublicKey, privKey)
	if err != nil {
		return nil, fmt.Errorf("creating certificate: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certDER,
	})

	return certPEM, nil
}

// fileExists reports whether the named file exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
