package theme

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// NorenSocketPath is where noren listens: $NOREN_SOCKET, else
// noren-<uid>.sock in the temp directory (or /tmp when that path would be too
// long for a Unix socket), the same place VibeNotch looks.
func NorenSocketPath() string {
	if p := os.Getenv("NOREN_SOCKET"); p != "" {
		return p
	}
	name := fmt.Sprintf("noren-%d.sock", os.Getuid())
	if tmp := filepath.Join(os.TempDir(), name); len(tmp) < 104 {
		return tmp
	}
	return filepath.Join("/tmp", name)
}

// StylePath finds the style sheet noren draws with, as VibeNotch does: the
// live `style` from noren's socket when noren runs, else the file it would
// read (its own style.css, falling back to waybar's). "" when there is none.
func StylePath() string {
	if style, running := norenState(NorenSocketPath()); running {
		return style
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	for _, p := range []string{
		filepath.Join(home, ".config", "noren", "style.css"),
		filepath.Join(home, ".config", "waybar", "style.css"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// norenState asks noren's socket for its state. running is false when nothing
// answers there; a running noren without a style sheet gives "" and true, so
// the caller doesn't go looking for files noren isn't using.
func norenState(socket string) (style string, running bool) {
	if os.Getuid() < 0 { // no Unix sockets to speak of (Windows)
		return "", false
	}
	conn, err := net.DialTimeout("unix", socket, 500*time.Millisecond)
	if err != nil {
		return "", false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	if _, err := conn.Write([]byte("\"state\"\n")); err != nil {
		return "", false
	}
	// noren's state carries its whole config; a reply past 8 MiB means
	// something is wrong, like VibeNotch's line reader assumes.
	r := bufio.NewReaderSize(io.LimitReader(conn, 8<<20), 64*1024)
	line, err := r.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return "", false
	}
	var reply struct {
		Ok *struct {
			State *struct {
				Style any `json:"style"`
			} `json:"state"`
		} `json:"ok"`
	}
	if json.Unmarshal(line, &reply) != nil || reply.Ok == nil || reply.Ok.State == nil {
		return "", false
	}
	style, _ = reply.Ok.State.Style.(string)
	return style, true
}
