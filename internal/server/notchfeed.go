package server

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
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
	HostApp      string `json:"hostApp,omitempty"`
	HostAppPID   int32  `json:"hostAppPid,omitempty"`
	SessionStart int64  `json:"sessionStart,omitempty"` // unix ms
	GifPath      string `json:"gifPath,omitempty"`      // local file for the status art
	GifURL       string `json:"gifUrl,omitempty"`       // when the art is a remote URL
	Antigravity  bool   `json:"antigravity"`
	Claude       bool   `json:"claude"`

	Today   notchToday     `json:"today"`
	Running []notchSession `json:"running"`
	// Usage is the old Claude + Antigravity shape, kept filled for clients
	// that predate Limits (the Linux notch and Android app read it).
	Usage notchUsage `json:"usage"`
	// Limits is every recorded usage-limit window, one entry per agent and
	// window, so clients can draw bars and raise alerts for an agent they
	// have never heard of.
	Limits []notchLimit `json:"limits"`
	// Models is per-model token usage and estimated spend across today,
	// 7-day and 30-day windows for the sidebar rings and Token costs view.
	Models []notchModelUsage `json:"models,omitempty"`
	// Agents lists each coding agent used this week (or currently active) with
	// all of its recorded usage-limit windows (e.g. Claude 5h/weekly, Antigravity
	// Gemini 5h/weekly + 3P 5h/weekly).
	Agents []notchAgentUsage `json:"agents,omitempty"`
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

// notchLimit is one usage-limit window of one agent.
type notchLimit struct {
	// ID names the window for good, e.g. "claude-5h", "agy-gemini-7d",
	// "codex-week", "copilot-month": clients key "already alerted at 90%"
	// on it, so it matches the keys VibeNotch used before this list existed.
	ID       string  `json:"id"`
	Agent    string  `json:"agent"`          // claude | antigravity | codex | copilot | …
	Window   string  `json:"window"`         // "5h" | "week" | "month", or a length like "30d"
	Label    string  `json:"label"`          // short row label, e.g. "Claude 5h", "Copilot mo"
	Pct      float64 `json:"pct"`            // 0–1
	ResetsAt int64   `json:"resetsAt"`       // unix ms, 0 when unknown
	Pool     string  `json:"pool,omitempty"` // Antigravity's "gemini" | "3p"
	// Value replaces the "42%" text when set, e.g. "37/300" premium requests.
	Value string `json:"value,omitempty"`
	// NoPct marks a count without a known limit (Copilot before its monthly
	// allowance is set): show Value, no bar, no alerts.
	NoPct bool `json:"noPct,omitempty"`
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
	HostApp    string `json:"hostApp,omitempty"`
	HostAppPID int32  `json:"hostAppPid,omitempty"`
}

// notchModelUsage is one model's token usage and estimated cost across today,
// the last 7 days and the last 30 days.
type notchModelUsage struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Provider       string  `json:"provider"` // openai | claude | gemini | copilot | other
	TodayTokens    int64   `json:"todayTokens"`
	TodayCost      float64 `json:"todayCost"`
	Week7dTokens   int64   `json:"week7dTokens"`
	Week7dCost     float64 `json:"week7dCost"`
	Month30dTokens int64   `json:"month30dTokens"`
	Month30dCost   float64 `json:"month30dCost"`
	InputRate      float64 `json:"inputRate,omitempty"`
	OutputRate     float64 `json:"outputRate,omitempty"`
}

// notchAgentWindow is one usage-limit window belonging to an agent.
type notchAgentWindow struct {
	ID       string  `json:"id"`
	Window   string  `json:"window"` // "5h" | "week" | "month" | …
	Label    string  `json:"label"`
	Pool     string  `json:"pool,omitempty"` // Antigravity: "gemini" | "3p"
	Pct      float64 `json:"pct"`            // 0–1
	ResetsAt int64   `json:"resetsAt"`       // unix ms, 0 when unknown
	Value    string  `json:"value,omitempty"`
	NoPct    bool    `json:"noPct,omitempty"`
}

// notchAgentUsage groups an agent's complete usage-limit windows and weekly
// spend/tokens for agents used in the last 7 days or currently active.
type notchAgentUsage struct {
	Agent       string             `json:"agent"` // claude | antigravity | codex | copilot | opencode | jcode
	Name        string             `json:"name"`
	Active      bool               `json:"active"`
	PrimaryPct  float64            `json:"primaryPct"`           // 0–1 headline ring percentage
	ActivePool  string             `json:"activePool,omitempty"` // Antigravity: "gemini" | "3p"
	TodayTokens int64              `json:"todayTokens"`
	TodayCost   float64            `json:"todayCost"`
	WeekTokens  int64              `json:"weekTokens"`
	WeekCost    float64            `json:"weekCost"`
	Windows     []notchAgentWindow `json:"windows"`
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
	f.HostApp, f.HostAppPID = st.HostApp, st.HostAppPID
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
	codexLim := limits.LoadCodexFor(cfg)
	copilotLim := limits.LoadCopilotFor(cfg)
	f.Limits = buildLimits(f.Usage, codexLim, copilotLim, now)
	f.Models = buildModelUsage(agg, now)
	for _, r := range listRunning(cfg, st.SessionID) {
		f.Running = append(f.Running, notchSession{
			Source: r.SourceKey, Project: r.Project, Status: r.Status, StatusText: r.StatusText,
			Doing: r.Doing, Elapsed: r.Elapsed, OnDiscord: r.OnDiscord,
			HostApp: r.HostApp, HostAppPID: r.HostAppPID,
		})
	}
	f.Agents = buildAgentUsage(agg, f.Usage, ccLim, agyLim, codexLim, copilotLim, f.Running, f.Active, f.Source, now)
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

// windowName turns a window length into the feed's window name: "5h",
// "week", "month", or the length itself ("30d" is a month, "2h", "3d").
func windowName(minutes int) string {
	switch {
	case minutes <= 0:
		return "window"
	case minutes == 7*24*60:
		return "week"
	case minutes >= 28*24*60 && minutes <= 31*24*60:
		return "month"
	case minutes%(24*60) == 0:
		return fmt.Sprintf("%dd", minutes/(24*60))
	case minutes%60 == 0:
		return fmt.Sprintf("%dh", minutes/60)
	}
	return fmt.Sprintf("%dm", minutes)
}

// windowShort is a window's name in a row label: "week" reads "7d" like the
// old Claude rows, "month" reads "mo".
func windowShort(window string) string {
	switch window {
	case "week":
		return "7d"
	case "month":
		return "mo"
	}
	return window
}

// limitAgentShort is an agent's name in a row label.
func limitAgentShort(agent string) string {
	switch agent {
	case "claude":
		return "Claude"
	case "antigravity":
		return "Agy"
	}
	return agentLabel(agent)
}

// fmtRequests prints a premium-request count: whole numbers, or one decimal
// below 10 since some models cost a fraction of a request.
func fmtRequests(n float64) string {
	if n >= 10 || n == math.Trunc(n) {
		return fmt.Sprintf("%.0f", math.Round(n))
	}
	return strconv.FormatFloat(math.Round(n*10)/10, 'f', -1, 64)
}

// buildLimits lists every recorded usage-limit window: Claude Code's and
// Antigravity's from the usage they already report (so both shapes agree),
// then Codex's and Copilot's.
func buildLimits(u notchUsage, codex *limits.Codex, copilot *limits.Copilot, now time.Time) []notchLimit {
	out := []notchLimit{}
	add := func(id, agent, window, pool string, w *usageWindow) {
		if w == nil {
			return
		}
		out = append(out, notchLimit{
			ID: id, Agent: agent, Window: window, Pool: pool,
			Label: limitAgentShort(agent) + " " + windowShort(window),
			Pct:   w.Pct, ResetsAt: w.ResetsAt,
		})
	}
	if u.Claude.Source == "statusline" {
		add("claude-5h", "claude", "5h", "", u.Claude.Session)
		add("claude-7d", "claude", "week", "", u.Claude.Week)
	}
	if a := u.Antigravity; a.Source == "statusline" {
		pool := a.Pool
		if pool == "" {
			pool = "gemini"
		}
		add("agy-"+pool+"-5h", "antigravity", "5h", pool, a.Session)
		add("agy-"+pool+"-7d", "antigravity", "week", pool, a.Week)
	}
	for _, w := range codex.Windows() {
		name := windowName(w.Minutes)
		add("codex-"+name, "codex", name, "", convertWindow(&w.Window, now))
	}
	if copilot != nil {
		l := notchLimit{
			ID: "copilot-month", Agent: "copilot", Window: "month",
			Label: limitAgentShort("copilot") + " " + windowShort("month"), ResetsAt: copilot.ResetsAt * 1000,
		}
		if pct := copilot.UsedPct(); pct >= 0 {
			l.Pct = math.Max(0, math.Min(1, pct/100))
			l.Value = fmtRequests(copilot.Used) + "/" + strconv.Itoa(copilot.Allowance)
		} else {
			l.NoPct = true
			l.Value = fmtRequests(copilot.Used) + " req"
		}
		out = append(out, l)
	}
	return out
}

func modelProvider(id string) string {
	low := strings.ToLower(id)
	switch {
	case strings.Contains(low, "claude") || strings.Contains(low, "opus") ||
		strings.Contains(low, "sonnet") || strings.Contains(low, "haiku") ||
		strings.Contains(low, "fable") || strings.Contains(low, "mythos"):
		return "claude"
	case strings.Contains(low, "gpt") || strings.Contains(low, "codex") ||
		strings.Contains(low, "openai") || strings.HasPrefix(low, "o1") ||
		strings.HasPrefix(low, "o3") || strings.HasPrefix(low, "o4"):
		return "openai"
	case strings.Contains(low, "gemini") || strings.Contains(low, "antigravity") ||
		strings.Contains(low, "neon") || strings.Contains(low, "flash"):
		return "gemini"
	case strings.Contains(low, "copilot"):
		return "copilot"
	default:
		return "other"
	}
}

func modelDisplayName(id, provider string) string {
	name := format.HumanModel(id)
	if provider == "claude" && !strings.HasPrefix(strings.ToLower(name), "claude") {
		return "Claude " + name
	}
	return name
}

// buildModelUsage aggregates per-model token counts and estimated costs across
// today, the last 7 days, and the last 30 days.
func buildModelUsage(agg *scanner.Aggregate, now time.Time) []notchModelUsage {
	if agg == nil || len(agg.ByDay) == 0 {
		return nil
	}
	todayKey := scanner.DayKey(now.UnixMilli())
	weekCutoff := scanner.DayKey(now.AddDate(0, 0, -6).UnixMilli())
	monthCutoff := scanner.DayKey(now.AddDate(0, 0, -29).UnixMilli())

	byID := map[string]*notchModelUsage{}
	for dayKey, bucket := range agg.ByDay {
		if bucket == nil || dayKey < monthCutoff || dayKey > todayKey {
			continue
		}
		isToday := dayKey == todayKey
		isWeek := dayKey >= weekCutoff
		for modelID, mb := range bucket.ByModel {
			if mb == nil || (mb.Tokens == 0 && mb.Cost == 0) {
				continue
			}
			entry, ok := byID[modelID]
			if !ok {
				prov := modelProvider(modelID)
				rates := pricing.RatesFor(modelID)
				entry = &notchModelUsage{
					ID:         modelID,
					Name:       modelDisplayName(modelID, prov),
					Provider:   prov,
					InputRate:  rates.Input,
					OutputRate: rates.Output,
				}
				byID[modelID] = entry
			}
			entry.Month30dTokens += mb.Tokens
			entry.Month30dCost += mb.Cost
			if isWeek {
				entry.Week7dTokens += mb.Tokens
				entry.Week7dCost += mb.Cost
			}
			if isToday {
				entry.TodayTokens += mb.Tokens
				entry.TodayCost += mb.Cost
			}
		}
	}
	if len(byID) == 0 {
		return nil
	}
	out := make([]notchModelUsage, 0, len(byID))
	for _, m := range byID {
		m.TodayCost = math.Round(m.TodayCost*10000) / 10000
		m.Week7dCost = math.Round(m.Week7dCost*10000) / 10000
		m.Month30dCost = math.Round(m.Month30dCost*10000) / 10000
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TodayCost != out[j].TodayCost {
			return out[i].TodayCost > out[j].TodayCost
		}
		if out[i].Month30dCost != out[j].Month30dCost {
			return out[i].Month30dCost > out[j].Month30dCost
		}
		if out[i].Month30dTokens != out[j].Month30dTokens {
			return out[i].Month30dTokens > out[j].Month30dTokens
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

func agentDisplayName(agent string) string {
	switch agent {
	case "claude":
		return "Claude"
	case "antigravity":
		return "Antigravity"
	case "codex":
		return "Codex"
	case "copilot":
		return "Copilot"
	case "opencode":
		return "OpenCode"
	case "jcode":
		return "jcode"
	default:
		return agentLabel(agent)
	}
}

// buildAgentUsage returns one entry per coding agent used in the last 7 days
// (or currently active), carrying all of that agent's recorded usage-limit
// windows — including both Gemini and Third-Party (3P) pools for Antigravity.
func buildAgentUsage(
	agg *scanner.Aggregate,
	u notchUsage,
	ccLim *limits.Claude,
	agyLim *limits.Antigravity,
	codexLim *limits.Codex,
	copilotLim *limits.Copilot,
	running []notchSession,
	active bool,
	activeSource string,
	now time.Time,
) []notchAgentUsage {
	todayKey := scanner.DayKey(now.UnixMilli())
	weekCutoff := scanner.DayKey(now.AddDate(0, 0, -6).UnixMilli())
	weekCutoffMs := now.AddDate(0, 0, -7).UnixMilli()

	type acc struct {
		used        bool
		active      bool
		todayTokens int64
		todayCost   float64
		weekTokens  int64
		weekCost    float64
	}
	seen := map[string]*acc{}
	get := func(agent string) *acc {
		k := scanner.SourceKey(agent)
		if k == "" {
			return nil
		}
		a := seen[k]
		if a == nil {
			a = &acc{}
			seen[k] = a
		}
		return a
	}

	if agg != nil {
		for rawSrc, days := range agg.SourceDays {
			a := get(rawSrc)
			if a == nil {
				continue
			}
			for dayKey, sd := range days {
				if sd == nil || dayKey < weekCutoff || dayKey > todayKey {
					continue
				}
				if sd.Sessions > 0 || sd.Prompts > 0 || sd.Tokens > 0 || sd.ActiveMs > 0 {
					a.used = true
				}
				a.weekTokens += sd.Tokens
				a.weekCost += sd.Cost
				if dayKey == todayKey {
					a.todayTokens += sd.Tokens
					a.todayCost += sd.Cost
				}
			}
		}
	}

	if active && activeSource != "" {
		if a := get(activeSource); a != nil {
			a.used = true
			a.active = true
		}
	}
	for _, r := range running {
		if a := get(r.Source); a != nil {
			a.used = true
			a.active = true
		}
	}

	// Recent statusline / limit telemetry within 7 days also counts as used this week.
	if ccLim != nil && ccLim.UpdatedAt >= weekCutoffMs && (ccLim.FiveHour != nil || ccLim.SevenDay != nil) {
		get("claude").used = true
	}
	if agyLim != nil && agyLim.UpdatedAt >= weekCutoffMs &&
		(agyLim.GeminiFiveHour != nil || agyLim.GeminiSevenDay != nil ||
			agyLim.ThirdPartyFiveHour != nil || agyLim.ThirdPartySevenDay != nil) {
		get("antigravity").used = true
	}
	if codexLim != nil && codexLim.UpdatedAt >= weekCutoffMs && len(codexLim.Windows()) > 0 {
		get("codex").used = true
	}
	if copilotLim != nil && copilotLim.UpdatedAt >= weekCutoffMs && copilotLim.Used > 0 {
		get("copilot").used = true
	}

	order := []string{"claude", "antigravity", "codex", "copilot", "opencode", "jcode"}
	for k := range seen {
		found := false
		for _, o := range order {
			if o == k {
				found = true
				break
			}
		}
		if !found {
			order = append(order, k)
		}
	}

	addWin := func(wins *[]notchAgentWindow, id, winName, label, pool string, w *limits.Window) {
		if w == nil {
			return
		}
		cw := convertWindow(w, now)
		if cw == nil {
			return
		}
		*wins = append(*wins, notchAgentWindow{
			ID: id, Window: winName, Label: label, Pool: pool,
			Pct: cw.Pct, ResetsAt: cw.ResetsAt,
		})
	}

	var out []notchAgentUsage
	for _, agent := range order {
		a := seen[agent]
		if a == nil || !a.used {
			continue
		}
		entry := notchAgentUsage{
			Agent:       agent,
			Name:        agentDisplayName(agent),
			Active:      a.active,
			TodayTokens: a.todayTokens,
			TodayCost:   math.Round(a.todayCost*10000) / 10000,
			WeekTokens:  a.weekTokens,
			WeekCost:    math.Round(a.weekCost*10000) / 10000,
			Windows:     []notchAgentWindow{},
		}

		switch agent {
		case "claude":
			if ccLim != nil {
				addWin(&entry.Windows, "claude-5h", "5h", "5h", "", ccLim.FiveHour)
				addWin(&entry.Windows, "claude-7d", "week", "Weekly", "", ccLim.SevenDay)
			}
		case "antigravity":
			if agyLim != nil {
				pool := agyLim.ActivePool
				if pool != "3p" {
					pool = "gemini"
				}
				entry.ActivePool = pool
				addWin(&entry.Windows, "agy-gemini-5h", "5h", "5h", "gemini", agyLim.GeminiFiveHour)
				addWin(&entry.Windows, "agy-gemini-7d", "week", "Weekly", "gemini", agyLim.GeminiSevenDay)
				addWin(&entry.Windows, "agy-3p-5h", "5h", "5h", "3p", agyLim.ThirdPartyFiveHour)
				addWin(&entry.Windows, "agy-3p-7d", "week", "Weekly", "3p", agyLim.ThirdPartySevenDay)
			}
			if len(entry.Windows) == 0 && u.Antigravity.WindowActiveMs > 0 {
				entry.Windows = append(entry.Windows, notchAgentWindow{
					ID: "agy-active-5h", Window: "5h", Label: "5h active", Pool: "gemini",
					Pct: u.Antigravity.Pct, Value: u.Antigravity.WindowHours,
				})
			}
		case "codex":
			if codexLim != nil {
				for _, w := range codexLim.Windows() {
					wn := windowName(w.Minutes)
					lbl := "5h"
					if wn == "week" {
						lbl = "Weekly"
					} else if wn != "5h" {
						lbl = wn
					}
					addWin(&entry.Windows, "codex-"+wn, wn, lbl, "", &w.Window)
				}
			}
		case "copilot":
			if copilotLim != nil {
				w := notchAgentWindow{
					ID: "copilot-month", Window: "month", Label: "Monthly",
					ResetsAt: copilotLim.ResetsAt * 1000,
				}
				if pct := copilotLim.UsedPct(); pct >= 0 {
					w.Pct = math.Max(0, math.Min(1, pct/100))
					w.Value = fmtRequests(copilotLim.Used) + "/" + strconv.Itoa(copilotLim.Allowance)
				} else {
					w.NoPct = true
					w.Value = fmtRequests(copilotLim.Used) + " req"
				}
				entry.Windows = append(entry.Windows, w)
			}
		}

		// Pick the headline ring percentage: prefer the active pool's 5h window,
		// else the first window with a percentage.
		for _, w := range entry.Windows {
			if w.NoPct {
				continue
			}
			if entry.ActivePool != "" && w.Pool == entry.ActivePool && w.Window == "5h" {
				entry.PrimaryPct = w.Pct
				break
			}
			if w.Window == "5h" && entry.PrimaryPct == 0 {
				entry.PrimaryPct = w.Pct
			}
		}
		if entry.PrimaryPct == 0 {
			for _, w := range entry.Windows {
				if !w.NoPct {
					entry.PrimaryPct = w.Pct
					break
				}
			}
		}

		out = append(out, entry)
	}
	return out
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
