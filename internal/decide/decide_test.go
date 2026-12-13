//go:build darwin || linux

package decide

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stateDir points the state dir at a short temp dir: t.TempDir() on macOS is
// too long for a Unix socket path.
func stateDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("/tmp", "vd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	t.Setenv("VIBE_RPC_STATE_DIR", d)
	return d
}

func listen(t *testing.T) *Pending {
	t.Helper()
	p, err := Listen()
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(p.Close)
	return p
}

type result struct {
	d   Decision
	err error
}

func wait(p *Pending, timeout time.Duration) chan result {
	ch := make(chan result, 1)
	go func() {
		d, err := p.Wait(timeout)
		ch <- result{d, err}
	}()
	return ch
}

func TestRoundTrip(t *testing.T) {
	stateDir(t)
	for _, want := range []Decision{Allow, Deny} {
		p := listen(t)
		if !ValidID(p.ID) {
			t.Fatalf("bad id %q", p.ID)
		}
		ch := wait(p, 5*time.Second)
		if err := Send(p.ID, want); err != nil {
			t.Fatalf("Send: %v", err)
		}
		r := <-ch
		if r.err != nil || r.d != want {
			t.Fatalf("Wait = %q, %v; want %q", r.d, r.err, want)
		}
	}
}

func TestSocketIsPrivate(t *testing.T) {
	stateDir(t)
	p := listen(t)
	fi, err := os.Stat(SocketPath(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("socket mode %v, want no group/other access", fi.Mode().Perm())
	}
	di, err := os.Stat(Dir())
	if err != nil {
		t.Fatal(err)
	}
	if di.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v, want 0700", di.Mode().Perm())
	}
}

func TestTimeoutIsNoDecision(t *testing.T) {
	stateDir(t)
	p := listen(t)
	start := time.Now()
	d, err := p.Wait(150 * time.Millisecond)
	if !errors.Is(err, ErrNoDecision) || d != "" {
		t.Fatalf("Wait = %q, %v; want no decision", d, err)
	}
	if time.Since(start) > 2*time.Second {
		t.Error("Wait overran its timeout")
	}
}

func TestReplayAndExpiredFail(t *testing.T) {
	stateDir(t)
	p := listen(t)
	ch := wait(p, 5*time.Second)
	if err := Send(p.ID, Allow); err != nil {
		t.Fatal(err)
	}
	<-ch
	p.Close() // what the hook does once it has its answer
	if err := Send(p.ID, Allow); !errors.Is(err, ErrExpired) {
		t.Fatalf("replayed Send = %v, want ErrExpired", err)
	}
	id, _ := NewID()
	if err := Send(id, Deny); !errors.Is(err, ErrExpired) {
		t.Fatalf("Send to unknown id = %v, want ErrExpired", err)
	}
}

func TestWrongIDIsRefusedAndWaitGoesOn(t *testing.T) {
	stateDir(t)
	p := listen(t)
	ch := wait(p, 5*time.Second)

	// A peer that connects to the socket but names another request.
	other, _ := NewID()
	c, err := net.Dial("unix", SocketPath(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Write([]byte(other + " allow\n"))
	reply, _ := bufio.NewReader(c).ReadString('\n')
	c.Close()
	if strings.TrimSpace(reply) != "refused" {
		t.Fatalf("reply = %q, want refused", reply)
	}
	// Garbage is refused too.
	c, _ = net.Dial("unix", SocketPath(p.ID))
	_, _ = c.Write([]byte(p.ID + " maybe\n"))
	reply, _ = bufio.NewReader(c).ReadString('\n')
	c.Close()
	if strings.TrimSpace(reply) != "refused" {
		t.Fatalf("reply = %q, want refused", reply)
	}

	select {
	case r := <-ch:
		t.Fatalf("Wait ended early: %q, %v", r.d, r.err)
	default:
	}
	if err := Send(p.ID, Deny); err != nil {
		t.Fatal(err)
	}
	if r := <-ch; r.d != Deny {
		t.Fatalf("Wait = %q, %v; want deny", r.d, r.err)
	}
}

func TestSendRejectsBadInput(t *testing.T) {
	stateDir(t)
	for _, id := range []string{"", "../../etc/passwd", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", strings.Repeat("a", 27)} {
		if err := Send(id, Allow); err == nil || errors.Is(err, ErrExpired) {
			t.Errorf("Send(%q) = %v, want invalid id", id, err)
		}
	}
	id, _ := NewID()
	if err := Send(id, Decision("yes")); err == nil {
		t.Error("Send accepted a decision that is neither allow nor deny")
	}
}

func TestSymlinkedDirIsRefused(t *testing.T) {
	d := stateDir(t)
	target := filepath.Join(d, "elsewhere")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(d, "decide")); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(); err == nil {
		t.Fatal("Listen used a symlinked directory")
	}
}

func TestStaleSocketsAreSwept(t *testing.T) {
	stateDir(t)
	if _, err := ensureDir(); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(Dir(), "leftover.sock")
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	_ = os.Chtimes(old, past, past)
	listen(t)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("stale socket was not removed")
	}
}

func TestLogKeepsNoCommandText(t *testing.T) {
	stateDir(t)
	Log(LogEntry{At: 1, ID: "x", Source: "claude", Tool: "Bash", Outcome: "deny"})
	b, err := os.ReadFile(LogPath())
	if err != nil {
		t.Fatal(err)
	}
	var e map[string]any
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatal(err)
	}
	if e["outcome"] != "deny" || e["tool"] != "Bash" {
		t.Errorf("log entry = %v", e)
	}
	fi, _ := os.Stat(LogPath())
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("log mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestParseDecision(t *testing.T) {
	for in, want := range map[string]Decision{"allow": Allow, " DENY ": Deny} {
		if d, ok := ParseDecision(in); !ok || d != want {
			t.Errorf("ParseDecision(%q) = %q, %v", in, d, ok)
		}
	}
	if _, ok := ParseDecision("always"); ok {
		t.Error("ParseDecision accepted always")
	}
}
