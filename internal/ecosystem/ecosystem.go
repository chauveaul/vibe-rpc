// Package ecosystem looks at makiwm (a tiling window manager) and noren (a
// waybar-style bar) the way VibeNotch does on macOS: the same socket paths,
// the same request lines, the same config and style sheet files. `vibe-rpc
// doctor` uses it to explain why the notch isn't themed, why its ears are
// narrow, or why the bar module isn't there.
//
// The Swift side lives in macos/VibeNotch/Sources/VibeNotch/Ecosystem.swift
// and Theme.swift. When those change how they find or read something, change
// it here too, or doctor will check a different thing than VibeNotch uses.
//
// Everything here only reads: it never edits a config file and never sends
// makiwm or noren anything but queries.
package ecosystem

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Env is everything the probes read from outside: the home directory,
// environment variables, socket paths and a few commands. Tests build one
// over temp dirs and fake sockets; DefaultEnv reads the real machine.
type Env struct {
	Home string
	// Getenv reads an environment variable ("" when unset).
	Getenv func(string) string
	// MakiSocket and NorenSocket are where VibeNotch would connect.
	MakiSocket  string
	NorenSocket string
	// Timeout bounds each socket request.
	Timeout time.Duration
	// ConfigBases are the directories noren searches for noren/ and waybar/
	// config folders, most specific first.
	ConfigBases []string
	// Installed reports whether a program is on this machine (on PATH or as
	// an app bundle), for when its socket isn't there.
	Installed func(name string) bool
	// VibeNotchRunning reports whether a VibeNotch process exists.
	VibeNotchRunning func() bool
	// UnixSockets lists Unix sockets of VibeNotch and makiwm in `lsof -F pcdn`
	// form, to tell whether VibeNotch holds an open makiwm connection.
	UnixSockets func() ([]byte, error)
	// IsBuiltinDisplay reports whether a display name (as noren reports it)
	// is the Mac's own screen, the one with the notch.
	IsBuiltinDisplay func(name string) bool
}

// DefaultEnv reads the real machine.
func DefaultEnv() Env {
	home, _ := os.UserHomeDir()
	e := Env{
		Home:             home,
		Getenv:           os.Getenv,
		Timeout:          500 * time.Millisecond,
		Installed:        installed,
		VibeNotchRunning: func() bool { return exec.Command("pgrep", "-x", "VibeNotch").Run() == nil },
		UnixSockets: func() ([]byte, error) {
			// -w: no warnings about filesystems lsof can't stat; -n -P: no lookups.
			return exec.Command("lsof", "-w", "-n", "-P", "-U", "-a", "-c", "VibeNotch", "-c", "makiwm", "-F", "pcdn").Output()
		},
		IsBuiltinDisplay: LooksBuiltin,
	}
	e.MakiSocket = MakiSocketPath(e.Getenv)
	e.NorenSocket = NorenSocketPath(e.Getenv, os.TempDir())
	e.ConfigBases = ConfigBases(home, e.Getenv)
	return e
}

func installed(name string) bool {
	if _, err := exec.LookPath(name); err == nil {
		return true
	}
	// Both ship as app bundles too, which don't put anything on PATH.
	app := map[string]string{"makiwm": "makiwm.app", "noren": "Noren.app"}[name]
	if app == "" {
		return false
	}
	home, _ := os.UserHomeDir()
	for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
		if _, err := os.Stat(filepath.Join(dir, app)); err == nil {
			return true
		}
	}
	return false
}

// LooksBuiltin guesses whether a screen name is the Mac's own display. macOS
// names it "Built-in Retina Display" (localized in other languages, which
// mostly keep "Retina" or a word starting "integr"), while external screens
// are named after their model.
func LooksBuiltin(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "built-in") || strings.Contains(n, "retina") ||
		strings.Contains(n, "integr") || strings.Contains(n, "intégr")
}

// MakiSocketPath is makiwm's socket, as both makiwm and VibeNotch resolve it:
// $MAKIWM_SOCKET, then $NIRI_SOCKET, then /tmp/makiwm-<uid>.sock.
func MakiSocketPath(getenv func(string) string) string {
	if p := getenv("MAKIWM_SOCKET"); p != "" {
		return p
	}
	if p := getenv("NIRI_SOCKET"); p != "" {
		return p
	}
	return fmt.Sprintf("/tmp/makiwm-%d.sock", os.Getuid())
}

// NorenSocketPath is noren's socket: $NOREN_SOCKET, else noren-<uid>.sock in
// the temp dir, or in /tmp when that path is too long for a Unix socket
// (macOS caps sun_path at 104 bytes).
func NorenSocketPath(getenv func(string) string, tmpDir string) string {
	if p := getenv("NOREN_SOCKET"); p != "" {
		return p
	}
	name := fmt.Sprintf("noren-%d.sock", os.Getuid())
	if p := filepath.Join(tmpDir, name); len(p) < 104 {
		return p
	}
	return "/tmp/" + name
}

// ConfigBases are the folders noren searches, in its order: $XDG_CONFIG_HOME
// (or ~/.config), ~/.config, $XDG_CONFIG_DIRS (or /etc/xdg), then Homebrew's.
func ConfigBases(home string, getenv func(string) string) []string {
	var out []string
	add := func(p string) {
		if p == "" || !filepath.IsAbs(p) {
			return
		}
		for _, x := range out {
			if x == p {
				return
			}
		}
		out = append(out, p)
	}
	if x := getenv("XDG_CONFIG_HOME"); x != "" {
		add(x)
	}
	if home != "" {
		add(filepath.Join(home, ".config"))
	}
	if dirs := getenv("XDG_CONFIG_DIRS"); dirs != "" {
		for _, d := range filepath.SplitList(dirs) {
			add(d)
		}
	} else {
		add("/etc/xdg")
	}
	add("/opt/homebrew/etc/xdg")
	return out
}

// ErrNoSocket means nothing listens at the socket path.
var ErrNoSocket = errors.New("no socket")

// Request sends one JSON line and returns the first reply line, as
// VibeNotch's UnixSocket.request does.
func Request(path, line string, timeout time.Duration) ([]byte, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, ErrNoSocket
	}
	conn, err := net.DialTimeout("unix", path, timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write([]byte(line + "\n")); err != nil {
		return nil, err
	}
	r := bufio.NewReaderSize(conn, 64*1024)
	reply, err := r.ReadBytes('\n')
	if err != nil && len(reply) == 0 {
		return nil, err
	}
	return reply, nil
}

// MakiVersion asks makiwm for its version (niri-ipc's `"Version"` request;
// the reply is `{"Ok":{"Version":"0.4.12"}}`).
func MakiVersion(path string, timeout time.Duration) (string, error) {
	reply, err := Request(path, `"Version"`, timeout)
	if err != nil {
		return "", err
	}
	var r struct {
		Ok *struct {
			Version string `json:"Version"`
		} `json:"Ok"`
		Err string `json:"Err"`
	}
	if err := json.Unmarshal(reply, &r); err != nil {
		return "", fmt.Errorf("unreadable reply: %w", err)
	}
	if r.Ok == nil {
		if r.Err != "" {
			return "", errors.New(r.Err)
		}
		return "", errors.New("reply has no version")
	}
	return r.Ok.Version, nil
}

// NorenState is the reply to noren's `"state"` request (docs/ipc.md in the
// noren repo): the files it loaded and where its bars are.
type NorenState struct {
	Version  string        `json:"version"`
	Protocol int           `json:"protocol"`
	Config   string        `json:"config"`
	Style    string        `json:"style"`
	Error    string        `json:"error"`
	Bars     []NorenBar    `json:"bars"`
	Modules  []NorenModule `json:"modules"`
}

// NorenBar is one bar window. ID is its config `id`, else `name`, else bar-N.
type NorenBar struct {
	ID      string `json:"id"`
	Display string `json:"display"`
	Visible *bool  `json:"visible"`
	Mode    string `json:"mode"`
}

// IsVisible treats a missing flag as visible, as VibeNotch does.
func (b NorenBar) IsVisible() bool { return b.Visible == nil || *b.Visible }

// NorenModule is one running module.
type NorenModule struct {
	Name    string   `json:"name"`
	Bars    []string `json:"bars"`
	Visible bool     `json:"visible"`
	Text    string   `json:"text"`
}

// GetNorenState asks noren for its state (`{"ok":{"state":{...}}}`).
func GetNorenState(path string, timeout time.Duration) (*NorenState, error) {
	reply, err := Request(path, `"state"`, timeout)
	if err != nil {
		return nil, err
	}
	var r struct {
		Ok *struct {
			State *NorenState `json:"state"`
		} `json:"ok"`
		Err string `json:"err"`
	}
	if err := json.Unmarshal(reply, &r); err != nil {
		return nil, fmt.Errorf("unreadable reply: %w", err)
	}
	if r.Ok == nil || r.Ok.State == nil {
		if r.Err != "" {
			return nil, errors.New(r.Err)
		}
		return nil, errors.New("reply has no state")
	}
	return r.Ok.State, nil
}
