package daemon

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/mobiletls"
)

// mobileRunner is a Runner with just enough to serve phones, on a free port.
// hits counts requests that got as far as the handler.
func mobileRunner(t *testing.T) (r *Runner, port int, hits *atomic.Int32) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("VIBE_RPC_CONFIG", filepath.Join(dir, "config.json"))
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(dir, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(dir, "data"))

	hits = &atomic.Int32{}
	old := MobileHandlerFn
	MobileHandlerFn = func(token string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			hits.Add(1)
			if req.URL.Path == "/stream" {
				w.(http.Flusher).Flush()
				<-req.Context().Done()
				return
			}
			w.Header().Set("X-Proto", req.Proto)
			_, _ = io.WriteString(w, token)
		})
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port = ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	r = &Runner{log: &logger{path: filepath.Join(dir, "daemon.log")}}
	r.cfg.Mobile = config.MobileConfig{Enabled: true, Port: port, Token: "tok"}
	t.Cleanup(func() {
		r.stopMobileServer()
		MobileHandlerFn = old
	})
	return r, port, hits
}

// pinned returns an HTTPS client that accepts one certificate, like the app.
func pinned(t *testing.T, fingerprint string) *http.Client {
	t.Helper()
	tr := &http.Transport{TLSClientConfig: &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true, //nolint:gosec // VerifyConnection checks the pin instead
		VerifyConnection: func(cs tls.ConnectionState) error {
			if got := mobiletls.FingerprintOf(cs.PeerCertificates[0]); got != fingerprint {
				return x509.CertificateInvalidError{Cert: cs.PeerCertificates[0], Detail: "wrong fingerprint " + got}
			}
			return nil
		},
	}}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr, Timeout: 5 * time.Second}
}

func TestMobileServerNeedsACertificate(t *testing.T) {
	r, port, _ := mobileRunner(t)
	r.ensureMobileServer()
	r.ensureMobileServer()
	if c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), time.Second); err == nil {
		_ = c.Close()
		t.Fatal("the daemon listens for phones without a certificate")
	}
	b, _ := os.ReadFile(r.log.path)
	if n := strings.Count(string(b), "vibe-rpc mobile pair"); n != 1 {
		t.Errorf("logged the reason %d times, want once:\n%s", n, b)
	}

	// `vibe-rpc mobile pair` makes one, and the next poll starts serving.
	id, err := mobiletls.Create()
	if err != nil {
		t.Fatal(err)
	}
	r.ensureMobileServer()
	resp, err := pinned(t, id.Fingerprint).Get("https://127.0.0.1:" + strconv.Itoa(port) + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if b, _ := io.ReadAll(resp.Body); string(b) != "tok" || resp.Header.Get("X-Proto") != "HTTP/1.1" {
		t.Errorf("body = %q over %s", b, resp.Header.Get("X-Proto"))
	}
}

func TestMobileServerRefusesPlainHTTP(t *testing.T) {
	r, port, hits := mobileRunner(t)
	if _, err := mobiletls.Create(); err != nil {
		t.Fatal(err)
	}
	r.ensureMobileServer()
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/")
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("plain HTTP got %s", resp.Status)
		}
	}
	if hits.Load() != 0 {
		t.Error("a plain HTTP request reached the handler")
	}
}

// Rotating replaces the certificate and token. The daemon has to pick both up,
// and hang up on a phone that still streams with the old ones.
func TestMobileServerRotates(t *testing.T) {
	r, port, _ := mobileRunner(t)
	base := "https://127.0.0.1:" + strconv.Itoa(port)
	old, err := mobiletls.Create()
	if err != nil {
		t.Fatal(err)
	}
	r.ensureMobileServer()
	stream, err := pinned(t, old.Fingerprint).Get(base + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()

	id, err := mobiletls.Create()
	if err != nil {
		t.Fatal(err)
	}
	r.cfg.Mobile.Token = "new"
	r.ensureMobileServer()

	ended := make(chan struct{})
	go func() {
		_, _ = bufio.NewReader(stream.Body).ReadString('\n')
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Error("the old phone's stream is still open")
	}
	if resp, err := pinned(t, old.Fingerprint).Get(base + "/"); err == nil {
		_ = resp.Body.Close()
		t.Error("the old pin was accepted")
	}
	resp, err := pinned(t, id.Fingerprint).Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if b, _ := io.ReadAll(resp.Body); string(b) != "new" {
		t.Errorf("body = %q", b)
	}
}
