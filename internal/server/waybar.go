package server

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// WaybarModule is one update for a waybar (or noren) `custom` module with
// `"return-type": "json"`. See waybar-custom(5).
type WaybarModule struct {
	Text       string   `json:"text"`
	Tooltip    string   `json:"tooltip"`
	Class      []string `json:"class"`
	Alt        string   `json:"alt"`
	Percentage int      `json:"percentage"`
}

// BuildWaybar turns a notch feed into a waybar module update. text, when
// non-empty, replaces the default text (a filled `--template`). An empty Text
// makes waybar and noren hide the module, which is what happens while no agent
// is active.
func BuildWaybar(f NotchFeed, text string, now time.Time) WaybarModule {
	m := WaybarModule{Alt: f.Source, Class: []string{}}
	status := waybarStatus(f)
	m.Class = append(m.Class, status, f.Source)

	m.Percentage = maxLimitPct(f.Usage)
	switch {
	case m.Percentage >= 100:
		m.Class = append(m.Class, "limit-reached")
	case m.Percentage >= 90:
		m.Class = append(m.Class, "limit-high")
	}

	m.Text = text
	if m.Text == "" {
		m.Text = waybarText(f, status, now)
	}
	m.Tooltip = waybarTooltip(f)
	return m
}

// waybarStatus is the module's state class: attention, paused, working,
// thinking, compacting, waiting, shipped, dual or idle.
func waybarStatus(f NotchFeed) string {
	switch {
	case len(f.Attention) > 0:
		return "attention"
	case f.Paused:
		return "paused"
	case !f.Active:
		return "idle"
	}
	switch f.Status {
	case "notification":
		return "waiting"
	case "trigger":
		return "working"
	case "working", "thinking", "compacting", "shipped", "dual":
		return f.Status
	}
	return "idle"
}

func waybarText(f NotchFeed, status string, now time.Time) string {
	switch status {
	case "idle":
		return ""
	case "paused":
		return "paused"
	case "attention":
		a := f.Attention[0]
		label := agentLabel(a.Source) + " needs you"
		if n := len(f.Attention); n > 1 {
			label += fmt.Sprintf(" (+%d)", n-1)
		}
		return label
	}
	parts := []string{}
	if f.Project != "" {
		parts = append(parts, f.Project)
	}
	if f.SessionStart > 0 {
		parts = append(parts, shortElapsed(now.Sub(time.UnixMilli(f.SessionStart))))
	}
	if len(parts) == 0 {
		return agentLabel(f.Source)
	}
	return strings.Join(parts, " · ")
}

func waybarTooltip(f NotchFeed) string {
	var b strings.Builder
	head := f.AppName
	if f.StatusLabel != "" {
		head += " · " + f.StatusLabel
	}
	b.WriteString(head)
	for _, line := range []string{f.Details, f.State} {
		if line != "" {
			b.WriteString("\n" + line)
		}
	}
	for _, a := range f.Attention {
		fmt.Fprintf(&b, "\n%s: %s", agentLabel(a.Source), a.Text)
	}
	t := f.Today
	fmt.Fprintf(&b, "\n\nToday %s · %s tokens · %s", t.Hours, t.Tokens, t.Cost)
	if t.Streak > 0 {
		fmt.Fprintf(&b, " · %d-day streak", t.Streak)
	}
	if line := limitLine("Claude", f.Usage.Claude.Source, f.Usage.Claude.Session, f.Usage.Claude.Week); line != "" {
		b.WriteString("\n" + line)
	}
	if line := limitLine("Antigravity", f.Usage.Antigravity.Source, f.Usage.Antigravity.Session, f.Usage.Antigravity.Week); line != "" {
		b.WriteString("\n" + line)
	}
	// waybar parses tooltips as Pango markup.
	return pangoEscape(b.String())
}

func limitLine(agent, source string, session, week *usageWindow) string {
	if source != "statusline" || (session == nil && week == nil) {
		return ""
	}
	parts := []string{}
	if session != nil {
		parts = append(parts, fmt.Sprintf("5h %d%%", pct(session.Pct)))
	}
	if week != nil {
		parts = append(parts, fmt.Sprintf("7d %d%%", pct(week.Pct)))
	}
	return agent + " " + strings.Join(parts, " · ")
}

// maxLimitPct is the fullest recorded usage-limit window, 0–100+.
func maxLimitPct(u notchUsage) int {
	best := 0
	consider := func(source string, ws ...*usageWindow) {
		if source != "statusline" {
			return
		}
		for _, w := range ws {
			if w != nil && pct(w.Pct) > best {
				best = pct(w.Pct)
			}
		}
	}
	consider(u.Claude.Source, u.Claude.Session, u.Claude.Week)
	consider(u.Antigravity.Source, u.Antigravity.Session, u.Antigravity.Week)
	return best
}

func pct(f float64) int { return int(math.Round(f * 100)) }

// shortElapsed is "45s", "12m" or "1h 03m": minute resolution past a minute,
// so a --watch stream only prints once a minute while nothing else changes.
func shortElapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm", s/60)
	}
	return fmt.Sprintf("%dh %02dm", s/3600, (s%3600)/60)
}

func agentLabel(source string) string {
	switch source {
	case "claude":
		return "Claude Code"
	case "opencode":
		return "OpenCode"
	case "codex":
		return "Codex"
	case "copilot":
		return "Copilot"
	case "jcode":
		return "jcode"
	}
	return "Antigravity"
}

var pangoReplacer = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func pangoEscape(s string) string { return pangoReplacer.Replace(s) }
