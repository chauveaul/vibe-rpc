package server

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/agylog"
	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/format"
	"github.com/chauveaul/vibe-rpc/internal/install"
	"github.com/chauveaul/vibe-rpc/internal/limits"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/pause"
	"github.com/chauveaul/vibe-rpc/internal/presence"
	"github.com/chauveaul/vibe-rpc/internal/pricing"
	"github.com/chauveaul/vibe-rpc/internal/privacy"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

// NotchFeed is the snapshot streamed to VibeNotch (the macOS app in
// macos/VibeNotch and the Linux one in linux/vibenotch) by `vibe-rpc
// notch-feed`, one JSON object per line. Keep field names stable: both apps
// decode them.
type NotchFeed struct {
	Version     string `json:"version"`
	Enabled     bool   `json:"enabled"` // notch.enabled; the app quits itself when false
	DaemonUp    bool   `json:"daemonUp"`
	Paused      bool   `json:"paused"`
	PausedUntil int64  `json:"pausedUntil,omitempty"` // unix ms
	// Where VibeNotch docks on Linux (macOS always uses the notch).
	Edge   string  `json:"edge"`   // top|bottom|left|right
	Offset float64 `json:"offset"` // 0–1 along the edge
	// VibeNotch's palette on macOS: auto (noren's when set up) | mono.
	Theme string `json:"theme"`
	// The screen VibeNotch uses on macOS: builtin | main | focused.
	Display string `json:"display"`
	// Hold "finished" and "limit reset" banners while a macOS Focus is on.
	QuietDuringFocus bool `json:"quietDuringFocus"`

	// The live Discord card.
	Status       string `json:"status"` // working|thinking|compacting|notification|shipped|idle|dual|stale|trigger
	StatusLabel  string `json:"statusLabel"`
	Active       bool   `json:"active"` // an agent is doing something worth a live activity
	AppName      string `json:"appName"`
	Details      string `json:"details"`
	State        string `json:"state"`
	Source       string `json:"source"` // antigravity|claude
	Model        string `json:"model"`
	Project      string `json:"project"`
	SessionStart int64  `json:"sessionStart,omitempty"` // unix ms
	GifPath      string `json:"gifPath,omitempty"`      // local file for the status art
	GifURL       string `json:"gifUrl,omitempty"`       // when the art is a remote URL
	Antigravity  bool   `json:"antigravity"`
	Claude       bool   `json:"claude"`

	Today   notchToday     `json:"today"`
	Running []notchSession `json:"running"`
	Usage   notchUsage     `json:"usage"`
	// Sessions waiting on a permission prompt or a question, newest first.
	Attention   []notchAttention  `json:"attention"`
	Finished    []notchFinished   `json:"finished"`
	LimitResets []notchLimitReset `json:"limitResets"`
}

type notchAttention struct {
	ID         string `json:"id"` // changes for every new prompt
	Source     string `json:"source"`
	Project    string `json:"project"`
	Kind       string `json:"kind"` // permission | question
	Text       string `json:"text"`
	Since      int64  `json:"since"` // unix ms
	HostApp    string `json:"hostApp,omitempty"`
	HostAppPID int32  `json:"hostAppPid,omitempty"`
	// Set when the notch can answer this prompt (Allow once / Deny, opt-in
	// via decisions.enabled): send `vibe-rpc decide <requestId> allow|deny`
	// before decideBy. Tool and Detail are exactly what the agent asked to
	// run. Optional, so older apps ignore them and keep jumping to the agent.
	Decidable bool   `json:"decidable,omitempty"`
	RequestID string `json:"requestId,omitempty"`
	Tool      string `json:"tool,omitempty"`
	Detail    string `json:"detail,omitempty"`
	DecideBy  int64  `json:"decideBy,omitempty"` // unix ms
}

// notchFinished is a turn an agent just finished, for VibeNotch's short
// "finished" banner. The ID is unique per turn, so the app shows it once.
type notchFinished struct {
	ID         string `json:"id"`
	Source     string `json:"source"`
	Project    string `json:"project"`
	At         int64  `json:"at"`     // unix ms
	TurnMs     int64  `json:"turnMs"` // 0 when the prompt time is unknown
	HostApp    string `json:"hostApp,omitempty"`
	HostAppPID int32  `json:"hostAppPid,omitempty"`
}

// notchLimitReset is a usage-limit window that reset after non-zero usage, for
// VibeNotch's short "limit reset" banner. The ID is unique per window and reset
// timestamp so the app shows it once — including after waking from sleep.
type notchLimitReset struct {
	ID      string `json:"id"`             // e.g. "claude-5h:1700000000"
	Source  string `json:"source"`         // "claude" | "antigravity"
	Pool    string `json:"pool,omitempty"` // "" for claude; "gemini" | "3p" for antigravity
	Window  string `json:"window"`         // "5h" | "7d"
	ResetAt int64  `json:"resetAt"`        // unix ms
	PrevPct int    `json:"prevPct"`        // rounded usage % before the reset
}

// notchUsage drives the usage bars. Both Claude Code and Antigravity CLI
// report real 5-hour and weekly plan limits via `vibe-rpc statusline`; if
// Antigravity CLI limits aren't set up yet, its bar falls back to active time
// in the same rolling 5-hour window.
type notchUsage struct {
	Claude      claudeUsage `json:"claude"`
	Antigravity agyUsage    `json:"antigravity"`
}

type claudeUsage struct {
	// Source: "statusline" when limits are being recorded, "setup" when
	// vibe-rpc isn't Claude Code's status line, "other" when another status
	// line is installed, "waiting" when it is but nothing arrived yet.
	Source    string       `json:"source"`
	Session   *usageWindow `json:"session,omitempty"` // 5-hour window
	Week      *usageWindow `json:"week,omitempty"`
	UpdatedAt int64        `json:"updatedAt,omitempty"` // unix ms
}

type usageWindow struct {
	Pct      float64 `json:"pct"`      // 0–1
	ResetsAt int64   `json:"resetsAt"` // unix ms
}

type agyUsage struct {
	// Source: "statusline" when real Antigravity CLI quotas are recorded,
	// "setup" / "other" / "waiting" mirroring Claude Code.
	Source         string       `json:"source"`
	Pool           string       `json:"pool,omitempty"`    // "gemini" | "3p"
	Session        *usageWindow `json:"session,omitempty"` // 5-hour window
	Week           *usageWindow `json:"week,omitempty"`    // 7-day window
	UpdatedAt      int64        `json:"updatedAt,omitempty"`
	WindowActiveMs int64        `json:"windowActiveMs"` // fallback: active in the last 5h
	WindowHours    string       `json:"windowHours"`
	Pct            float64      `json:"pct"` // fallback: share of the 5h window spent active, 0–1
}

type notchToday struct {
	Hours     string  `json:"hours"`
	ActiveMs  int64   `json:"activeMs"`
	Prompts   int     `json:"prompts"`
	Tokens    string  `json:"tokens"`
	Cost      string  `json:"cost"`
	Streak    int     `json:"streak"`
	GoalLabel string  `json:"goalLabel,omitempty"`
	GoalPct   float64 `json:"goalPct"` // 0–1, capped; 0 when no goal
	DualHours string  `json:"dualHours"`
}

type notchSession struct {
	Source     string `json:"source"`
	Project    string `json:"project"`
	Status     string `json:"status"`
	StatusText string `json:"statusText"`
	Doing      string `json:"doing,omitempty"`
	Elapsed    string `json:"elapsed,omitempty"`
	OnDiscord  bool   `json:"onDiscord"`
}

var gifExportOnce sync.Once

// gifDir holds the built-in status GIFs on disk so the notch app can animate
// them natively. Exported once per process; cheap and idempotent.
func gifDir() string {
	dir := filepath.Join(paths.DataDir(), "gifs")
	gifExportOnce.Do(func() { _, _ = ExportGifs(dir) })
	return dir
}

// BuildNotchFeed assembles one snapshot from the same sources as the web
// dashboard's live rail.
func BuildNotchFeed() NotchFeed {
	cfg, agg, st := loadLive()
	discordSt := privacy.Apply(st, cfg)
	act, _ := daemon.BuildActivity(discordSt, cfg, agg, &presence.RotationCursor{})

	f := NotchFeed{
		Version:     paths.Version,
		DaemonUp:    daemon.AlivePID() > 0,
		Status:      st.Status,
		StatusLabel: format.StatusVerbose(st.Status, format.HumanTool(st.CurrentTool), 0),
		AppName:     cfg.AppName,
		Source:      st.Source,
		Model:       format.HumanModel(st.Model),
		Antigravity: st.AntigravityActive,
		Claude:      st.ClaudeActive,
		Running:     []notchSession{},
	}
	if f.Source == "" {
		f.Source = "antigravity"
	}
	if u := pause.Until(""); !u.IsZero() {
		f.Paused, f.PausedUntil = true, u.UnixMilli()
	}
	if st.Cwd != "" {
		f.Project = filepath.Base(st.Cwd)
	}
	if st.SessionStart > 0 {
		f.SessionStart = st.SessionStart
	}
	switch st.Status {
	case "working", "thinking", "compacting", "notification", "dual", "trigger", "shipped":
		f.Active = true
	}
	if act != nil {
		f.AppName, f.Details, f.State = act.Name, act.Details, act.State
	} else {
		f.Details = "Away — no active session"
		f.State = "Open " + agentsOr(cfg) + " to start tracking"
	}

	img := presence.ResolveLargeImageKeyForSource(cfg, st.Source, st.Status, st.Model)
	switch {
	case strings.HasPrefix(img, "/assets/gifs/"):
		p := filepath.Join(gifDir(), filepath.Base(img))
		if _, err := os.Stat(p); err == nil {
			f.GifPath = p
		}
	case strings.HasPrefix(img, "https://") || strings.HasPrefix(img, "http://"):
		f.GifURL = img
	}

	now := time.Now()
	f.Enabled = cfg.Notch.Enabled
	f.Edge, f.Offset = cfg.Notch.DockEdge(), cfg.Notch.DockOffset()
	f.Theme = cfg.Notch.ThemeName()
	f.Display = cfg.Notch.DisplayName()
	f.QuietDuringFocus = cfg.Notch.WantsQuietDuringFocus()
	f.Today = notchTodayFrom(agg, cfg.Goals.DailyHours, format.BuildVars(st, cfg, agg))
	f.Attention = listAttention(cfg, now)
	f.Finished = []notchFinished{}
	if cfg.Notch.WantsFinishAlerts() {
		f.Finished = listFinished(cfg, now)
	}
	agyModel := ""
	if st.AgySession != nil && st.AgySession.Model != "" {
		agyModel = st.AgySession.Model
	} else if (st.Source == "" || st.Source == "antigravity") && st.Model != "" {
		agyModel = st.Model
	} else if st.Source == "jcode" && strings.Contains(strings.ToLower(st.Model), "gemini") {
		agyModel = st.Model
	}
	ccLim := limits.LoadFor(cfg)
	agyLim := limits.LoadAntigravityFor(cfg)
	f.LimitResets = []notchLimitReset{}
	if cfg.Notch.WantsLimitResetAlerts() {
		f.LimitResets = listLimitResets(cfg, ccLim, agyLim, now)
	}
	f.Usage = buildUsage(
		agg,
		ccLim, install.ClaudeStatusLineState(""),
		agyLim, install.AgyStatusLineState(""), agyModel,
		now,
	)
	for _, r := range listRunning(cfg, st.SessionID) {
		f.Running = append(f.Running, notchSession{
			Source: r.SourceKey, Project: r.Project, Status: r.Status, StatusText: r.StatusText,
			Doing: r.Doing, Elapsed: r.Elapsed, OnDiscord: r.OnDiscord,
		})
	}
	return f
}

func notchTodayFrom(agg *scanner.Aggregate, goalHours float64, vars map[string]any) notchToday {
	t := notchToday{Hours: "0h", Tokens: "0", Cost: pricing.FmtCost(0), DualHours: "0h"}
	if agg == nil {
		return t
	}
	t.Streak = agg.Streak
	day := scanner.DayKey(time.Now().UnixMilli())
	if d := agg.ByDay[day]; d != nil {
		t.ActiveMs = d.ActiveMs
		t.Hours = format.FmtHours(d.ActiveMs)
		t.Prompts = d.UserMessages
		t.Tokens = format.FmtNum(d.InputTokens + d.OutputTokens + d.CacheReadTokens + d.CacheWriteTokens)
		t.Cost = pricing.FmtCost(d.Cost)
	}
	if ms := agg.DualByDay[day]; ms > 0 {
		t.DualHours = format.FmtHours(ms)
	}
	if goalHours > 0 {
		t.GoalPct = math.Min(1, float64(t.ActiveMs)/3_600_000/goalHours)
	}
	if s, ok := vars["goalLabel"].(string); ok {
		t.GoalLabel = s
	}
	return t
}

const usageWindowMs = 5 * 3_600_000

func statusLineSource(state string) string {
	switch state {
	case "vibe-rpc":
		return "waiting"
	case "other":
		return "other"
	default:
		return "setup"
	}
}

func convertWindow(w *limits.Window, now time.Time) *usageWindow {
	if w == nil {
		return nil
	}
	if w.Expired(now) {
		// The window rolled over since the CLI last reported: it's fresh.
		return &usageWindow{Pct: 0}
	}
	return &usageWindow{Pct: math.Max(0, math.Min(1, w.UsedPct/100)), ResetsAt: w.ResetsAt * 1000}
}

func buildUsage(agg *scanner.Aggregate, ccLim *limits.Claude, ccStatusLine string, agyLim *limits.Antigravity, agyStatusLine, agyModel string, now time.Time) notchUsage {
	var u notchUsage
	u.Claude.Source = statusLineSource(ccStatusLine)
	if ccLim != nil && (ccLim.FiveHour != nil || ccLim.SevenDay != nil) {
		u.Claude.Source = "statusline"
		u.Claude.UpdatedAt = ccLim.UpdatedAt
		u.Claude.Session = convertWindow(ccLim.FiveHour, now)
		u.Claude.Week = convertWindow(ccLim.SevenDay, now)
	}

	u.Antigravity.Source = statusLineSource(agyStatusLine)
	if agg != nil {
		ms := scanner.ActiveWithin(agg.RecentSpans["antigravity"], now.UnixMilli()-usageWindowMs, now.UnixMilli())
		u.Antigravity.WindowActiveMs = ms
		u.Antigravity.WindowHours = format.FmtHours(ms)
		u.Antigravity.Pct = math.Min(1, float64(ms)/usageWindowMs)
	} else {
		u.Antigravity.WindowHours = format.FmtHours(0)
	}
	if agyLim != nil {
		if pool, sess, week := agyLim.PickPool(agyModel); sess != nil || week != nil {
			u.Antigravity.Source = "statusline"
			u.Antigravity.Pool = pool
			u.Antigravity.UpdatedAt = agyLim.UpdatedAt
			u.Antigravity.Session = convertWindow(sess, now)
			u.Antigravity.Week = convertWindow(week, now)
		}
	}
	return u
}

// limitResetMaxAge keeps reset events available across overnight sleep or a
// weekend off while ignoring abandoned limit files from weeks/months ago.
const limitResetMaxAge = 7 * 24 * time.Hour

// listLimitResets reports every tracked Claude Code and Antigravity 5h/7d
// window that reset after non-zero usage within limitResetMaxAge, newest first.
func listLimitResets(cfg config.Config, ccLim *limits.Claude, agyLim *limits.Antigravity, now time.Time) []notchLimitReset {
	out := []notchLimitReset{}
	add := func(source, pool, win string, w *limits.Window) {
		resetAtSec, prevPct, ok := w.ResetEvent(now, limitResetMaxAge)
		if !ok {
			return
		}
		key := fmt.Sprintf("claude-%s", win)
		if source != "claude" {
			key = fmt.Sprintf("agy-%s-%s", pool, win)
		}
		out = append(out, notchLimitReset{
			ID:      fmt.Sprintf("%s:%d", key, resetAtSec),
			Source:  source,
			Pool:    pool,
			Window:  win,
			ResetAt: resetAtSec * 1000,
			PrevPct: int(math.Round(prevPct)),
		})
	}
	jcodeTracked := cfg.Sources.Jcode != nil && *cfg.Sources.Jcode
	if (cfg.Sources.WantClaude() || jcodeTracked) && ccLim != nil {
		add("claude", "", "5h", ccLim.FiveHour)
		add("claude", "", "7d", ccLim.SevenDay)
	}
	if (cfg.Sources.WantAntigravity() || jcodeTracked) && agyLim != nil {
		add("antigravity", "gemini", "5h", agyLim.GeminiFiveHour)
		add("antigravity", "gemini", "7d", agyLim.GeminiSevenDay)
		add("antigravity", "3p", "5h", agyLim.ThirdPartyFiveHour)
		add("antigravity", "3p", "7d", agyLim.ThirdPartySevenDay)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ResetAt != out[j].ResetAt {
			return out[i].ResetAt > out[j].ResetAt
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// attentionMaxAge drops prompts nobody answered (e.g. the agent was closed
// without a SessionEnd) so they don't linger forever.
const attentionMaxAge = 30 * time.Minute

const (
	// finishedMaxAge is how long a finished turn stays in the feed; the app
	// only shows ones it hasn't seen, so this just covers feed restarts.
	finishedMaxAge = time.Minute
	// minFinishedTurn skips quick back-and-forth turns you were watching anyway.
	minFinishedTurn = 10 * time.Second
)

// listFinished lists turns that ended in the last minute and haven't been
// followed by a new one, newest first.
func listFinished(cfg config.Config, now time.Time) []notchFinished {
	out := []notchFinished{}
	for _, s := range state.ListSessions(state.ListOptions{
		IncludeAntigravity: cfg.Sources.WantAntigravity(),
		IncludeClaude:      cfg.Sources.WantClaude(),
		IncludeOpenCode:    cfg.Sources.WantOpenCode(),
		IncludeCodex:       cfg.Sources.WantCodex(),
		IncludeCopilot:     cfg.Sources.WantCopilot(),
		IncludeJcode:       cfg.Sources.WantJcode(),
		IncludeClaudeRPC:   true,
	}) {
		if s.LastStop == 0 || s.Status != "idle" || s.AgentClosed {
			continue
		}
		if now.UnixMilli()-s.LastStop > finishedMaxAge.Milliseconds() {
			continue
		}
		if s.LastTurnMs > 0 && s.LastTurnMs < minFinishedTurn.Milliseconds() {
			continue
		}
		f := notchFinished{
			ID:     fmt.Sprintf("%s:%d", s.SessionID, s.LastStop),
			Source: scanner.SourceKey(s.Source), At: s.LastStop, TurnMs: s.LastTurnMs,
			HostApp: s.HostApp, HostAppPID: s.HostAppPID,
		}
		if s.Cwd != "" {
			f.Project = filepath.Base(s.Cwd)
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

// listAttention reads raw session state (not the Discord-facing view, which
// turns "waiting" back into idle after a few seconds) so an alert stays up
// until the agent moves on.
func listAttention(cfg config.Config, now time.Time) []notchAttention {
	out := []notchAttention{}
	for _, s := range state.ListSessions(state.ListOptions{
		IncludeAntigravity: cfg.Sources.WantAntigravity(),
		IncludeClaude:      cfg.Sources.WantClaude(),
		IncludeOpenCode:    cfg.Sources.WantOpenCode(),
		IncludeCodex:       cfg.Sources.WantCodex(),
		IncludeCopilot:     cfg.Sources.WantCopilot(),
		IncludeJcode:       cfg.Sources.WantJcode(),
		IncludeClaudeRPC:   true,
	}) {
		if s.AgentClosed || s.ClaudeClosed {
			continue
		}
		// Antigravity CLI: its own log says whether the call in progress is
		// really waiting on a confirmation, which beats guessing from time.
		if a, known := agyCLIAttention(s, now); known {
			if a != nil {
				out = append(out, *a)
			}
			continue
		}
		if s.AttentionKind != "permission" && s.AttentionKind != "question" {
			continue
		}
		if s.AttentionAfter > 0 {
			if now.UnixMilli() < s.AttentionAfter {
				continue
			}
		} else if s.Status != "notification" {
			continue
		}
		if s.LastNotification == 0 || now.UnixMilli()-s.LastNotification > attentionMaxAge.Milliseconds() {
			continue
		}
		a := notchAttention{
			ID:     fmt.Sprintf("%s:%d", s.SessionID, s.LastNotification),
			Source: s.Source, Kind: s.AttentionKind, Text: s.AttentionText, Since: s.LastNotification,
			HostApp: s.HostApp, HostAppPID: s.HostAppPID,
		}
		a.Source = scanner.SourceKey(a.Source)
		if s.Cwd != "" {
			a.Project = filepath.Base(s.Cwd)
		}
		if a.Text == "" {
			a.Text = "Needs your attention"
		}
		if cfg.Decisions.Enabled && a.Kind == "permission" && s.DecisionID != "" && now.UnixMilli() < s.DecisionUntil {
			a.Decidable, a.RequestID, a.DecideBy = true, s.DecisionID, s.DecisionUntil
			a.Tool, a.Detail = s.DecisionTool, s.DecisionDetail
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since > out[j].Since })
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

// agyPending is agylog.Pending, swappable in tests.
var agyPending = agylog.Pending

// agyCLIAttention decides an Antigravity session's permission alert from the
// CLI's log while a tool call is in progress. known is false when there's no
// call in progress, it's a question (those come from the ask_question tool),
// or no CLI log belongs to the session (the desktop app): then the hook's
// timing heuristic applies.
func agyCLIAttention(s state.SessionState, now time.Time) (*notchAttention, bool) {
	if s.Source != "antigravity" || s.AttentionKind == "question" || s.CurrentTool == "" || s.ToolStartedAt == 0 {
		return nil, false
	}
	waiting, since, known := agyPending(s.SessionID, time.UnixMilli(s.ToolStartedAt), now)
	if !known {
		return nil, false
	}
	if !waiting || now.Sub(since) > attentionMaxAge {
		return nil, true
	}
	text := s.PendingToolText
	if text == "" {
		text = "Antigravity needs your permission"
	}
	a := &notchAttention{
		ID:     fmt.Sprintf("%s:%d", s.SessionID, since.UnixMilli()),
		Source: scanner.SourceKey(s.Source), Kind: "permission", Text: text, Since: since.UnixMilli(),
		HostApp: s.HostApp, HostAppPID: s.HostAppPID,
	}
	if s.Cwd != "" {
		a.Project = filepath.Base(s.Cwd)
	}
	return a, true
}
