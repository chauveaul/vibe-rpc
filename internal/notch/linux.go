package notch

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/linux/vibenotch"
)

// The Linux VibeNotch is a Python + GTK 3 app (linux/vibenotch). Packages
// that can bring its dependencies along (Nix) install a wrapped launcher at
// <prefix>/libexec/vibe-rpc/vibenotch; everywhere else vibe-rpc runs the
// copy of the script embedded in its own binary with the system's python3,
// so the app is always the version that matches the binary.

// ErrMissingDeps means python3, PyGObject or GTK 3 isn't installed.
var ErrMissingDeps = errors.New("VibeNotch's dependencies are missing")

// ErrNoDisplay means there's no graphical session to show VibeNotch in yet.
var ErrNoDisplay = errors.New("no graphical session found (neither WAYLAND_DISPLAY nor DISPLAY is set)")

// DepsHint says how to install the Linux app's dependencies.
const DepsHint = "Install them with your package manager. Arch: sudo pacman -S python-gobject gtk3 gtk-layer-shell. " +
	"Debian/Ubuntu: sudo apt install python3-gi python3-gi-cairo gir1.2-gtk-3.0 gir1.2-gtklayershell-0.1. " +
	"Fedora: sudo dnf install python3-gobject gtk3 gtk-layer-shell."

// depCheck is what the app needs at minimum; gtk-layer-shell is optional
// (without it, or on GNOME, VibeNotch runs through X11/XWayland).
const depCheck = `import gi, cairo; gi.require_version("Gtk", "3.0"); gi.require_foreign("cairo"); from gi.repository import Gtk`

func findLinux(exe string) string {
	if l := packagedLauncher(exe); l != "" {
		return l
	}
	if exe != "" {
		dev := filepath.Join(filepath.Dir(exe), "linux", "vibenotch", "vibenotch.py")
		if isFile(dev) {
			return dev
		}
	}
	return embeddedScriptPath()
}

// packagedLauncher returns <prefix>/libexec/vibe-rpc/vibenotch when a
// package installed one next to <prefix>/bin/vibe-rpc.
func packagedLauncher(exe string) string {
	if exe == "" {
		return ""
	}
	dirs := []string{filepath.Dir(filepath.Dir(exe))}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		dirs = append([]string{filepath.Dir(filepath.Dir(real))}, dirs...)
	}
	for _, prefix := range dirs {
		p := filepath.Join(prefix, "libexec", "vibe-rpc", "vibenotch")
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

func embeddedScriptPath() string { return filepath.Join(paths.DataDir(), "notch", "vibenotch.py") }

// InstallLinux writes the embedded app to disk (when that's the copy in use)
// and returns its path along with any missing-dependency problem.
func InstallLinux(exe string) (string, string, error) {
	app := findLinux(exe)
	if app == embeddedScriptPath() {
		if err := writeEmbedded(); err != nil {
			return app, "", err
		}
	}
	return app, linuxProblem(exe), nil
}

// writeEmbedded refreshes the on-disk copy of the embedded app when it differs.
func writeEmbedded() error {
	p := embeddedScriptPath()
	if b, err := os.ReadFile(p); err == nil && bytes.Equal(b, vibenotch.Script) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return paths.WriteFileAtomic(p, vibenotch.Script, 0o644)
}

func isScript(app string) bool { return strings.HasSuffix(app, ".py") }

func linuxProblem(exe string) string {
	if !isScript(findLinux(exe)) {
		return "" // a packaged launcher brings its own dependencies
	}
	py, err := exec.LookPath("python3")
	if err != nil {
		return "VibeNotch needs Python 3 with PyGObject and GTK 3. " + DepsHint
	}
	if exec.Command(py, "-c", depCheck).Run() != nil {
		return "VibeNotch needs PyGObject and GTK 3 for Python 3. " + DepsHint
	}
	return ""
}

// linuxAppVersion identifies the app that would launch now: the vibe-rpc
// version plus a hash of the script or launcher, so an upgrade (or a new
// dev build) relaunches it.
func linuxAppVersion(app string) string {
	if app == "" {
		return ""
	}
	var b []byte
	if app == embeddedScriptPath() {
		b = vibenotch.Script
	} else {
		b, _ = os.ReadFile(app)
	}
	if len(b) == 0 {
		return ""
	}
	sum := sha256.Sum256(b)
	return paths.Version + "+" + hex.EncodeToString(sum[:4])
}

func launchLinux(exe string) (string, error) {
	app := findLinux(exe)
	if app == embeddedScriptPath() {
		if err := writeEmbedded(); err != nil {
			return app, err
		}
	}
	env, ok := graphicalEnv(os.Environ())
	if !ok {
		return app, ErrNoDisplay
	}
	if p := linuxProblem(exe); p != "" {
		return app, fmt.Errorf("%w. %s", ErrMissingDeps, p)
	}
	var cmd *exec.Cmd
	if isScript(app) {
		py, err := exec.LookPath("python3")
		if err != nil {
			return app, err
		}
		cmd = exec.Command(py, app, "--vibe-rpc", exe)
	} else {
		cmd = exec.Command(app, "--vibe-rpc", exe)
	}
	cmd.Env = env
	if err := startApp(cmd); err != nil {
		return app, err
	}
	recordLaunch(app, linuxAppVersion(app))
	return app, nil
}

// startApp starts VibeNotch detached from this process with its output in
// vibenotch.log, and makes sure it's still up a moment later.
func startApp(cmd *exec.Cmd) error {
	_ = paths.EnsurePrivateDir(paths.StateDir())
	logPath := filepath.Join(paths.StateDir(), "vibenotch.log")
	if fi, err := os.Stat(logPath); err == nil && fi.Size() > 1<<20 {
		_ = os.Remove(logPath)
	}
	if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		cmd.Stdout, cmd.Stderr = f, f
		defer f.Close() // the child keeps its own copy
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }() // reap it, so pgrep never sees a zombie
	select {
	case <-done:
		return fmt.Errorf("VibeNotch quit right after starting; see %s", logPath)
	case <-time.After(1500 * time.Millisecond):
	}
	return nil
}

// sessionVars are the desktop session variables VibeNotch needs to reach the
// compositor, focus windows and watch for screen locks.
var sessionVars = []string{
	"WAYLAND_DISPLAY", "DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS",
	"XDG_SESSION_TYPE", "XDG_CURRENT_DESKTOP", "XDG_SESSION_DESKTOP", "DESKTOP_SESSION", "XDG_SESSION_ID",
	"HYPRLAND_INSTANCE_SIGNATURE", "SWAYSOCK", "NIRI_SOCKET", "GDK_BACKEND", "GDK_SCALE", "XCURSOR_THEME", "XCURSOR_SIZE",
}

// systemdEnvironment returns the user manager's activation environment.
var systemdEnvironment = func() ([]byte, error) {
	return exec.Command("systemctl", "--user", "show-environment").Output()
}

// x11Socket is display :0's socket.
var x11Socket = "/tmp/.X11-unix/X0"

// graphicalEnv makes sure env can reach the desktop. The daemon may run from
// a systemd user unit that started before the compositor, so it fills in the
// session from systemd's activation environment, then from the sockets in
// XDG_RUNTIME_DIR and /tmp/.X11-unix. ok is false when there's no display.
func graphicalEnv(env []string) ([]string, bool) {
	get := func(k string) string {
		v := ""
		for _, kv := range env {
			if strings.HasPrefix(kv, k+"=") {
				v = kv[len(k)+1:]
			}
		}
		return v
	}
	hasDisplay := func() bool { return get("WAYLAND_DISPLAY") != "" || get("DISPLAY") != "" }
	if !hasDisplay() {
		if out, err := systemdEnvironment(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
				if !ok || get(k) != "" || strings.HasPrefix(v, "$'") {
					continue
				}
				for _, want := range sessionVars {
					if k == want {
						env = append(env, k+"="+v)
					}
				}
			}
		}
	}
	if !hasDisplay() {
		dir := get("XDG_RUNTIME_DIR")
		if dir == "" {
			dir = fmt.Sprintf("/run/user/%d", os.Getuid())
		}
		socks, _ := filepath.Glob(filepath.Join(dir, "wayland-[0-9]*"))
		for _, s := range socks {
			if !strings.HasSuffix(s, ".lock") {
				env = append(env, "WAYLAND_DISPLAY="+filepath.Base(s))
				if get("XDG_RUNTIME_DIR") == "" {
					env = append(env, "XDG_RUNTIME_DIR="+dir)
				}
				break
			}
		}
	}
	if !hasDisplay() {
		if _, err := os.Stat(x11Socket); err == nil {
			env = append(env, "DISPLAY=:0")
		}
	}
	return env, hasDisplay()
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}
