package notch

import (
	"bytes"
	"encoding/hex"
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
	if got := findLinux(exe); got != embeddedAppPath() {
		t.Fatalf("findLinux = %q, want the embedded app", got)
	}
	if !isScript(embeddedAppPath()) {
		t.Fatal("the embedded app runs with the system's python3, even before it's extracted")
	}

	// A dev checkout's app directory next to the binary wins over the embedded copy.
	dev := filepath.Join(prefix, "bin", "linux", "vibenotch")
	_ = os.MkdirAll(dev, 0o755)
	_ = os.WriteFile(filepath.Join(dev, "__main__.py"), []byte("print()"), 0o644)
	if got := findLinux(exe); got != dev || !isScript(dev) {
		t.Fatalf("findLinux = %q, want dev app %q", got, dev)
	}

	// Nix installs a wrapped launcher in <prefix>/libexec/vibe-rpc.
	launcher := filepath.Join(prefix, "libexec", "vibe-rpc", "vibenotch")
	_ = os.MkdirAll(filepath.Dir(launcher), 0o755)
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := findLinux(exe); got != launcher || isScript(launcher) {
		t.Fatalf("findLinux = %q, want launcher %q", got, launcher)
	}
	if p := linuxProblem(exe); p != "" {
		t.Fatalf("a packaged launcher brings its own deps, got problem %q", p)
	}
}

func TestWriteEmbeddedAndVersion(t *testing.T) {
	data := t.TempDir()
	t.Setenv("VIBE_RPC_DATA_DIR", data)
	app := embeddedAppPath()

	// Leftovers: the single script older versions extracted, and a module
	// this version doesn't have.
	legacy := filepath.Join(data, "notch", "vibenotch.py")
	stale := filepath.Join(app, "vibenotch", "removed_module.py")
	_ = os.MkdirAll(filepath.Dir(stale), 0o755)
	_ = os.WriteFile(legacy, []byte("old"), 0o644)
	_ = os.WriteFile(stale, []byte("old"), 0o644)
	// A module edited on disk is put back.
	edited := filepath.Join(app, "vibenotch", "geometry.py")
	_ = os.WriteFile(edited, []byte("broken"), 0o644)

	if err := writeEmbedded(); err != nil {
		t.Fatal(err)
	}
	names, err := vibenotch.AppFiles(vibenotch.Files)
	if err != nil || len(names) < 3 {
		t.Fatalf("embedded app files = %v, %v", names, err)
	}
	for _, n := range names {
		want, _ := vibenotch.Files.ReadFile(n)
		got, err := os.ReadFile(filepath.Join(app, filepath.FromSlash(n)))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s not extracted: %v", n, err)
		}
	}
	for _, p := range []string{legacy, stale} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s should have been removed", p)
		}
	}
	if !isFile(filepath.Join(app, "__main__.py")) || !isFile(filepath.Join(app, "vibenotch", "__init__.py")) {
		t.Fatal("python3 needs __main__.py and the package's __init__.py")
	}

	v := linuxAppVersion(app)
	if v == "" || v != linuxAppVersion(app) {
		t.Fatalf("version %q should be stable", v)
	}
	// The extracted copy hashes the same as the embedded one.
	if got := hex.EncodeToString(vibenotch.Hash(os.DirFS(app))); got != hex.EncodeToString(vibenotch.Hash(vibenotch.Files)) {
		t.Fatal("extracted app should hash like the embedded one")
	}

	// A dev checkout with different content (e.g. a new build) is a different version.
	dev := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dev, "vibenotch"), 0o755)
	_ = os.WriteFile(filepath.Join(dev, "__main__.py"), []byte("print('new')"), 0o644)
	_ = os.WriteFile(filepath.Join(dev, "vibenotch", "__init__.py"), nil, 0o644)
	dv := linuxAppVersion(dev)
	if dv == "" || dv == v {
		t.Fatalf("dev version %q should differ from %q", dv, v)
	}
	// Only the app's files count, not tests or caches next to them.
	_ = os.MkdirAll(filepath.Join(dev, "tests"), 0o755)
	_ = os.WriteFile(filepath.Join(dev, "tests", "test_x.py"), []byte("x"), 0o644)
	if linuxAppVersion(dev) != dv {
		t.Fatal("tests shouldn't change the version")
	}
	_ = os.WriteFile(filepath.Join(dev, "vibenotch", "feed.py"), []byte("x = 1"), 0o644)
	if linuxAppVersion(dev) == dv {
		t.Fatal("a new module should change the version")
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
