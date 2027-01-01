// Package mobiletls holds the self-signed certificate that encrypts the
// connection between the daemon and the Android companion app.
//
// There is no certificate authority on a home network, so the phone doesn't
// check a chain or a host name. `vibe-rpc mobile pair` puts the certificate's
// SHA-256 fingerprint in the pairing link, and the app talks only to the
// server that proves it holds that certificate's key.
package mobiletls

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// ErrInvalid means the identity file exists but doesn't hold a usable
// certificate and key.
var ErrInvalid = errors.New("the mobile certificate file is damaged")

// Identity is the listener's certificate and private key.
type Identity struct {
	Certificate tls.Certificate
	// Fingerprint is the lowercase hex SHA-256 of the DER certificate: what
	// the phone pins.
	Fingerprint string
}

// Path is the PEM file with the private key and the certificate. One file, so
// the two can never be from different pairs.
func Path() string { return filepath.Join(paths.DataDir(), "mobile-tls.pem") }

// Load reads the identity. The error is fs.ErrNotExist when none was made yet
// and ErrInvalid when the file can't be used.
func Load() (Identity, error) {
	path := Path()
	b, err := os.ReadFile(path)
	if err != nil {
		return Identity{}, err
	}
	// Nothing but vibe-rpc writes this file, and it writes it 0600. Tighten a
	// copy that lost its mode, say when it was restored from a backup.
	if fi, err := os.Stat(path); err == nil && runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(path, 0o600); err != nil {
			return Identity{}, err
		}
	}
	return parse(b)
}

// Create makes a new identity and replaces the one on disk, which unpairs
// every phone that pinned the old one.
func Create() (Identity, error) {
	b, err := generate()
	if err != nil {
		return Identity{}, err
	}
	id, err := parse(b)
	if err != nil {
		return Identity{}, err
	}
	if err := paths.EnsurePrivateDir(filepath.Dir(Path())); err != nil {
		return Identity{}, err
	}
	if err := paths.WriteFileAtomic(Path(), b, 0o600); err != nil {
		return Identity{}, err
	}
	return id, nil
}

// NeedsNew reports whether Load's error is one that Create fixes: there is no
// identity, or it is damaged. A file this user can't read, say, is not.
func NeedsNew(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrInvalid)
}

// ServerConfig is the listener's TLS configuration. TLS 1.2 stays allowed
// because Android 8 and 9, which the app supports, have no TLS 1.3; Go only
// offers forward-secret AEAD suites for it with an ECDSA key.
func (id Identity) ServerConfig() *tls.Config {
	return &tls.Config{
		Certificates: []tls.Certificate{id.Certificate},
		MinVersion:   tls.VersionTLS12,
	}
}

func parse(b []byte) (Identity, error) {
	cert, err := tls.X509KeyPair(b, b)
	if err != nil {
		return Identity{}, fmt.Errorf("%w (%s): %v", ErrInvalid, Path(), err)
	}
	return Identity{Certificate: cert, Fingerprint: FingerprintOf(cert.Leaf)}, nil
}

// FingerprintOf is the lowercase hex SHA-256 of a certificate's DER form.
func FingerprintOf(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

func generate() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		// The certificate crosses the network in the clear with TLS 1.2, so
		// it doesn't name the computer.
		Subject:   pkix.Name{CommonName: "vibe-rpc mobile"},
		NotBefore: time.Now().Add(-24 * time.Hour),
		// RFC 5280's "no expiration date". The pin is what's trusted, and an
		// expiry would only break pairings on some future day.
		NotAfter:              time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := pem.Encode(&out, &pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}); err != nil {
		return nil, err
	}
	if err := pem.Encode(&out, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
