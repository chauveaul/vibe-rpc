package limits

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/detect"
)

// Codex CLI has no status line hook, but every event_msg token_count record it
// writes to its session log ($CODEX_HOME/sessions/YYYY/MM/DD/rollout-*.jsonl)
// carries the account's rate limits as the server last reported them:
//
//	rate_limits.primary.{used_percent,window_minutes,resets_at}
//	rate_limits.secondary.{…}
//
// Which windows exist depends on the plan: Plus/Pro get a 5-hour primary and
// a weekly secondary window, the free plan a single 30-day one. Older Codex
// versions wrote resets_in_seconds instead of resets_at, and the oldest a
// flat primary_used_percent / primary_window_minutes form; all three parse.

// CodexWindow is one Codex rate-limit window.
type CodexWindow struct {
	Window
	Minutes int `json:"minutes"` // window length, e.g. 300 (5h), 10080 (week), 43200 (30 days)
}

// Codex is the newest rate-limit snapshot found in Codex's session logs.
type Codex struct {
	Primary   *CodexWindow `json:"primary,omitempty"`
	Secondary *CodexWindow `json:"secondary,omitempty"`
	PlanType  string       `json:"planType,omitempty"` // "plus", "pro", "free", …
	UpdatedAt int64        `json:"updatedAt"`          // unix ms of the token_count record
}

// Windows lists the windows Codex reported, primary first.
func (c *Codex) Windows() []*CodexWindow {
	if c == nil {
		return nil
	}
	var out []*CodexWindow
	for _, w := range []*CodexWindow{c.Primary, c.Secondary} {
		if w != nil {
			out = append(out, w)
		}
	}
	return out
}

type rawCodexWindow struct {
	UsedPercent     *float64 `json:"used_percent"`
	WindowMinutes   int      `json:"window_minutes"`
	ResetsAt        int64    `json:"resets_at"`
	ResetsInSeconds int64    `json:"resets_in_seconds"`
}

type rawCodexRateLimits struct {
	LimitID   string          `json:"limit_id"`
	Primary   *rawCodexWindow `json:"primary"`
	Secondary *rawCodexWindow `json:"secondary"`
	PlanType  string          `json:"plan_type"`

	// The oldest flat form.
	PrimaryUsedPercent       *float64 `json:"primary_used_percent"`
	SecondaryUsedPercent     *float64 `json:"secondary_used_percent"`
	PrimaryWindowMinutes     int      `json:"primary_window_minutes"`
	SecondaryWindowMinutes   int      `json:"secondary_window_minutes"`
	PrimaryResetsInSeconds   int64    `json:"primary_resets_in_seconds"`
	SecondaryResetsInSeconds int64    `json:"secondary_resets_in_seconds"`
}

func (r *rawCodexWindow) toWindow(eventSec int64) *CodexWindow {
	if r == nil || r.UsedPercent == nil {
		return nil
	}
	resets := r.ResetsAt
	if resets == 0 && r.ResetsInSeconds > 0 && eventSec > 0 {
		resets = eventSec + r.ResetsInSeconds
	}
	return &CodexWindow{Window: Window{UsedPct: *r.UsedPercent, ResetsAt: resets}, Minutes: r.WindowMinutes}
}

// codexLimitsLine is the slice of a rollout line that carries rate limits.
type codexLimitsLine struct {
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Payload   struct {
		Type       string              `json:"type"`
		RateLimits *rawCodexRateLimits `json:"rate_limits"`
	} `json:"payload"`
}

// parseCodexLimitsLine returns the snapshot on one rollout line, or nil.
// limitID is Codex's name for the limit ("codex" for the main one).
func parseCodexLimitsLine(line []byte) (snap *Codex, limitID string) {
	if !bytes.Contains(line, []byte(`"rate_limits"`)) || !bytes.Contains(line, []byte(`"token_count"`)) {
		return nil, ""
	}
	var ln codexLimitsLine
	if json.Unmarshal(line, &ln) != nil || ln.Type != "event_msg" || ln.Payload.Type != "token_count" || ln.Payload.RateLimits == nil {
		return nil, ""
	}
	rl := ln.Payload.RateLimits
	ms := parseRFC3339Ms(ln.Timestamp)
	sec := ms / 1000
	c := &Codex{
		Primary:   rl.Primary.toWindow(sec),
		Secondary: rl.Secondary.toWindow(sec),
		PlanType:  strings.TrimSpace(rl.PlanType),
		UpdatedAt: ms,
	}
	if c.Primary == nil && rl.PrimaryUsedPercent != nil {
		c.Primary = (&rawCodexWindow{UsedPercent: rl.PrimaryUsedPercent, WindowMinutes: rl.PrimaryWindowMinutes, ResetsInSeconds: rl.PrimaryResetsInSeconds}).toWindow(sec)
	}
	if c.Secondary == nil && rl.SecondaryUsedPercent != nil {
		c.Secondary = (&rawCodexWindow{UsedPercent: rl.SecondaryUsedPercent, WindowMinutes: rl.SecondaryWindowMinutes, ResetsInSeconds: rl.SecondaryResetsInSeconds}).toWindow(sec)
	}
	if c.Primary == nil && c.Secondary == nil {
		return nil, ""
	}
	return c, rl.LimitID
}

// isMainCodexLimit is true for Codex's account-wide limit. Newer Codex can
// also report separate limits for some models; those only stand in when the
// main one is missing.
func isMainCodexLimit(id string) bool { return id == "" || id == "codex" }

// codexTailBytes is how much of a rollout's end is read first: token_count
// records come after every turn, so the newest one is nearly always in it.
const codexTailBytes = 1 << 20

// parseCodexRolloutLimits returns the newest rate-limit snapshot in a
// rollout file, reading only its tail unless that holds none.
func parseCodexRolloutLimits(path string) *Codex {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil
	}
	var main, other *Codex
	consider := func(line []byte) {
		c, id := parseCodexLimitsLine(line)
		switch {
		case c == nil:
		case isMainCodexLimit(id):
			main = c
		default:
			other = c
		}
	}
	if fi.Size() > codexTailBytes {
		buf := make([]byte, codexTailBytes)
		if _, err := f.ReadAt(buf, fi.Size()-codexTailBytes); err == nil || err == io.EOF {
			// The first line is likely cut off; it fails to parse and is skipped.
			for _, line := range bytes.Split(buf, []byte{'\n'}) {
				consider(line)
			}
			if main != nil {
				return main
			}
		}
		main, other = nil, nil
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil
		}
	}
	r := bufio.NewReaderSize(f, 256*1024)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			consider(line)
		}
		if err != nil {
			break
		}
	}
	if main != nil {
		return main
	}
	return other
}

// codexDayDirsToCheck bounds the walk to the newest few day folders. A
// rollout lives in the folder of the day its session started, so a resumed
// session from last week still counts as long as its folder is among them.
const codexDayDirsToCheck = 7

// codexFilesToTry is how many of the newest rollouts are opened before
// giving up (sessions using an API key carry no rate limits).
const codexFilesToTry = 5

// newestCodexRollouts returns rollout files from the newest day folders under
// root (sessions/YYYY/MM/DD), most recently modified first.
func newestCodexRollouts(root string) []string {
	var days []string
	descend := func(dir string) []string {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		var names []string
		for _, e := range ents {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(names)))
		return names
	}
	for _, y := range descend(root) {
		for _, m := range descend(filepath.Join(root, y)) {
			for _, d := range descend(filepath.Join(root, y, m)) {
				days = append(days, filepath.Join(root, y, m, d))
				if len(days) >= codexDayDirsToCheck {
					goto collected
				}
			}
		}
	}
collected:
	type file struct {
		path string
		mod  time.Time
	}
	var files []file
	for _, d := range days {
		ents, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() || !strings.HasPrefix(e.Name(), "rollout-") || !strings.HasSuffix(e.Name(), ".jsonl") {
				continue
			}
			if info, err := e.Info(); err == nil {
				files = append(files, file{filepath.Join(d, e.Name()), info.ModTime()})
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.path)
	}
	return out
}

// codexCache keeps parsed snapshots by file and mtime+size, so the notch
// feed's 1s polls only re-read a rollout after Codex appends to it.
var codexCache struct {
	mu    sync.Mutex
	files map[string]codexCacheEntry
}

type codexCacheEntry struct {
	modNano int64
	size    int64
	snap    *Codex
}

func cachedCodexRolloutLimits(path string) *Codex {
	fi, err := os.Stat(path)
	if err != nil {
		return nil
	}
	key := codexCacheEntry{modNano: fi.ModTime().UnixNano(), size: fi.Size()}
	codexCache.mu.Lock()
	if e, ok := codexCache.files[path]; ok && e.modNano == key.modNano && e.size == key.size {
		codexCache.mu.Unlock()
		return e.snap
	}
	codexCache.mu.Unlock()

	key.snap = parseCodexRolloutLimits(path)
	codexCache.mu.Lock()
	if codexCache.files == nil || len(codexCache.files) > 64 {
		codexCache.files = map[string]codexCacheEntry{}
	}
	codexCache.files[path] = key
	codexCache.mu.Unlock()
	return key.snap
}

// LoadCodex returns the newest Codex rate limits found in the session logs
// under codexHome, or nil when none of the newest rollouts carry any.
func LoadCodex(codexHome string) *Codex {
	tried := 0
	for _, p := range newestCodexRollouts(filepath.Join(codexHome, "sessions")) {
		if c := cachedCodexRolloutLimits(p); c != nil {
			return c
		}
		if tried++; tried >= codexFilesToTry {
			break
		}
	}
	return nil
}

// LoadCodexFor returns Codex's rate limits when Codex is tracked.
func LoadCodexFor(cfg config.Config) *Codex {
	if !cfg.Sources.WantCodex() {
		return nil
	}
	return LoadCodex(detect.CodexHome())
}
