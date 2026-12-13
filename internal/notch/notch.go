// Package notch finds, launches and quits VibeNotch: VibeNotch.app in the
// MacBook notch on macOS (source in macos/VibeNotch), a panel docked to a
// screen edge on Linux (source in linux/vibenotch, embedded in this binary),
// and an icon in the notification area on Windows (internal/tray, run by this
// binary as `vibe-rpc notch-tray`).
package notch

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// ErrNotInstalled means VibeNotch couldn't be found (macOS), or its Python
// and GTK dependencies are missing (Linux).
var ErrNotInstalled = errors.New("VibeNotch.app not found in ~/Applications or /Applications; install it with: vibe-rpc notch install")

// Supported reports whether VibeNotch can run on this OS.
func Supported() bool {
	return runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows"
}

// TrayCommand is the hidden vibe-rpc subcommand that runs the Windows tray.
const TrayCommand = "notch-tray"

// TrayWindowClass names the hidden window the Windows tray owns. Finding it
// is how other vibe-rpc processes tell the tray is running, and closing it is
// how they quit it cleanly (so its icon leaves the notification area).
const TrayWindowClass = "VibeRPCNotchTray"

// Find locates VibeNotch. On macOS that's VibeNotch.app: the copy a package
// manager installed with this vibe-rpc (it matches the binary's version), the
// usual install locations, then a dev build next to the repo checkout the
// vibe-rpc binary lives in. On Linux it's the packaged launcher, a dev
// checkout's script, or the copy of the script embedded in this binary. On
// Windows the tray is part of vibe-rpc itself, so it's exe.
func Find(exe string) string {
	switch runtime.GOOS {
	case "linux":
		return findLinux(exe)
	case "windows":
		return exe
	}
	if app := Bundled(exe); app != "" {
		return app
	}
	home, _ := os.UserHomeDir()
	cands := []string{
		filepath.Join(home, "Applications", "VibeNotch.app"),
		"/Applications/VibeNotch.app",
	}
	if exe != "" {
		cands = append(cands, filepath.Join(filepath.Dir(exe), "macos", "VibeNotch", "build", "VibeNotch.app"))
	}
	for _, c := range cands {
		if fi, err := os.Stat(c); err == nil && fi.IsDir() {
			return c
		}
	}
	return ""
}

// Problem explains why VibeNotch can't start on this machine, or returns ""
// when it can. On Linux it checks for Python, PyGObject and GTK 3.
func Problem(exe string) string {
	switch runtime.GOOS {
	case "darwin":
		if Find(exe) == "" {
			return "VibeNotch.app isn't installed yet."
		}
		return ""
	case "linux":
		return linuxProblem(exe)
	case "windows":
		return ""
	default:
		return "VibeNotch runs on macOS, Linux and Windows only."
	}
}

// processName is the VibeNotch process name on macOS and Linux (the Linux
// app, which runs under Python, renames its process to it).
const processName = "VibeNotch"

// Running reports whether a VibeNotch process exists.
func Running() bool {
	switch runtime.GOOS {
	case "windows":
		return trayRunning()
	case "darwin", "linux":
		return exec.Command("pgrep", "-x", processName).Run() == nil
	}
	return false
}

// Launch starts VibeNotch, telling it which vibe-rpc binary to stream from.
// It returns the app path it launched.
func Launch(exe string) (string, error) {
	switch runtime.GOOS {
	case "darwin":
	case "linux":
		return launchLinux(exe)
	case "windows":
		return launchWindows(exe)
	default:
		return "", errors.New("VibeNotch runs on macOS, Linux and Windows only")
	}
	app := Find(exe)
	if app == "" {
		return "", ErrNotInstalled
	}
	if err := exec.Command("open", "-a", app, "--args", "--vibe-rpc", exe).Run(); err != nil { //nolint:gosec // G204: opens our own VibeNotch.app with our own binary's path
		return app, err
	}
	recordLaunch(app, AppVersion(app))
	return app, nil
}

// Quit stops any running VibeNotch.
func Quit() {
	switch runtime.GOOS {
	case "windows":
		quitTray()
	case "darwin", "linux":
		_ = exec.Command("pkill", "-x", processName).Run()
	}
}
