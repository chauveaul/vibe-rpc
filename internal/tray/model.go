// Package tray is VibeNotch on Windows: an icon in the notification area that
// shows whether an agent is working or waiting on you, a menu to pause, open
// the dashboard or turn it off, and toast notifications for permission
// prompts, questions, finished turns and usage limits.
//
// It runs as `vibe-rpc notch-tray`, which `vibe-rpc notch` and the daemon
// start on Windows (see internal/notch). Everything it shows comes from
// server.BuildNotchFeed, the same snapshot `vibe-rpc notch-feed` streams to
// the macOS and Linux apps, built in-process once a second.
//
// This file and toasts.go hold the logic that turns a feed into what the tray
// shows; they build on every OS so they can be tested anywhere. The Win32 side
// is in tray_windows.go.
package tray

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/server"
)

// State is what the tray icon shows.
type State string

const (
	Idle    State = "idle"
	Working State = "working"
	Waiting State = "waiting" // a permission prompt or question needs you
	Paused  State = "paused"
)

// View is the icon and tooltip for one feed snapshot.
type View struct {
	State   State
	Tooltip string
}

// maxTooltip is the room in NOTIFYICONDATA's szTip: 128 UTF-16 units,
// including the terminating NUL.
const maxTooltip = 127

// StateOf picks the icon for a feed. A waiting prompt wins over everything,
// pause included, because it's the one thing you need to act on.
func StateOf(f server.NotchFeed) State {
	switch {
	case len(f.Attention) > 0:
		return Waiting
	case f.Paused:
		return Paused
	case f.Status == "notification":
		return Waiting
	case f.Active:
		return Working
	}
	return Idle
}

// Summarize builds the icon state and tooltip for a feed.
func Summarize(f server.NotchFeed, now time.Time) View {
	st := StateOf(f)
	var lines []string
	switch st {
	case Waiting:
		lines = append(lines, "vibe-rpc · Waiting on you")
		if len(f.Attention) > 0 {
			a := f.Attention[0]
			lines = append(lines, joinNonEmpty(" · ", config.AgentName(a.Source), a.Project))
			lines = append(lines, a.Text)
		} else {
			lines = append(lines, activeLine(f, now))
		}
	case Paused:
		head := "vibe-rpc · Paused"
		if f.PausedUntil > 0 {
			head += " until " + time.UnixMilli(f.PausedUntil).In(now.Location()).Format("15:04")
		}
		lines = append(lines, head)
	case Working:
		label := f.StatusLabel
		if label == "" {
			label = "Working"
		}
		lines = append(lines, "vibe-rpc · "+label, activeLine(f, now))
	default:
		lines = append(lines, "vibe-rpc · Idle")
	}
	if !f.DaemonUp {
		lines = append(lines, "Daemon stopped (run vibe-rpc start)")
	} else if f.Today.ActiveMs > 0 {
		lines = append(lines, todayLine(f.Today.Hours, f.Today.Prompts))
	}
	return View{State: st, Tooltip: fitTooltip(lines)}
}

// activeLine names the agent, project and how long the session has run:
// "Claude Code · vibe-rpc · 12m".
func activeLine(f server.NotchFeed, now time.Time) string {
	agent := config.AgentName(f.Source)
	if f.Status == "dual" || (f.Antigravity && f.Claude) {
		agent = "Antigravity + Claude Code"
	}
	timer := ""
	if f.SessionStart > 0 {
		timer = Elapsed(now.Sub(time.UnixMilli(f.SessionStart)))
	}
	return joinNonEmpty(" · ", agent, f.Project, timer)
}

func todayLine(hours string, prompts int) string {
	s := "Today " + hours
	switch prompts {
	case 0:
	case 1:
		s += " · 1 prompt"
	default:
		s += fmt.Sprintf(" · %d prompts", prompts)
	}
	return s
}

// Elapsed is a session timer: "45s", "12m", "1h 05m".
func Elapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d / time.Second)
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm", s/60)
	}
	return fmt.Sprintf("%dh %02dm", s/3600, (s%3600)/60)
}

// fitTooltip joins lines and trims the result to what Windows shows, cutting
// whole lines first so the status line always survives.
func fitTooltip(lines []string) string {
	var kept []string
	for _, l := range lines {
		l = strings.TrimSpace(strings.ReplaceAll(l, "\n", " "))
		if l != "" {
			kept = append(kept, l)
		}
	}
	for len(kept) > 1 && utf16Len(strings.Join(kept, "\n")) > maxTooltip {
		kept = kept[:len(kept)-1]
	}
	s := strings.Join(kept, "\n")
	if utf16Len(s) <= maxTooltip {
		return s
	}
	return truncateUTF16(s, maxTooltip)
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// truncateUTF16 shortens s to at most n UTF-16 units, ending in "…".
func truncateUTF16(s string, n int) string {
	if utf16Len(s) <= n {
		return s
	}
	var b strings.Builder
	used := 1 // the ellipsis
	for _, r := range s {
		w := len(utf16.Encode([]rune{r}))
		if used+w > n {
			break
		}
		b.WriteRune(r)
		used += w
	}
	return strings.TrimRight(b.String(), " ·") + "…"
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

// Action is what a menu item does.
type Action string

const (
	ActionNone      Action = ""
	ActionPause     Action = "pause"  // vibe-rpc pause 30m
	ActionResume    Action = "resume" // vibe-rpc pause off
	ActionDashboard Action = "dashboard"
	ActionSettings  Action = "settings"
	ActionTurnOff   Action = "off" // vibe-rpc notch off
)

// MenuItem is one row of the tray menu. Rows without an action are greyed
// out status text; Separator rows are dividers.
type MenuItem struct {
	Label     string
	Action    Action
	Separator bool
}

// Menu is the tray's right-click menu for a feed: a status line or two, then
// the same buttons as the macOS and Linux panels.
func Menu(f server.NotchFeed, now time.Time) []MenuItem {
	var items []MenuItem
	for _, l := range strings.Split(Summarize(f, now).Tooltip, "\n") {
		items = append(items, MenuItem{Label: truncateUTF16(l, 80)})
	}
	if n := len(f.Attention); n > 1 {
		items = append(items, MenuItem{Label: fmt.Sprintf("%d prompts waiting", n)})
	}
	items = append(items, MenuItem{Separator: true})
	if f.Paused {
		items = append(items, MenuItem{Label: "Resume", Action: ActionResume})
	} else {
		items = append(items, MenuItem{Label: "Pause 30m", Action: ActionPause})
	}
	items = append(items,
		MenuItem{Label: "Dashboard", Action: ActionDashboard},
		MenuItem{Label: "Settings", Action: ActionSettings},
		MenuItem{Separator: true},
		MenuItem{Label: "Turn off", Action: ActionTurnOff},
	)
	return items
}

// Command is the vibe-rpc subcommand an action runs. The tray runs them as
// child processes, like the Linux panel does, so they behave exactly as from
// a terminal (`serve` keeps the dashboard up after the menu closes).
func (a Action) Command() []string {
	switch a {
	case ActionPause:
		return []string{"pause", "30m"}
	case ActionResume:
		return []string{"pause", "off"}
	case ActionDashboard:
		return []string{"serve"}
	case ActionSettings:
		return []string{"settings"}
	case ActionTurnOff:
		return []string{"notch", "off"}
	}
	return nil
}
