// Package decide carries an Allow / Deny answer for a pending permission
// prompt from VibeNotch to the agent hook that is waiting for it.
//
// Design: the hook that receives the permission event owns the channel. It
// listens on a fresh Unix socket named after a random request id, in a
// private directory under the state dir, and blocks until a decision arrives
// or its timeout passes. `vibe-rpc decide <id> allow|deny` (which VibeNotch
// runs) connects to that socket and sends the answer. Nothing goes through
// the daemon, so a stopped or restarting daemon can't lose or delay a
// decision, and the socket disappears with the hook process that owns it.
//
// Security model (see docs/src/notch-decisions.md):
//   - other local users: the directory is 0700 and must be owned by us (no
//     symlinks), the socket is 0600, and both ends check the peer's UID with
//     LOCAL_PEERCRED (macOS) / SO_PEERCRED (Linux). Where peer credentials
//     aren't available (Windows), Listen fails and the agent asks as usual.
//   - other processes of the same user: they can already type into the
//     terminal or edit the agent's settings, so they are inside the trust
//     boundary; the 128-bit id only stops blind guessing and mix-ups.
//   - replay: an id is used once. The first well-formed answer ends the wait,
//     the socket is removed, and a later send finds nothing to connect to.
//   - timeouts and errors: they always mean "no decision", so the agent shows
//     its own prompt. Nothing here ever allows by default.
package decide

import (
	"bufio"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// Decision is the user's answer.
type Decision string

const (
	Allow Decision = "allow"
	Deny  Decision = "deny"
)

// ParseDecision accepts "allow" or "deny" (any case).
func ParseDecision(s string) (Decision, bool) {
	switch Decision(strings.ToLower(strings.TrimSpace(s))) {
	case Allow:
		return Allow, true
	case Deny:
		return Deny, true
	}
	return "", false
}

// ErrNoDecision means the wait ended without an answer (timeout or error).
var ErrNoDecision = errors.New("no decision")

// ErrExpired means there is no pending request with that id any more: it was
// answered, timed out, or never existed.
var ErrExpired = errors.New("request expired or already answered")

// idEncoding is lowercase base32 without padding: 16 random bytes become 26
// characters, short enough to keep the socket path under the 104-byte limit
// macOS puts on Unix socket paths.
var idEncoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

var idRe = regexp.MustCompile(`^[a-z2-7]{26}$`)

// NewID returns a fresh random request id.
func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return idEncoding.EncodeToString(b[:]), nil
}

// ValidID reports whether id looks like one NewID made; anything else is
// refused before it gets near a file path.
func ValidID(id string) bool { return idRe.MatchString(id) }

// Dir holds the per-request sockets.
func Dir() string { return filepath.Join(paths.StateDir(), "decide") }

// SocketPath is where the hook waiting on id listens.
func SocketPath(id string) string { return filepath.Join(Dir(), id+".sock") }

// maxSocketPath stays under sun_path on both macOS (104) and Linux (108).
const maxSocketPath = 100

// staleAfter removes sockets left behind by a hook that was killed before it
// could clean up; no wait lasts anywhere near this long.
const staleAfter = 10 * time.Minute

// ensureDir creates Dir() 0700 and refuses to use it unless it is a real
// directory (not a symlink) owned by us with no group or other access. The
// state dir may live in a shared /tmp, where another user could create it
// first.
func ensureDir() (string, error) {
	dir := Dir()
	if err := paths.EnsurePrivateDir(dir); err != nil {
		return "", err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%s is not a directory", dir)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s is accessible to other users", dir)
	}
	if !ownedByMe(fi) {
		return "", fmt.Errorf("%s is owned by another user", dir)
	}
	return dir, nil
}

// sweepStale removes sockets older than staleAfter.
func sweepStale(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sock") {
			continue
		}
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > staleAfter {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// Pending is a request waiting for its answer.
type Pending struct {
	ID   string
	ln   *net.UnixListener
	path string
}

// Listen opens the socket for a new request. Callers must Close it.
func Listen() (*Pending, error) {
	if !peerCredSupported {
		return nil, errors.New("peer credentials aren't available on this platform")
	}
	dir, err := ensureDir()
	if err != nil {
		return nil, err
	}
	sweepStale(dir, time.Now())
	id, err := NewID()
	if err != nil {
		return nil, err
	}
	p := SocketPath(id)
	if len(p) > maxSocketPath {
		return nil, fmt.Errorf("socket path too long (%d bytes): set VIBE_RPC_STATE_DIR to a shorter directory", len(p))
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: p, Net: "unix"})
	if err != nil {
		return nil, err
	}
	// The directory already keeps other users out; 0600 is a second fence.
	_ = os.Chmod(p, 0o600)
	ln.SetUnlinkOnClose(true)
	return &Pending{ID: id, ln: ln, path: p}, nil
}

// Close stops listening and removes the socket. Safe to call twice.
func (p *Pending) Close() {
	if p == nil || p.ln == nil {
		return
	}
	_ = p.ln.Close()
	_ = os.Remove(p.path)
}

// Wait blocks until a valid answer arrives or timeout passes. Connections
// from another UID, or that don't name this request's id, are refused and
// the wait goes on. Every way out other than a valid answer is ErrNoDecision.
func (p *Pending) Wait(timeout time.Duration) (Decision, error) {
	deadline := time.Now().Add(timeout)
	if err := p.ln.SetDeadline(deadline); err != nil {
		return "", ErrNoDecision
	}
	for {
		conn, err := p.ln.AcceptUnix()
		if err != nil {
			return "", ErrNoDecision
		}
		if d, ok := p.serve(conn); ok {
			return d, nil
		}
		if time.Now().After(deadline) {
			return "", ErrNoDecision
		}
	}
}

// serve reads one "<id> <allow|deny>" line from conn and answers "ok" when
// it is accepted.
func (p *Pending) serve(conn *net.UnixConn) (Decision, bool) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	uid, err := peerUID(conn)
	if err != nil || uid != os.Getuid() {
		_, _ = conn.Write([]byte("refused\n"))
		return "", false
	}
	line, err := bufio.NewReader(&limitedReader{r: conn, n: 128}).ReadString('\n')
	if err != nil {
		return "", false
	}
	fields := strings.Fields(line)
	if len(fields) != 2 || subtle.ConstantTimeCompare([]byte(fields[0]), []byte(p.ID)) != 1 {
		_, _ = conn.Write([]byte("refused\n"))
		return "", false
	}
	d, ok := ParseDecision(fields[1])
	if !ok {
		_, _ = conn.Write([]byte("refused\n"))
		return "", false
	}
	_, _ = conn.Write([]byte("ok\n"))
	return d, true
}

// limitedReader caps how much a peer can make us read.
type limitedReader struct {
	r interface{ Read([]byte) (int, error) }
	n int
}

func (l *limitedReader) Read(b []byte) (int, error) {
	if l.n <= 0 {
		return 0, errors.New("line too long")
	}
	if len(b) > l.n {
		b = b[:l.n]
	}
	n, err := l.r.Read(b)
	l.n -= n
	return n, err
}

// Send delivers a decision to the hook waiting on id. It returns ErrExpired
// when nothing is waiting any more.
func Send(id string, d Decision) error {
	if !ValidID(id) {
		return errors.New("invalid request id")
	}
	if d != Allow && d != Deny {
		return errors.New("decision must be allow or deny")
	}
	if !peerCredSupported {
		return errors.New("peer credentials aren't available on this platform")
	}
	if _, err := ensureDir(); err != nil {
		return err
	}
	conn, err := net.DialTimeout("unix", SocketPath(id), 2*time.Second)
	if err != nil {
		return ErrExpired
	}
	uc := conn.(*net.UnixConn)
	defer uc.Close()
	_ = uc.SetDeadline(time.Now().Add(3 * time.Second))
	// Only hand the answer to a listener running as us.
	if uid, err := peerUID(uc); err != nil || uid != os.Getuid() {
		return errors.New("the waiting socket belongs to another user")
	}
	if _, err := fmt.Fprintf(uc, "%s %s\n", id, d); err != nil {
		return ErrExpired
	}
	reply, err := bufio.NewReader(&limitedReader{r: uc, n: 32}).ReadString('\n')
	if err != nil {
		return ErrExpired
	}
	if strings.TrimSpace(reply) != "ok" {
		return errors.New("the waiting hook refused the decision")
	}
	return nil
}

// LogEntry is one line of the local decision log. It names the tool but not
// the command or file, so the log never holds more than the alert showed.
type LogEntry struct {
	At      int64  `json:"at"` // unix ms
	ID      string `json:"id"`
	Source  string `json:"source"`
	Session string `json:"session,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Outcome string `json:"outcome"` // allow | deny | timeout | error
	Error   string `json:"error,omitempty"`
}

// LogPath is the decision log in the state dir.
func LogPath() string { return filepath.Join(paths.StateDir(), "decisions.jsonl") }

// Log appends e to the decision log (0600, rotated at 1 MB). Best effort.
func Log(e LogEntry) {
	p := LogPath()
	if err := paths.EnsurePrivateDir(filepath.Dir(p)); err != nil {
		return
	}
	if info, err := os.Stat(p); err == nil && info.Size() > 1<<20 {
		_ = os.Rename(p, p+".1")
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
}
