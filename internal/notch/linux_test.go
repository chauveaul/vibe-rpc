package notch

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chauveaul/vibe-rpc/linux/vibenotch"
)

func TestFindLinuxPrefersPackagedLauncher(t *testing.T) {
	t.Setenv("VIBE_RPC_DATA_DIR", t.TempDir())
	prefix, err := filepath.EvalSymlinks(t.TempDir()) // macOS: /var is a symlink
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(prefix, "bin", "vibe-rpc")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Nothing packaged: the copy embedded in the binary.
	if got := findLinux(exe); got != embeddedScriptPath() {
		t.Fatalf("findLinux = %q, want the embedded script", got)
	}

	// A dev checkout's script next to the binary wins over the embedded copy.
	dev := filepath.Join(prefix, "bin", "linux", "vibenotch", "vibenotch.py")
	_ = os.MkdirAll(filepath.Dir(dev), 0o755)
	_ = os.WriteFile(dev, []byte("print()"), 0o644)
	if got := findLinux(exe); got != dev {
		t.Fatalf("findLinux = %q, want dev script %q", got, dev)
	}

	// Nix installs a wrapped launcher in <prefix>/libexec/vibe-rpc.
	launcher := filepath.Join(prefix, "libexec", "vibe-rpc", "vibenotch")
	_ = os.MkdirAll(filepath.Dir(launcher), 0o755)
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := findLinux(exe); got != launcher {
		t.Fatalf("findLinux = %q, want launcher %q", got, launcher)
	}
	if p := linuxProblem(exe); p != "" {
		t.Fatalf("a packaged launcher brings its own deps, got problem %q", p)
	}
}

func TestWriteEmbeddedAndVersion(t *testing.T) {
	t.Setenv("VIBE_RPC_DATA_DIR", t.TempDir())
	if err := writeEmbedded(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(embeddedScriptPath())
	if err != nil || !bytes.Equal(b, vibenotch.Script) {
		t.Fatalf("embedded script not written: %v", err)
	}
	v := linuxAppVersion(embeddedScriptPath())
	if v == "" || v != linuxAppVersion(embeddedScriptPath()) {
		t.Fatalf("version %q should be stable", v)
	}
	// A different script (e.g. a new build) is a different version.
	other := filepath.Join(t.TempDir(), "vibenotch.py")
	_ = os.WriteFile(other, []byte("print('new')"), 0o644)
	if linuxAppVersion(other) == v {
		t.Fatal("different script content should change the version")
	}
}

func TestGraphicalEnv(t *testing.T) {
	origEnv, origX11 := systemdEnvironment, x11Socket
	t.Cleanup(func() { systemdEnvironment, x11Socket = origEnv, origX11 })
	x11Socket = filepath.Join(t.TempDir(), "no-x0")
	systemdEnvironment = func() ([]byte, error) { return nil, errors.New("no user manager") }

	// Already in a session: unchanged.
	env := []string{"WAYLAND_DISPLAY=wayland-1", "HOME=/home/me"}
	got, ok := graphicalEnv(env)
	if !ok || len(got) != len(env) {
		t.Fatalf("got %v %v", got, ok)
	}

	// Started by systemd before the desktop: take the session from the user manager.
	systemdEnvironment = func() ([]byte, error) {
		return []byte("HOME=/home/other\nWAYLAND_DISPLAY=wayland-0\nHYPRLAND_INSTANCE_SIGNATURE=abc\nFOO=bar\n"), nil
	}
	got, ok = graphicalEnv([]string{"HOME=/home/me"})
	joined := strings.Join(got, "\n")
	if !ok || !strings.Contains(joined, "WAYLAND_DISPLAY=wayland-0") || !strings.Contains(joined, "HYPRLAND_INSTANCE_SIGNATURE=abc") {
		t.Fatalf("session vars not imported: %v", got)
	}
	if strings.Contains(joined, "FOO=bar") || strings.Contains(joined, "HOME=/home/other") {
		t.Fatalf("imported unrelated or already-set vars: %v", got)
	}

	// No user manager either: find the compositor's socket.
	systemdEnvironment = func() ([]byte, error) { return nil, errors.New("no user manager") }
	run := t.TempDir()
	_ = os.WriteFile(filepath.Join(run, "wayland-1.lock"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(run, "wayland-1"), nil, 0o644)
	got, ok = graphicalEnv([]string{"XDG_RUNTIME_DIR=" + run})
	if !ok || !strings.Contains(strings.Join(got, "\n"), "WAYLAND_DISPLAY=wayland-1\n") && !strings.HasSuffix(strings.Join(got, "\n"), "WAYLAND_DISPLAY=wayland-1") {
		t.Fatalf("socket not found: %v", got)
	}

	// Nothing at all: no display.
	if _, ok := graphicalEnv([]string{"XDG_RUNTIME_DIR=" + t.TempDir()}); ok {
		t.Fatal("expected no display")
	}
}
