package mobiletls

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func setup(t *testing.T) {
	t.Helper()
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(t.TempDir(), "data"))
}

func TestIdentityStaysTheSame(t *testing.T) {
	setup(t)
	if _, err := Load(); !errors.Is(err, fs.ErrNotExist) || !NeedsNew(err) {
		t.Fatalf("Load before Create = %v, want fs.ErrNotExist", err)
	}
	first, err := Create()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if again.Fingerprint != first.Fingerprint {
		t.Error("the fingerprint changed, which would unpair every phone")
	}
	fresh, err := Create()
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Fingerprint == first.Fingerprint {
		t.Error("Create kept the old certificate")
	}
}

func TestIdentityFileIsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix modes")
	}
	setup(t)
	if _, err := Create(); err != nil {
		t.Fatal(err)
	}
	mode := func(p string) os.FileMode {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Mode().Perm()
	}
	if m := mode(Path()); m != 0o600 {
		t.Errorf("key file mode = %o, want 600", m)
	}
	if m := mode(filepath.Dir(Path())); m != 0o700 {
		t.Errorf("key dir mode = %o, want 700", m)
	}
	// A key left readable by others is tightened when it's next read.
	if err := os.Chmod(Path(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	if m := mode(Path()); m != 0o600 {
		t.Errorf("key file mode after Load = %o, want 600", m)
	}
}

func TestDamagedIdentityNeedsNew(t *testing.T) {
	setup(t)
	if _, err := Create(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(), []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); !errors.Is(err, ErrInvalid) || !NeedsNew(err) {
		t.Fatalf("Load = %v, want ErrInvalid", err)
	}
	if NeedsNew(fs.ErrPermission) {
		t.Error("a file we can't read isn't ours to replace")
	}
}

// The fingerprint in the pairing link has to be the one a client computes
// from the certificate the server presents, with TLS 1.2 (Android 8 and 9)
// as with 1.3, and nothing older is accepted.
func TestServedCertificateMatchesFingerprint(t *testing.T) {
	setup(t)
	id, err := Create()
	if err != nil {
		t.Fatal(err)
	}
	handshake := func(version uint16) (tls.ConnectionState, error) {
		c, s := net.Pipe()
		defer c.Close()
		defer s.Close()
		go func() { _ = tls.Server(s, id.ServerConfig()).Handshake() }()
		client := tls.Client(c, &tls.Config{
			MinVersion:         version,
			MaxVersion:         version,
			InsecureSkipVerify: true, //nolint:gosec // the test checks the certificate itself
		})
		err := client.Handshake()
		return client.ConnectionState(), err
	}
	for _, v := range []uint16{tls.VersionTLS12, tls.VersionTLS13} {
		st, err := handshake(v)
		if err != nil {
			t.Fatalf("%s: %v", tls.VersionName(v), err)
		}
		sum := sha256.Sum256(st.PeerCertificates[0].Raw)
		if got := hex.EncodeToString(sum[:]); got != id.Fingerprint {
			t.Errorf("%s: served %s, pairing link says %s", tls.VersionName(v), got, id.Fingerprint)
		}
	}
	if _, err := handshake(tls.VersionTLS11); err == nil {
		t.Error("TLS 1.1 was accepted")
	}
}

func TestCertificateDoesNotNameTheComputer(t *testing.T) {
	setup(t)
	id, err := Create()
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(id.Certificate.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if cert.Subject.CommonName != "vibe-rpc mobile" || len(cert.DNSNames) != 0 || len(cert.IPAddresses) != 0 {
		t.Errorf("certificate identifies the computer: %v %v %v", cert.Subject, cert.DNSNames, cert.IPAddresses)
	}
}
