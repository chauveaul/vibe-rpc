//go:build !windows

package notch

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shortStateDir is a state dir short enough for a Unix socket path (macOS
// caps them at 104 bytes; t.TempDir() under /var/folders can be longer).
func shortStateDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "vrn")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("VIBE_RPC_STATE_DIR", dir)
	return dir
}

// fakeNotch answers each request with reply and records the actions it got.
func fakeNotch(t *testing.T, reply string) <-chan string {
	t.Helper()
	ln, err := net.Listen("unix", ControlSocketPath())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got := make(chan string, 4)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadBytes('\n')
			var req struct{ Action string }
			_ = json.Unmarshal(line, &req)
			got <- req.Action
			_, _ = c.Write([]byte(reply + "\n"))
			c.Close()
		}
	}()
	return got
}

func TestControlSendsActionAndReadsReply(t *testing.T) {
	shortStateDir(t)
	got := fakeNotch(t, `{"ok":true,"message":"Opened"}`)
	reply, err := Control("toggle")
	if err != nil {
		t.Fatal(err)
	}
	if !reply.OK || reply.Message != "Opened" {
		t.Errorf("reply = %+v", reply)
	}
	if a := <-got; a != "toggle" {
		t.Errorf("server got action %q, want toggle", a)
	}
}

func TestControlNotRunning(t *testing.T) {
	dir := shortStateDir(t)
	if _, err := Control("jump"); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("no socket: err = %v, want ErrNotRunning", err)
	}
	// A socket left behind by a crash: nobody listens on it.
	ln, err := net.Listen("unix", filepath.Join(dir, controlSocketName))
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close()
	if _, err := Control("jump"); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("stale socket: err = %v, want ErrNotRunning", err)
	}
}

func TestControlRejectsUnknownAction(t *testing.T) {
	shortStateDir(t)
	if _, err := Control("explode"); err == nil || !strings.Contains(err.Error(), "unknown VibeNotch action") {
		t.Fatalf("err = %v", err)
	}
}

func TestControlIgnoresPlainFile(t *testing.T) {
	dir := shortStateDir(t)
	if err := os.WriteFile(filepath.Join(dir, controlSocketName), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Control("toggle"); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("err = %v, want ErrNotRunning", err)
	}
}
