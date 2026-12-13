package tray

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/server"
)

// The toast rules mirror VibeNotch's banners on macOS (NotchController.swift)
// and Linux (vibenotch.py), so every platform alerts on the same events:
//
//   - a permission prompt or question: once per prompt (each new prompt has a
//     new id), forgotten once it's answered;
//   - a finished turn: once, only while it's fresh (under 20 seconds old);
//   - a usage window crossing 90%, 95% or 100%: once per threshold per reset
//     cycle, remembered across restarts;
//   - a used window resetting: once per reset, remembered across restarts.
//
// The feed already leaves out finished turns and limit resets when they're
// turned off in Settings (notch.finishAlerts, notch.limitResetAlerts).

// ToastKind says what a toast is about.
type ToastKind string

const (
	ToastAttention  ToastKind = "attention"
	ToastFinished   ToastKind = "finished"
	ToastLimit      ToastKind = "limit"
	ToastLimitReset ToastKind = "limitReset"
)

// Toast is one notification to show.
type Toast struct {
	ID    string
	Kind  ToastKind
	Title string
	Body  string
}

// Warning reports whether the toast wants the warning icon rather than the
// info one: something needs you, or you're running out of usage.
func (t Toast) Warning() bool { return t.Kind == ToastAttention || t.Kind == ToastLimit }

// Room in NOTIFYICONDATA's szInfoTitle (64) and szInfo (256), minus the NUL.
const (
	maxToastTitle = 63
	maxToastBody  = 255
)

const (
	// finishedFreshFor skips finished turns that happened before the tray
	// started (the feed keeps them for a minute), as the macOS app does.
	finishedFreshFor = 20 * time.Second
	// resetDrift treats reset timestamps this close as the same reset: the
	// agents report them with a little jitter.
	resetDrift = 2 * time.Minute
	// maxSeen bounds the finished-turn ids kept in memory.
	maxSeen = 200
)

// memory is what the planner keeps across restarts, like the macOS app's
// UserDefaults, so an upgrade or reboot doesn't repeat limit alerts.
type memory struct {
	// Highest threshold (90/95/100) already shown per "<window>:<resetsAt>".
	NotifiedLimitTiers map[string]int `json:"notifiedLimitTiers"`
	// Last reset shown per window ("claude-5h", "agy-gemini-7d", …), unix ms.
	NotifiedLimitResets map[string]int64 `json:"notifiedLimitResets"`
}

// Planner decides which feed changes deserve a toast and makes sure each
// event is shown once.
type Planner struct {
	// IsFront reports whether the app with this pid is in the foreground;
	// prompts and finished turns there are already in view, so they're
	// skipped. Nil means never.
	IsFront func(pid int32) bool

	path          string // where memory persists; "" keeps it in memory only
	mem           memory
	seenAttention map[string]bool
	seenFinished  map[string]bool
}

// MemoryPath is where the tray remembers which limit alerts it has shown.
func MemoryPath() string { return filepath.Join(paths.StateDir(), "vibenotch-tray.json") }

// NewPlanner returns a planner that remembers limit alerts in the file at
// path (none when path is "").
func NewPlanner(path string) *Planner {
	p := &Planner{path: path, seenAttention: map[string]bool{}, seenFinished: map[string]bool{}}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &p.mem)
		}
	}
	if p.mem.NotifiedLimitTiers == nil {
		p.mem.NotifiedLimitTiers = map[string]int{}
	}
	if p.mem.NotifiedLimitResets == nil {
		p.mem.NotifiedLimitResets = map[string]int64{}
	}
	return p
}

// Plan returns the toasts a new feed snapshot calls for, most urgent first.
func (p *Planner) Plan(f server.NotchFeed, now time.Time) []Toast {
	var out []Toast
	out = append(out, p.attention(f)...)
	out = append(out, p.finished(f, now)...)
	limitToasts, changedTiers := p.limits(f, now)
	resetToasts, changedResets := p.resets(f, now)
	out = append(out, limitToasts...)
	out = append(out, resetToasts...)
	if changedTiers || changedResets {
		p.save()
	}
	return out
}

func (p *Planner) front(pid int32) bool { return pid > 0 && p.IsFront != nil && p.IsFront(pid) }

func (p *Planner) attention(f server.NotchFeed) []Toast {
	var out []Toast
	live := map[string]bool{}
	for _, a := range f.Attention {
		live[a.ID] = true
		if p.seenAttention[a.ID] {
			continue
		}
		p.seenAttention[a.ID] = true
		if p.front(a.HostAppPID) {
			continue // you're looking at it
		}
		agent := config.AgentName(a.Source)
		title := agent + " needs your permission"
		if a.Kind == "question" {
			title = agent + " has a question"
		}
		out = append(out, newToast("attention-"+a.ID, ToastAttention, title, joinNonEmpty(" · ", a.Project, a.Text)))
	}
	// Forget answered prompts, so the set stays small.
	for id := range p.seenAttention {
		if !live[id] {
			delete(p.seenAttention, id)
		}
	}
	return out
}

func (p *Planner) finished(f server.NotchFeed, now time.Time) []Toast {
	var out []Toast
	for _, fin := range f.Finished {
		if fin.ID == "" || p.seenFinished[fin.ID] {
			continue
		}
		p.seenFinished[fin.ID] = true
		if now.Sub(time.UnixMilli(fin.At)) >= finishedFreshFor || p.front(fin.HostAppPID) {
			continue
		}
		body := "Ready for your next prompt"
		if fin.Project != "" {
			body = fin.Project + " · ready for your next prompt"
		}
		if l := TurnLength(fin.TurnMs); l != "" {
			body += " (" + l + ")"
		}
		out = append(out, newToast("finished-"+fin.ID, ToastFinished, config.AgentName(fin.Source)+" finished", body))
	}
	if len(p.seenFinished) > maxSeen {
		p.seenFinished = map[string]bool{}
		for _, fin := range f.Finished {
			p.seenFinished[fin.ID] = true
		}
	}
	return out
}

// limits raises a toast when a 5-hour or weekly window crosses 90%, 95% or
// 100%, once per threshold per reset cycle.
func (p *Planner) limits(f server.NotchFeed, now time.Time) ([]Toast, bool) {
	changed := false
	nowMs := now.UnixMilli()
	// Drop cycles that have reset, so the memory file stays tiny.
	for key := range p.mem.NotifiedLimitTiers {
		if i := strings.LastIndexByte(key, ':'); i >= 0 {
			if resetMs, err := strconv.ParseInt(key[i+1:], 10, 64); err == nil && resetMs > 0 && resetMs <= nowMs {
				delete(p.mem.NotifiedLimitTiers, key)
				changed = true
			}
		}
	}

	type candidate struct {
		key, source, pool string
		week              bool
		window            string // "5h" | "week" | "month" | a length like "30d"
		pct               float64
		resetsAt          int64
	}
	var cands []candidate
	// The feed's limits list covers every agent (Codex, Copilot, …); feeds
	// from before it existed only have usage, which is read below.
	for _, l := range f.Limits {
		if l.NoPct {
			continue // a count with no known allowance: nothing to warn about
		}
		cands = append(cands, candidate{l.ID, l.Agent, l.Pool, l.Window == "week", l.Window, l.Pct, l.ResetsAt})
	}
	if u := f.Usage.Claude; len(f.Limits) == 0 && u.Source == "statusline" {
		if u.Session != nil {
			cands = append(cands, candidate{"claude-5h", "claude", "", false, "5h", u.Session.Pct, u.Session.ResetsAt})
		}
		if u.Week != nil {
			cands = append(cands, candidate{"claude-7d", "claude", "", true, "week", u.Week.Pct, u.Week.ResetsAt})
		}
	}
	if u := f.Usage.Antigravity; len(f.Limits) == 0 && u.Source == "statusline" {
		pool := u.Pool
		if pool == "" {
			pool = "gemini"
		}
		if u.Session != nil {
			cands = append(cands, candidate{"agy-" + pool + "-5h", "antigravity", pool, false, "5h", u.Session.Pct, u.Session.ResetsAt})
		}
		if u.Week != nil {
			cands = append(cands, candidate{"agy-" + pool + "-7d", "antigravity", pool, true, "week", u.Week.Pct, u.Week.ResetsAt})
		}
	}

	var out []Toast
	for _, c := range cands {
		pct := int(math.Round(c.pct * 100))
		cycle := fmt.Sprintf("%s:%d", c.key, c.resetsAt)
		// A window with no reset time that dropped back down starts over.
		if pct < 85 && c.resetsAt == 0 {
			if _, ok := p.mem.NotifiedLimitTiers[cycle]; ok {
				delete(p.mem.NotifiedLimitTiers, cycle)
				changed = true
			}
		}
		threshold := 0
		switch {
		case pct >= 100:
			threshold = 100
		case pct >= 95:
			threshold = 95
		case pct >= 90:
			threshold = 90
		default:
			continue
		}
		if threshold <= p.mem.NotifiedLimitTiers[cycle] {
			continue
		}
		p.mem.NotifiedLimitTiers[cycle] = threshold
		changed = true
		agent := agentShort(c.source)
		win := windowWord(c.window)
		title := fmt.Sprintf("%s %s limit at %d%%", agent, win, pct)
		if threshold >= 100 {
			title = fmt.Sprintf("%s %s limit reached", agent, win)
		}
		body := limitBody(c.pool, c.week, c.resetsAt, now)
		if c.window != "5h" && c.window != "week" {
			body = longWindowBody(c.window, c.resetsAt, now)
		}
		out = append(out, newToast(fmt.Sprintf("%s:%d", cycle, threshold), ToastLimit, title, body))
	}
	return out, changed
}

// resets raises a toast when a used window resets, once per reset.
func (p *Planner) resets(f server.NotchFeed, now time.Time) ([]Toast, bool) {
	changed := false
	var out []Toast
	for _, r := range f.LimitResets {
		key := LimitWindowKey(r.Source, r.Pool, r.Window)
		prev := p.mem.NotifiedLimitResets[key]
		if r.ResetAt <= prev || absMs(r.ResetAt-prev) <= resetDrift.Milliseconds() {
			continue
		}
		p.mem.NotifiedLimitResets[key] = r.ResetAt
		changed = true
		win := "5h"
		if r.Window == "7d" {
			win = "weekly"
		}
		out = append(out, newToast("reset-"+r.ID, ToastLimitReset,
			fmt.Sprintf("%s %s limit reset", agentShort(r.Source), win),
			resetBody(r.Source, r.Pool, r.Window, r.ResetAt, now)))
	}
	return out, changed
}

func (p *Planner) save() {
	if p.path == "" {
		return
	}
	b, err := json.Marshal(p.mem)
	if err != nil {
		return
	}
	_ = paths.EnsurePrivateDir(filepath.Dir(p.path))
	_ = paths.WriteFileAtomic(p.path, b, 0o600)
}

// LimitWindowKey names a usage window the way the macOS app does:
// "claude-5h", "agy-gemini-7d", "agy-3p-5h".
func LimitWindowKey(source, pool, window string) string {
	if source == "claude" {
		return "claude-" + window
	}
	if pool == "" {
		pool = "gemini"
	}
	return "agy-" + pool + "-" + window
}

// agentShort is the agent name the limit alerts use.
func agentShort(source string) string {
	switch source {
	case "claude":
		return "Claude"
	case "codex":
		return "Codex"
	case "copilot":
		return "Copilot"
	case "opencode":
		return "OpenCode"
	case "jcode":
		return "jcode"
	}
	return "Antigravity"
}

// windowWord names a limit window in a toast title: "5h", "weekly",
// "monthly", else the length as the feed gives it ("30d").
func windowWord(window string) string {
	switch window {
	case "week":
		return "weekly"
	case "month":
		return "monthly"
	}
	return window
}

// longWindowBody is limitBody for windows longer than a week (Codex's free
// plan, Copilot's month): the reset is days away, so give the date.
func longWindowBody(window string, resetsAt int64, now time.Time) string {
	prefix := "Monthly"
	if window != "month" {
		prefix = window + " window"
	}
	if resetsAt <= 0 {
		return prefix
	}
	return prefix + " · resets " + time.UnixMilli(resetsAt).In(now.Location()).Format("Jan 2")
}

func poolName(pool string) string {
	if pool == "3p" {
		return "3P"
	}
	return "Gemini"
}

// limitBody says which window it is and when it resets: "5-hour window ·
// resets in 1h 20m", "Gemini weekly · resets Mon".
func limitBody(pool string, week bool, resetsAt int64, now time.Time) string {
	prefix := "5-hour window"
	switch {
	case pool != "" && week:
		prefix = poolName(pool) + " weekly"
	case pool != "":
		prefix = poolName(pool) + " pool"
	case week:
		prefix = "Weekly"
	}
	if resetsAt <= 0 {
		return prefix
	}
	at := time.UnixMilli(resetsAt).In(now.Location())
	if week {
		if sameDay(at, now) {
			return prefix + " · resets " + at.Format("15:04")
		}
		return prefix + " · resets " + at.Format("Mon")
	}
	left := at.Sub(now)
	if left < 0 {
		left = 0
	}
	h, m := int(left.Hours()), int(left.Minutes())%60
	if h > 0 {
		return fmt.Sprintf("%s · resets in %dh %dm", prefix, h, m)
	}
	return fmt.Sprintf("%s · resets in %dm", prefix, m)
}

// resetBody: "5-hour window · ready to use" when it just happened, else when
// it did ("Gemini weekly · reset Mon 09:00").
func resetBody(source, pool, window string, resetAt int64, now time.Time) string {
	week := window == "7d"
	prefix := "5-hour window"
	switch {
	case source != "claude" && pool != "" && week:
		prefix = poolName(pool) + " weekly"
	case source != "claude" && pool != "":
		prefix = poolName(pool) + " pool"
	case week:
		prefix = "Weekly window"
	}
	if resetAt <= 0 || now.Sub(time.UnixMilli(resetAt)) < 2*time.Minute {
		return prefix + " · ready to use"
	}
	at := time.UnixMilli(resetAt).In(now.Location())
	if sameDay(at, now) {
		return prefix + " · reset " + at.Format("15:04")
	}
	return prefix + " · reset " + at.Format("Mon 15:04")
}

// TurnLength is how long a finished turn took: "45s", "2m 14s", "1h 3m";
// "" when unknown.
func TurnLength(ms int64) string {
	s := ms / 1000
	switch {
	case s <= 0:
		return ""
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm %ds", s/60, s%60)
	}
	return fmt.Sprintf("%dh %dm", s/3600, (s%3600)/60)
}

func newToast(id string, kind ToastKind, title, body string) Toast {
	return Toast{ID: id, Kind: kind, Title: truncateUTF16(title, maxToastTitle), Body: truncateUTF16(body, maxToastBody)}
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func absMs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
