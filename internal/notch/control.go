package notch

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// A running VibeNotch listens on a Unix socket in the state dir for actions
// such as "toggle" (open or close the panel) and "jump" (focus the agent that
// has waited longest). vibe-rpc exposes them as `vibe-rpc notch toggle|jump`
// rather than grabbing a global hotkey itself, so whatever owns the keyboard
// (makiwm, skhd, Raycast) can bind them.
//
// The protocol is one JSON line each way: {"action":"jump"} and
// {"ok":true,"message":"…"}. Any VibeNotch (the macOS app today, the Linux
// one later) can serve it.

// ControlActions are the actions a running VibeNotch accepts.
var ControlActions = []string{"toggle", "jump"}

// controlSocketName is the socket's file name inside the state dir.
const controlSocketName = "notch.sock"

// ErrNotRunning means no VibeNotch is listening for actions.
var ErrNotRunning = errors.New("VibeNotch isn't running. Start it with `vibe-rpc notch`")

// ControlReply is VibeNotch's answer to an action.
type ControlReply struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ControlSocketPath is where VibeNotch listens: <state dir>/notch.sock.
func ControlSocketPath() string {
	return filepath.Join(paths.StateDir(), controlSocketName)
}

// controlSocketCandidates lists where to look for the socket. A process
// started from a hotkey daemon may have no $TMPDIR (so its state dir falls
// back to /tmp/vibe-rpc) while VibeNotch, a GUI app, always gets the per-user
// temp dir; on macOS that one is tried too.
func controlSocketCandidates() []string {
	out := []string{ControlSocketPath()}
	if runtime.GOOS != "darwin" || os.Getenv("VIBE_RPC_STATE_DIR") != "" {
		return out
	}
	if b, err := exec.Command("getconf", "DARWIN_USER_TEMP_DIR").Output(); err == nil {
		if dir := strings.TrimSpace(string(b)); dir != "" {
			alt := filepath.Join(dir, "vibe-rpc", controlSocketName)
			if alt != out[0] {
				out = append(out, alt)
			}
		}
	}
	return out
}

// Control sends one action to the running VibeNotch and returns its reply.
// It returns ErrNotRunning when nothing listens, and refuses a socket that
// another user owns.
func Control(action string) (ControlReply, error) {
	valid := false
	for _, a := range ControlActions {
		valid = valid || a == action
	}
	if !valid {
		return ControlReply{}, fmt.Errorf("unknown VibeNotch action %q (use %s)", action, strings.Join(ControlActions, " or "))
	}
	var lastErr error = ErrNotRunning
	for _, path := range controlSocketCandidates() {
		fi, err := os.Lstat(path)
		if err != nil || fi.Mode()&os.ModeSocket == 0 {
			continue
		}
		if !ownedByMe(fi) {
			lastErr = fmt.Errorf("%s belongs to another user; not sending it anything", path)
			continue
		}
		reply, err := controlAt(path, action)
		if err == nil {
			return reply, nil
		}
		lastErr = err
	}
	return ControlReply{}, lastErr
}

// controlAt does one request/reply round trip on the socket at path.
func controlAt(path, action string) (ControlReply, error) {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		// A socket file nobody listens on is left over from a crash.
		return ControlReply{}, ErrNotRunning
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	req, _ := json.Marshal(map[string]string{"action": action})
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return ControlReply{}, fmt.Errorf("couldn't reach VibeNotch: %w", err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return ControlReply{}, fmt.Errorf("VibeNotch didn't answer (an older version without hotkey actions? Update it with `vibe-rpc notch install`): %w", err)
	}
	var reply ControlReply
	if err := json.Unmarshal(line, &reply); err != nil {
		return ControlReply{}, fmt.Errorf("VibeNotch sent an unexpected reply: %q", strings.TrimSpace(string(line)))
	}
	return reply, nil
}
