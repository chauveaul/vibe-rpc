package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/limits"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

func TestBuildNotchFeedShape(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_CONFIG", filepath.Join(tmp, "config.json"))
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("CLAUDE_RPC_STATE_DIR", filepath.Join(tmp, "none"))
	// Keep the machine's real Claude usage (~/.claude.json, status line
	// cache) out of the feed, or a live limit reset breaks "limitResets":[].
	t.Setenv("HOME", tmp)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(tmp, ".claude"))
	t.Setenv("VIBE_RPC_CLAUDE_CONFIG", filepath.Join(tmp, ".claude.json"))
	t.Setenv("JCODE_HOME", filepath.Join(tmp, ".jcode"))

	f := BuildNotchFeed()
	if f.Running == nil {
		t.Fatal("running must encode as [] not null for the Swift decoder")
	}
	if f.AppName == "" || f.Details == "" {
		t.Fatalf("card text missing: %+v", f)
	}
	if f.GifPath != "" {
		if _, err := os.Stat(f.GifPath); err != nil {
			t.Fatalf("gifPath %q doesn't exist: %v", f.GifPath, err)
		}
	}
	b, _ := json.Marshal(f)
	for _, key := range []string{`"status"`, `"active"`, `"today"`, `"running":[]`, `"limits":[]`, `"limitResets":[]`, `"paused"`, `"display":"builtin"`, `"quietDuringFocus":true`} {
		if !strings.Contains(string(b), key) {
			t.Fatalf("feed JSON missing %s: %s", key, b)
		}
	}
}

func TestNotchTodayGoal(t *testing.T) {
	day := scanner.DayKey(time.Now().UnixMilli())
	agg := &scanner.Aggregate{Streak: 3, ByDay: map[string]*scanner.DayBucket{day: {ActiveMs: 2 * 3_600_000, UserMessages: 12}}}
	td := notchTodayFrom(agg, 4, map[string]any{"goalLabel": "2.0h / 4h · 50%"})
	if td.Hours != "2.0h" || td.Prompts != 12 || td.GoalPct != 0.5 || td.Streak != 3 || td.GoalLabel == "" {
		t.Fatalf("today = %+v", td)
	}
	if over := notchTodayFrom(agg, 1, nil); over.GoalPct != 1 {
		t.Fatalf("goal pct should cap at 1, got %v", over.GoalPct)
	}
}

func TestIsRunningAt(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_CONFIG", filepath.Join(tmp, "config.json"))
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	ours := httptest.NewServer(NewHandler())
	defer ours.Close()
	if !IsRunningAt(strings.TrimPrefix(ours.URL, "http://")) {
		t.Fatal("should recognise a vibe-rpc dashboard")
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"ok":true}`)) }))
	defer other.Close()
	if IsRunningAt(strings.TrimPrefix(other.URL, "http://")) {
		t.Fatal("must not mistake another server for vibe-rpc")
	}
	if IsRunningAt("127.0.0.1:1") {
		t.Fatal("nothing listening should be false")
	}
}

func TestBuildUsage(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	nowMs := now.UnixMilli()
	h := int64(3_600_000)
	agg := &scanner.Aggregate{RecentSpans: map[string][][2]int64{
		"antigravity": {{nowMs - 7*h, nowMs - 4*h}, {nowMs - 30*60_000, nowMs}}, // 1h + 0.5h inside the 5h window
	}}
	u := buildUsage(agg, nil, "none", nil, "none", "", now)
	if u.Claude.Source != "setup" || u.Antigravity.Source != "setup" || u.Antigravity.WindowActiveMs != 3*h/2 || u.Antigravity.Pct != 0.3 {
		t.Fatalf("usage = %+v", u)
	}
	if buildUsage(nil, nil, "other", nil, "other", "", now).Claude.Source != "other" ||
		buildUsage(nil, nil, "vibe-rpc", nil, "vibe-rpc", "", now).Claude.Source != "waiting" ||
		buildUsage(nil, nil, "none", nil, "vibe-rpc", "", now).Antigravity.Source != "waiting" {
		t.Fatal("statusline source states")
	}
	lim := &limits.Claude{
		FiveHour:  &limits.Window{UsedPct: 62, ResetsAt: now.Unix() + 3600},
		SevenDay:  &limits.Window{UsedPct: 31, ResetsAt: now.Unix() - 10}, // already reset
		UpdatedAt: nowMs,
	}
	agyLim := &limits.Antigravity{
		GeminiFiveHour:     &limits.Window{UsedPct: 5, ResetsAt: now.Unix() + 7200},
		GeminiSevenDay:     &limits.Window{UsedPct: 26, ResetsAt: now.Unix() + 86400},
		ThirdPartyFiveHour: &limits.Window{UsedPct: 100, ResetsAt: now.Unix() + 1800},
		ThirdPartySevenDay: &limits.Window{UsedPct: 50, ResetsAt: now.Unix() - 5}, // already reset
		ActivePool:         "gemini",
		UpdatedAt:          nowMs,
	}
	u = buildUsage(agg, lim, "vibe-rpc", agyLim, "vibe-rpc", "gemini-4-neon-high", now)
	if u.Claude.Source != "statusline" || u.Claude.Session.Pct != 0.62 || u.Claude.Session.ResetsAt != (now.Unix()+3600)*1000 {
		t.Fatalf("session = %+v", u.Claude.Session)
	}
	if u.Claude.Week.Pct != 0 {
		t.Fatalf("an expired window should read as fresh, got %+v", u.Claude.Week)
	}
	if u.Antigravity.Source != "statusline" || u.Antigravity.Pool != "gemini" || u.Antigravity.Session.Pct != 0.05 || u.Antigravity.Week.Pct != 0.26 {
		t.Fatalf("agy gemini = %+v", u.Antigravity)
	}
	// Switching to a 3P model inside Antigravity flips to the 3p pool.
	u3p := buildUsage(agg, lim, "vibe-rpc", agyLim, "vibe-rpc", "claude-opus-4-6", now)
	if u3p.Antigravity.Pool != "3p" || u3p.Antigravity.Session.Pct != 1 || u3p.Antigravity.Week.Pct != 0 {
		t.Fatalf("agy 3p = %+v", u3p.Antigravity)
	}
}

func TestBuildLimits(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	lim := &limits.Claude{
		FiveHour: &limits.Window{UsedPct: 62, ResetsAt: now.Unix() + 3600},
		SevenDay: &limits.Window{UsedPct: 31, ResetsAt: now.Unix() + 86400},
	}
	agyLim := &limits.Antigravity{
		ThirdPartyFiveHour: &limits.Window{UsedPct: 91, ResetsAt: now.Unix() + 1800},
		ActivePool:         "3p",
	}
	u := buildUsage(nil, lim, "vibe-rpc", agyLim, "vibe-rpc", "", now)
	codex := &limits.Codex{
		Primary:   &limits.CodexWindow{Window: limits.Window{UsedPct: 40, ResetsAt: now.Unix() + 600}, Minutes: 300},
		Secondary: &limits.CodexWindow{Window: limits.Window{UsedPct: 70, ResetsAt: now.Unix() - 1}, Minutes: 10080}, // already reset
	}
	copilot := &limits.Copilot{Used: 45, Allowance: 300, ResetsAt: now.Unix() + 86400}

	got := buildLimits(u, codex, copilot, now)
	want := []notchLimit{
		{ID: "claude-5h", Agent: "claude", Window: "5h", Label: "Claude 5h", Pct: 0.62, ResetsAt: (now.Unix() + 3600) * 1000},
		{ID: "claude-7d", Agent: "claude", Window: "week", Label: "Claude 7d", Pct: 0.31, ResetsAt: (now.Unix() + 86400) * 1000},
		{ID: "agy-3p-5h", Agent: "antigravity", Window: "5h", Label: "Agy 5h", Pool: "3p", Pct: 0.91, ResetsAt: (now.Unix() + 1800) * 1000},
		{ID: "codex-5h", Agent: "codex", Window: "5h", Label: "Codex 5h", Pct: 0.4, ResetsAt: (now.Unix() + 600) * 1000},
		{ID: "codex-week", Agent: "codex", Window: "week", Label: "Codex 7d", Pct: 0},
		{ID: "copilot-month", Agent: "copilot", Window: "month", Label: "Copilot mo", Pct: 0.15, ResetsAt: (now.Unix() + 86400) * 1000, Value: "45/300"},
	}
	if len(got) != len(want) {
		t.Fatalf("limits = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("limit %d = %+v, want %+v", i, got[i], want[i])
		}
	}

	// Not set up: only what's recorded shows, and a Copilot count without an
	// allowance carries no percentage.
	got = buildLimits(buildUsage(nil, nil, "none", nil, "none", "", now), nil, &limits.Copilot{Used: 2.5}, now)
	if len(got) != 1 || !got[0].NoPct || got[0].Value != "2.5 req" || got[0].Pct != 0 {
		t.Fatalf("limits = %+v", got)
	}
	if got := buildLimits(notchUsage{}, nil, nil, now); got == nil || len(got) != 0 {
		t.Fatalf("empty list must encode as [], got %#v", got)
	}
}

func TestWindowNames(t *testing.T) {
	for min, want := range map[int]string{0: "window", 300: "5h", 120: "2h", 10080: "week", 43200: "month", 44640: "month", 4320: "3d", 90: "90m"} {
		if got := windowName(min); got != want {
			t.Errorf("windowName(%d) = %q, want %q", min, got, want)
		}
	}
	for n, want := range map[float64]string{0: "0", 3: "3", 2.33: "2.3", 12.6: "13", 300: "300"} {
		if got := fmtRequests(n); got != want {
			t.Errorf("fmtRequests(%v) = %q, want %q", n, got, want)
		}
	}
}

func TestSettingsNotchToggle(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_CONFIG", filepath.Join(tmp, "config.json"))
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	var calls []bool
	orig := applyNotchToggle
	applyNotchToggle = func(on bool) error { calls = append(calls, on); return nil }
	defer func() { applyNotchToggle = orig }()
	h := NewHandler()

	form := baseSettingsForm()
	form.Set("notch_section", "1")
	form.Set("notchEnabled", "on")
	postSettings(t, h, "/settings/save", form)
	if !config.Load().Notch.Enabled || len(calls) != 1 || !calls[0] {
		t.Fatalf("enable: cfg=%v calls=%v", config.Load().Notch.Enabled, calls)
	}
	postSettings(t, h, "/settings/save", form) // unchanged: no launch/quit
	if len(calls) != 1 {
		t.Fatalf("unchanged save should not toggle, calls=%v", calls)
	}
	form.Del("notchEnabled")
	postSettings(t, h, "/settings/save", form)
	if config.Load().Notch.Enabled || len(calls) != 2 || calls[1] {
		t.Fatalf("disable: calls=%v", calls)
	}
	// Forms without the section never touch the setting.
	postSettings(t, h, "/settings/save", baseSettingsForm())
	if len(calls) != 2 {
		t.Fatal("save without notch_section toggled the notch")
	}

	// The "finished" banner checkbox saves both ways.
	form.Set("notchFinishAlerts", "on")
	postSettings(t, h, "/settings/save", form)
	if !config.Load().Notch.WantsFinishAlerts() {
		t.Fatal("finish banner should be on after saving it checked")
	}
	form.Del("notchFinishAlerts")
	postSettings(t, h, "/settings/save", form)
	if config.Load().Notch.WantsFinishAlerts() {
		t.Fatal("finish banner should be off after saving it unchecked")
	}

	// The "limit reset" banner checkbox saves both ways.
	form.Set("notchLimitResetAlerts", "on")
	postSettings(t, h, "/settings/save", form)
	if !config.Load().Notch.WantsLimitResetAlerts() {
		t.Fatal("limit reset banner should be on after saving it checked")
	}
	form.Del("notchLimitResetAlerts")
	postSettings(t, h, "/settings/save", form)
	if config.Load().Notch.WantsLimitResetAlerts() {
		t.Fatal("limit reset banner should be off after saving it unchecked")
	}

	// macOS only: "Quiet during Focus" saves both ways, and the display
	// select keeps the default out of the config.
	if runtime.GOOS != "linux" {
		form.Set("notchQuietFocus", "on")
		postSettings(t, h, "/settings/save", form)
		if !config.Load().Notch.WantsQuietDuringFocus() {
			t.Fatal("quiet during Focus should be on after saving it checked")
		}
		form.Del("notchQuietFocus")
		postSettings(t, h, "/settings/save", form)
		if config.Load().Notch.WantsQuietDuringFocus() {
			t.Fatal("quiet during Focus should be off after saving it unchecked")
		}
	}
	form.Set("notchDisplay", "builtin")
	postSettings(t, h, "/settings/save", form)
	if config.Load().Notch.Display != "" {
		t.Fatalf("saving the default display wrote %q", config.Load().Notch.Display)
	}
	form.Set("notchDisplay", "focused")
	postSettings(t, h, "/settings/save", form)
	if got := config.Load().Notch.DisplayName(); got != "focused" {
		t.Fatalf("display = %q, want focused", got)
	}
	form.Set("notchDisplay", "sideways")
	postSettings(t, h, "/settings/save", form)
	if got := config.Load().Notch.DisplayName(); got != "focused" {
		t.Fatalf("an unknown display changed the setting to %q", got)
	}
}

func TestListAttention(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "state")
	_ = os.MkdirAll(dir, 0o755)
	t.Setenv("VIBE_RPC_STATE_DIR", dir)
	t.Setenv("CLAUDE_RPC_STATE_DIR", filepath.Join(tmp, "none"))
	now := time.Now()
	ms := now.UnixMilli()
	write := func(id string, st state.SessionState) {
		b, _ := json.Marshal(st)
		_ = os.WriteFile(filepath.Join(dir, "state-"+id+".json"), b, 0o644)
	}
	write("cc", state.SessionState{Source: "claude", Status: "notification", Cwd: "/w/api", AttentionKind: "permission", AttentionText: "Claude needs your permission to use Bash", LastNotification: ms - 5_000, LastActivity: ms - 5_000, HostApp: "/Applications/iTerm.app", HostAppPID: 42})
	write("agy", state.SessionState{Source: "antigravity", Status: "notification", Cwd: "/w/web", AttentionKind: "question", AttentionText: "Deploy?", LastNotification: ms - 1_000, LastActivity: ms - 1_000})
	write("idle", state.SessionState{Source: "claude", Status: "notification", AttentionKind: "idle", LastNotification: ms})
	write("old", state.SessionState{Source: "claude", Status: "notification", AttentionKind: "permission", LastNotification: ms - 2*3_600_000})
	write("busy", state.SessionState{Source: "claude", Status: "working", AttentionKind: "permission", LastNotification: ms})
	write("gone", state.SessionState{Source: "claude", Status: "notification", AttentionKind: "question", LastNotification: ms, ClaudeClosed: true})
	write("agy-soon", state.SessionState{Source: "antigravity", Status: "working", Cwd: "/w/early", AttentionKind: "permission", AttentionText: "Antigravity needs your permission: ls", LastNotification: ms - 500, AttentionAfter: ms + 1500, LastActivity: ms - 500})
	write("agy-due", state.SessionState{Source: "antigravity", Status: "working", Cwd: "/w/cmd", AttentionKind: "permission", AttentionText: "Antigravity needs your permission: git push", LastNotification: ms - 3_000, AttentionAfter: ms - 1_000, LastActivity: ms - 3_000})

	got := listAttention(config.Default(), now)
	if len(got) != 3 || got[0].Source != "antigravity" || got[0].Kind != "question" || got[1].Source != "antigravity" || got[1].Kind != "permission" || got[2].Source != "claude" {
		t.Fatalf("attention = %+v", got)
	}
	if got[2].Project != "api" || got[2].HostAppPID != 42 || got[2].Kind != "permission" || got[2].ID == "" {
		t.Fatalf("claude alert = %+v", got[2])
	}
}

// For Antigravity CLI sessions the CLI's log decides: a slow tool call with no
// confirmation surfaced isn't an alert, even past the heuristic's delay.
func TestAgyCLIAttention(t *testing.T) {
	now := time.Now()
	ms := now.UnixMilli()
	surfaced := now.Add(-4 * time.Second)
	defer func(f func(string, time.Time, time.Time) (bool, time.Time, bool)) { agyPending = f }(agyPending)
	agyPending = func(conv string, _, _ time.Time) (bool, time.Time, bool) {
		switch conv {
		case "cli-wait":
			return true, surfaced, true
		case "cli-auto":
			return false, time.Time{}, true
		}
		return false, time.Time{}, false // the desktop app
	}
	busy := func(id string) state.SessionState {
		return state.SessionState{Source: "antigravity", SessionID: id, Status: "working", Cwd: "/w/app",
			CurrentTool: "run_command", ToolStartedAt: ms - 10_000, PendingToolText: "Antigravity needs your permission: cd web && npm test",
			// The hook's heuristic already fired for all of them.
			AttentionKind: "permission", AttentionText: "Antigravity needs your permission: cd web && npm test", AttentionAfter: ms - 8_000, LastNotification: ms - 10_000}
	}
	if a, known := agyCLIAttention(busy("cli-wait"), now); !known || a == nil || a.Since != surfaced.UnixMilli() || a.Text != "Antigravity needs your permission: cd web && npm test" || a.Project != "app" {
		t.Fatalf("cli-wait: %+v known=%v", a, known)
	}
	if a, known := agyCLIAttention(busy("cli-auto"), now); !known || a != nil {
		t.Fatalf("cli-auto: auto-run command alerted: %+v", a)
	}
	if _, known := agyCLIAttention(busy("app"), now); known {
		t.Fatal("desktop app session should fall back to the heuristic")
	}
	q := busy("cli-wait")
	q.AttentionKind = "question"
	if _, known := agyCLIAttention(q, now); known {
		t.Fatal("questions come from ask_question, not the CLI log")
	}
}

func TestListFinished(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "state")
	_ = os.MkdirAll(dir, 0o755)
	t.Setenv("VIBE_RPC_STATE_DIR", dir)
	t.Setenv("CLAUDE_RPC_STATE_DIR", filepath.Join(tmp, "none"))
	now := time.Now()
	ms := now.UnixMilli()
	write := func(id string, st state.SessionState) {
		st.SessionID = id
		b, _ := json.Marshal(st)
		_ = os.WriteFile(filepath.Join(dir, "state-"+id+".json"), b, 0o644)
	}
	write("cc", state.SessionState{Source: "claude", Status: "idle", Cwd: "/w/api", LastStop: ms - 3_000, LastTurnMs: 95_000, LastActivity: ms - 3_000, HostAppPID: 42})
	write("cx", state.SessionState{Source: "codex", Status: "idle", Cwd: "/w/web", LastStop: ms - 1_000, LastTurnMs: 0, LastActivity: ms - 1_000})
	write("quick", state.SessionState{Source: "claude", Status: "idle", LastStop: ms - 1_000, LastTurnMs: 4_000, LastActivity: ms - 1_000})
	write("old", state.SessionState{Source: "claude", Status: "idle", LastStop: ms - 5*60_000, LastTurnMs: 60_000, LastActivity: ms - 5*60_000})
	write("again", state.SessionState{Source: "claude", Status: "working", LastStop: ms - 2_000, LastTurnMs: 60_000, LastActivity: ms})

	got := listFinished(config.Default(), now)
	if len(got) != 2 || got[0].Source != "codex" || got[1].Source != "claude" {
		t.Fatalf("finished = %+v", got)
	}
	if got[1].Project != "api" || got[1].TurnMs != 95_000 || got[1].HostAppPID != 42 || got[1].ID == "" {
		t.Fatalf("claude finish = %+v", got[1])
	}

	off := false
	cfg := config.Default()
	cfg.Notch.FinishAlerts = &off
	if cfg.Notch.WantsFinishAlerts() {
		t.Fatal("FinishAlerts=false should turn the banner off")
	}
	if !config.Default().Notch.WantsFinishAlerts() {
		t.Fatal("finish banner should default to on")
	}
}

func TestListLimitResets(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	ccLim := &limits.Claude{
		FiveHour: &limits.Window{UsedPct: 80, ResetsAt: now.Add(-5 * time.Second).Unix()},
		SevenDay: &limits.Window{UsedPct: 45, ResetsAt: now.Add(-8 * time.Hour).Unix()}, // overnight
	}
	agyLim := &limits.Antigravity{
		GeminiFiveHour: &limits.Window{UsedPct: 0, ResetsAt: now.Add(-time.Minute).Unix()},          // 0% -> ignored
		GeminiSevenDay: &limits.Window{UsedPct: 50, ResetsAt: now.Add(-10 * 24 * time.Hour).Unix()}, // >7d -> ignored
		ThirdPartyFiveHour: &limits.Window{
			UsedPct:      4,
			ResetsAt:     now.Add(5 * time.Hour).Unix(),
			PrevResetsAt: now.Add(-2 * time.Minute).Unix(),
			PrevUsedPct:  100,
		}, // rolled over
		ThirdPartySevenDay: &limits.Window{UsedPct: 20, ResetsAt: now.Add(24 * time.Hour).Unix()}, // active -> ignored
	}

	got := listLimitResets(config.Default(), ccLim, agyLim, now)
	if len(got) != 3 {
		t.Fatalf("limitResets len = %d, want 3: %+v", len(got), got)
	}
	// Sorted newest ResetAt first: claude-5h (-5s), agy-3p-5h (-2m), claude-7d (-8h).
	if got[0].Source != "claude" || got[0].Window != "5h" || got[0].PrevPct != 80 {
		t.Fatalf("got[0] = %+v", got[0])
	}
	if got[1].Source != "antigravity" || got[1].Pool != "3p" || got[1].Window != "5h" || got[1].PrevPct != 100 {
		t.Fatalf("got[1] = %+v", got[1])
	}
	if got[2].Source != "claude" || got[2].Window != "7d" || got[2].PrevPct != 45 {
		t.Fatalf("got[2] = %+v", got[2])
	}

	// Untracked sources are omitted.
	cfg := config.Default()
	cfg.Sources.Claude = config.BoolPtr(false)
	onlyAgy := listLimitResets(cfg, ccLim, agyLim, now)
	if len(onlyAgy) != 1 || onlyAgy[0].Source != "antigravity" {
		t.Fatalf("expected only antigravity resets, got %+v", onlyAgy)
	}

	// Explicitly tracking jcode still reports Claude and Antigravity subscription limit resets.
	cfg.Sources.Jcode = config.BoolPtr(true)
	withJcode := listLimitResets(cfg, ccLim, agyLim, now)
	if len(withJcode) != 3 {
		t.Fatalf("expected claude resets when jcode is tracked, got %+v", withJcode)
	}
	cfg.Sources.Antigravity = config.BoolPtr(false)
	jcodeOnly := listLimitResets(cfg, ccLim, agyLim, now)
	if len(jcodeOnly) != 3 {
		t.Fatalf("expected claude + antigravity resets when only jcode is tracked, got %+v", jcodeOnly)
	}

	// Config default and opt-out.
	if !config.Default().Notch.WantsLimitResetAlerts() {
		t.Fatal("limit reset banner should default to on")
	}
	cfg.Notch.LimitResetAlerts = config.BoolPtr(false)
	if cfg.Notch.WantsLimitResetAlerts() {
		t.Fatal("LimitResetAlerts=false should turn the banner off")
	}
}

// A permission prompt whose hook is waiting for an answer carries the
// request id and the exact command, only while decisions are on and the
// wait hasn't ended.
func TestListAttentionDecidable(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "state")
	_ = os.MkdirAll(dir, 0o755)
	t.Setenv("VIBE_RPC_STATE_DIR", dir)
	t.Setenv("CLAUDE_RPC_STATE_DIR", filepath.Join(tmp, "none"))
	now := time.Now()
	ms := now.UnixMilli()
	write := func(id string, st state.SessionState) {
		b, _ := json.Marshal(st)
		_ = os.WriteFile(filepath.Join(dir, "state-"+id+".json"), b, 0o644)
	}
	perm := func(cwd string, until int64) state.SessionState {
		return state.SessionState{Source: "claude", Status: "notification", Cwd: cwd, AttentionKind: "permission",
			AttentionText: "Claude needs your permission: make", LastNotification: ms - 1_000, LastActivity: ms - 1_000,
			DecisionID: "abcdefghijklmnopqrstuvwxyz", DecisionTool: "Bash", DecisionDetail: "make deploy", DecisionUntil: until}
	}
	write("open", perm("/w/open", ms+20_000))
	write("ended", perm("/w/ended", ms-1))

	cfg := config.Default()
	cfg.Decisions.Enabled = true
	byProject := map[string]notchAttention{}
	for _, a := range listAttention(cfg, now) {
		byProject[a.Project] = a
	}
	if a := byProject["open"]; !a.Decidable || a.RequestID != "abcdefghijklmnopqrstuvwxyz" || a.Tool != "Bash" || a.Detail != "make deploy" || a.DecideBy != ms+20_000 {
		t.Fatalf("open prompt = %+v", a)
	}
	if a := byProject["ended"]; a.Decidable || a.RequestID != "" || a.Detail != "" {
		t.Fatalf("a prompt whose wait ended must fall back to Jump: %+v", a)
	}
	for _, a := range listAttention(config.Default(), now) {
		if a.Decidable {
			t.Fatalf("decisions off, but %+v is decidable", a)
		}
	}
	// Old apps decode by field name: an undecidable alert adds no new keys.
	b, _ := json.Marshal(byProject["ended"])
	if strings.Contains(string(b), "decidable") || strings.Contains(string(b), "requestId") {
		t.Fatalf("undecidable alert JSON = %s", b)
	}
}

func TestSettingsDecisions(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_CONFIG", filepath.Join(tmp, "config.json"))
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	orig := applyNotchToggle
	applyNotchToggle = func(bool) error { return nil }
	defer func() { applyNotchToggle = orig }()
	h := NewHandler()

	form := baseSettingsForm()
	form.Set("decisions_section", "1")
	form.Set("decisionsEnabled", "on")
	form.Set("decisionsTimeoutSec", "45")
	postSettings(t, h, "/settings/save", form)
	if d := config.Load().Decisions; !d.Enabled || d.TimeoutSec != 45 {
		t.Fatalf("saved decisions = %+v", d)
	}
	form.Del("decisionsEnabled")
	postSettings(t, h, "/settings/save", form)
	if config.Load().Decisions.Enabled {
		t.Fatal("decisions should be off after saving unchecked")
	}
	// Forms without the section never turn it on or off.
	form.Set("decisionsEnabled", "on")
	postSettings(t, h, "/settings/save", form)
	postSettings(t, h, "/settings/save", baseSettingsForm())
	if !config.Load().Decisions.Enabled {
		t.Fatal("a save without decisions_section changed the setting")
	}
}
