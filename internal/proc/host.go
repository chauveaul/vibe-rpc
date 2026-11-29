package proc

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
)

// HostApp walks up the process tree from pid to the GUI app hosting it: the
// terminal (Terminal, iTerm, Ghostty, Warp…) or editor (VS Code, Cursor,
// Antigravity…) an agent runs in. It returns the .app bundle path (on Linux,
// the executable) and that app's pid, or ("", 0) when there's none (e.g.
// inside tmux or over SSH).
//
// Helper processes live in nested bundles such as
// "Visual Studio Code.app/Contents/Frameworks/Code Helper (Plugin).app/…";
// those are skipped so the result is the app that can be frontmost.
func HostApp(pid int32) (string, int32) {
	return hostApp(pid, exeOf, parentOf)
}

func exeOf(pid int32) string {
	p, err := process.NewProcess(pid)
	if err != nil {
		return ""
	}
	exe, _ := p.Exe()
	return exe
}

func parentOf(pid int32) int32 {
	p, err := process.NewProcess(pid)
	if err != nil {
		return 0
	}
	pp, _ := p.Ppid()
	return pp
}

func hostApp(pid int32, exe func(int32) string, parent func(int32) int32) (string, int32) {
	if runtime.GOOS == "linux" {
		return linuxHostApp(pid, exe, parent)
	}
	for i := 0; i < 24 && pid > 1; i++ {
		if b := topLevelBundle(exe(pid)); b != "" {
			return b, pid
		}
		pid = parent(pid)
	}
	return "", 0
}

// topLevelBundle returns "/…/X.app" when exe is X.app's main executable
// (X.app/Contents/MacOS/…) and X.app isn't nested inside another bundle.
func topLevelBundle(exe string) string {
	exe = filepath.ToSlash(exe)
	i := strings.Index(exe, ".app/Contents/MacOS/")
	if i < 0 || strings.Count(exe[:i+4], ".app/") > 0 {
		return ""
	}
	return exe[:i+4]
}

// Alive reports whether a process with this pid exists.
func Alive(pid int32) bool {
	ok, err := process.PidExists(pid)
	return err == nil && ok
}

// linuxGUIHosts are the executable names of Linux terminals and editors that
// own the windows agents run in.
var linuxGUIHosts = map[string]bool{
	"alacritty": true, "kitty": true, "foot": true, "footclient": true, "wezterm-gui": true,
	"ghostty": true, "gnome-terminal-server": true, "kgx": true, "ptyxis": true, "konsole": true,
	"yakuake": true, "xfce4-terminal": true, "mate-terminal": true, "lxterminal": true,
	"qterminal": true, "tilix": true, "terminology": true, "xterm": true, "uxterm": true,
	"urxvt": true, "rxvt": true, "st": true, "sakura": true, "blackbox": true, "contour": true,
	"rio": true, "warp": true, "warp-terminal": true, "tabby": true, "hyper": true, "wave": true,
	"code": true, "code-oss": true, "codium": true, "vscodium": true, "cursor": true,
	"antigravity": true, "windsurf": true, "zed": true, "zed-editor": true, "zeditor": true,
	"kate": true, "neovide": true, "emacs": true, "gvim": true, "sublime_text": true,
	"idea": true, "pycharm": true, "goland": true, "webstorm": true, "clion": true, "rustrover": true,
}

// linuxHostApp finds the nearest known terminal or editor above pid, then
// climbs past its helper processes (Electron editors run several processes
// of the same executable) to the one that owns the window.
func linuxHostApp(pid int32, exe func(int32) string, parent func(int32) int32) (string, int32) {
	for i := 0; i < 24 && pid > 1; i++ {
		path := exe(pid)
		if linuxGUIHosts[filepath.Base(path)] {
			for j := 0; j < 8; j++ {
				pp := parent(pid)
				if pp <= 1 || exe(pp) != path {
					break
				}
				pid = pp
			}
			return path, pid
		}
		pid = parent(pid)
	}
	return "", 0
}
