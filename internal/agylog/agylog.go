// Package agylog reads the Antigravity CLI's own log to tell when it is really
// asking the user to confirm a tool call.
//
// Antigravity's hooks have no permission event, and PreToolUse fires before
// the CLI decides whether a call needs the user: in auto mode a safety
// classifier runs first (it can take several seconds), and most commands then
// run without asking. The CLI logs the decision, though:
//
//	I1210 23:09:25.254624  1665 tool_confirmation_manager.go:237] Surfacing tool confirmation: "Bash" at step 95
//	I1210 23:09:26.382015   202 input_loop.go:821] Responding to tool confirmation: convID=e77a…, stepIdx=95, approved=true, …
//	I1210 23:09:26.382200 12130 server.go:2854] Tool confirmation for conversation e77a… step 95 (… approved=true)
//
// So a call is waiting on the user from its "Surfacing" line until the
// matching answer. The desktop app keeps no such log; for its sessions
// Pending reports known=false.
package agylog

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// Dir is where the Antigravity CLI writes one cli-<start>.log per process.
func Dir() string { return filepath.Join(paths.GeminiHome(), "antigravity-cli", "log") }

const (
	// tailBytes is how much of a log is read to find the current call's
	// confirmation; it only needs the last few minutes.
	tailBytes = 512 << 10
	// ownerBytes is how much of a log is searched for a conversation ID.
	ownerBytes = 16 << 20
	// recheckOwner is how long "no CLI log mentions this conversation" is
	// trusted before looking again (a resumed conversation can move to a
	// new CLI process).
	recheckOwner = 10 * time.Second
	// maxLogAge skips logs of CLI processes that are long gone.
	maxLogAge = 24 * time.Hour
)

var (
	surfacingRe = regexp.MustCompile(`Surfacing tool confirmation: .* at step (\d+)`)
	lineTimeRe  = regexp.MustCompile(`^[IWEF](\d{2})(\d{2}) (\d{2}):(\d{2}):(\d{2})\.(\d{6}) `)
)

type owner struct {
	path      string
	checkedAt time.Time
}

var (
	mu     sync.Mutex
	owners = map[string]owner{}
)

// Pending reports whether the Antigravity CLI running conversation convID is
// showing a tool confirmation that it surfaced after toolStart and that hasn't
// been answered, and when it surfaced it. known is false when no CLI log
// belongs to the conversation (the desktop app, or an older CLI), so the
// caller can fall back to its own heuristic.
func Pending(convID string, toolStart, now time.Time) (waiting bool, since time.Time, known bool) {
	return pendingIn(Dir(), convID, toolStart, now)
}

func pendingIn(dir, convID string, toolStart, now time.Time) (bool, time.Time, bool) {
	if convID == "" {
		return false, time.Time{}, false
	}
	path := ownerLog(dir, convID, now)
	if path == "" {
		return false, time.Time{}, false
	}
	b, err := readTail(path, tailBytes)
	if err != nil {
		return false, time.Time{}, false
	}
	waiting, since := scan(b, convID, toolStart, now)
	return waiting, since, true
}

// ownerLog returns the newest recent CLI log that mentions convID, or "".
func ownerLog(dir, convID string, now time.Time) string {
	mu.Lock()
	o, ok := owners[convID]
	mu.Unlock()
	if ok && now.Sub(o.checkedAt) < recheckOwner {
		return o.path
	}
	path := findOwner(dir, convID, now)
	mu.Lock()
	owners[convID] = owner{path: path, checkedAt: now}
	mu.Unlock()
	return path
}

func findOwner(dir, convID string, now time.Time) string {
	matches, _ := filepath.Glob(filepath.Join(dir, "cli-*.log"))
	type logFile struct {
		path string
		mod  time.Time
	}
	var logs []logFile
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && now.Sub(fi.ModTime()) < maxLogAge {
			logs = append(logs, logFile{m, fi.ModTime()})
		}
	}
	sort.Slice(logs, func(i, j int) bool { return logs[i].mod.After(logs[j].mod) })
	id := []byte(convID)
	for _, l := range logs {
		if b, err := readTail(l.path, ownerBytes); err == nil && bytes.Contains(b, id) {
			return l.path
		}
	}
	return ""
}

func readTail(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	off := fi.Size() - n
	if off < 0 {
		off = 0
	}
	b := make([]byte, fi.Size()-off)
	if _, err := f.ReadAt(b, off); err != nil {
		return nil, err
	}
	if off > 0 { // drop the partial first line
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:]
		}
	}
	return b, nil
}

// scan finds the last confirmation surfaced at or after toolStart (less a
// second of clock slack) and whether convID answered it since.
func scan(b []byte, convID string, toolStart, now time.Time) (bool, time.Time) {
	from := toolStart.Add(-time.Second)
	step := ""
	var since time.Time
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.Contains(line, "onfirmation") {
			continue
		}
		ts, ok := lineTime(line, now)
		if !ok || ts.Before(from) {
			continue
		}
		if m := surfacingRe.FindStringSubmatch(line); m != nil {
			step, since = m[1], ts
			continue
		}
		if step != "" && answers(line, convID, step) {
			step = ""
		}
	}
	return step != "", since
}

// answers reports whether line is convID's answer to the confirmation at step.
func answers(line, convID, step string) bool {
	return strings.Contains(line, "Responding to tool confirmation: convID="+convID+", stepIdx="+step+",") ||
		strings.Contains(line, "Tool confirmation for conversation "+convID+" step "+step+" ")
}

// lineTime parses a glog header ("I1210 23:09:25.254624", local time, no
// year), taking the year that puts it closest before now.
func lineTime(line string, now time.Time) (time.Time, bool) {
	m := lineTimeRe.FindStringSubmatch(line)
	if m == nil {
		return time.Time{}, false
	}
	n := make([]int, 6)
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	t := time.Date(now.Year(), time.Month(n[0]), n[1], n[2], n[3], n[4], n[5]*1000, now.Location())
	if t.After(now.Add(24 * time.Hour)) { // December's log read in January
		t = t.AddDate(-1, 0, 0)
	}
	return t, true
}
