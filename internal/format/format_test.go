package format

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

func TestFmtNum(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "0"},
		{7, "7"},
		{999, "999"},
		{-999, "-999"},
		{1000, "1.0k"},
		{1049, "1.0k"},
		{1050, "1.1k"}, // %.1f rounds half to even on the binary value; 1.05 is just above
		{12_345, "12.3k"},
		{-1500, "-1.5k"},
		{999_949, "999.9k"},
		{999_950, "1.00M"}, // would print 1000.0k: rolls over to the next tier
		{1_234_567, "1.23M"},
		{999_995_000, "1.00B"},
		{2_500_000_000, "2.50B"},
		{3_000_000_000_000, "3.00T"},
		{5_000_000_000_000_000, "5000.00T"},
	}
	for _, tc := range tests {
		if got := FmtNum(tc.in); got != tc.want {
			t.Errorf("FmtNum(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFmtHours(t *testing.T) {
	const min = int64(60_000)
	tests := []struct {
		ms   int64
		want string
	}{
		{-1, "0h"},
		{0, "0h"},
		{29_999, "0m"},
		{30_000, "1m"},
		{45 * min, "45m"},
		{59 * min, "59m"},
		{59*min + 30_000, "1.0h"}, // rounds up to 60 minutes
		{90 * min, "1.5h"},
		{9*60*min + 54*min, "9.9h"},
		{10 * 60 * min, "10h"},
		{125 * 60 * min, "125h"},
	}
	for _, tc := range tests {
		if got := FmtHours(tc.ms); got != tc.want {
			t.Errorf("FmtHours(%d) = %q, want %q", tc.ms, got, tc.want)
		}
	}
}

func TestFmtDuration(t *testing.T) {
	tests := []struct {
		ms   int64
		want string
	}{
		{0, "0s"},
		{-5, "0s"},
		{999, "0s"},
		{1_000, "1s"},
		{59_999, "59s"},
		{60_000, "1m 0s"},
		{125_000, "2m 5s"},
		{3_600_000, "1h 0m"},
		{3_725_000, "1h 2m"},
		{26 * 3_600_000, "26h 0m"},
	}
	for _, tc := range tests {
		if got := FmtDuration(tc.ms); got != tc.want {
			t.Errorf("FmtDuration(%d) = %q, want %q", tc.ms, got, tc.want)
		}
	}
}

func TestFmtToolElapsed(t *testing.T) {
	tests := []struct {
		ms   int64
		want string
	}{
		{0, ""},
		{4_999, "4s"},
		{59_000, "59s"},
		{60_000, "1.0min"},
		{90_000, "1.5min"},
		{9*60_000 + 59_000, "10.0min"},
		{10 * 60_000, "10min"},
		{59 * 60_000, "59min"},
		{3_600_000, "1h 0m"},
		{3_600_000 + 15*60_000, "1h 15m"},
	}
	for _, tc := range tests {
		if got := fmtToolElapsed(tc.ms); got != tc.want {
			t.Errorf("fmtToolElapsed(%d) = %q, want %q", tc.ms, got, tc.want)
		}
	}
}

func TestFmtLinesNetAndPlural(t *testing.T) {
	for _, tc := range []struct {
		n    int
		want string
	}{{0, "0"}, {12, "+12"}, {-12, "−12"}, {1500, "+1.5k"}, {-2500, "−2.5k"}} {
		if got := fmtLinesNet(tc.n); got != tc.want {
			t.Errorf("fmtLinesNet(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
	for _, tc := range []struct {
		n          int
		sing, plur string
		want       string
	}{
		{0, "prompt", "prompts", "0 prompts"},
		{1, "prompt", "prompts", "1 prompt"},
		{2, "edit", "", "2 edits"},
		{1, "file read", "file reads", "1 file read"},
		{1200, "tool call", "tool calls", "1.2k tool calls"},
	} {
		if got := plural(tc.n, tc.sing, tc.plur); got != tc.want {
			t.Errorf("plural(%d, %q, %q) = %q, want %q", tc.n, tc.sing, tc.plur, got, tc.want)
		}
	}
}

func TestHumanModel(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", "Antigravity"},
		{"  ", "Antigravity"},
		{"auto", "Antigravity"},
		{"AUTO", "Antigravity"},
		// Claude.
		{"claude-opus-4-5-20251101", "Opus 4.5"},
		{"claude-opus-4-1", "Opus 4.1"},
		{"claude-opus-4-1-20250805", "Opus 4.1"},
		// A date suffix is not a minor version.
		{"claude-sonnet-4-20250514", "Sonnet 4"},
		{"claude-opus-4-20250514", "Opus 4"},
		{"claude-opus-4-5-20251101[1m]", "Opus 4.5"},
		{"claude-sonnet-4.5", "Sonnet 4.5"},
		{"claude-haiku-4-5", "Haiku 4.5"},
		{"claude-sonnet-4.6", "Sonnet 4.6"},
		{"claude-opus-5", "Opus 5"},
		{"claude-fable-5[1m]", "Fable 5"},
		{"us.anthropic.claude-opus-4-7-v1:0", "Opus 4.7"},
		{"opus", "Opus"},
		{"FABLE", "Fable"},
		{"mythos", "Mythos"},
		{"claude", "Claude"},
		// Agent names.
		{"codex", "Codex"},
		{"copilot", "Copilot"},
		{"jcode", "jcode"},
		{"opencode", "OpenCode"},
		// Antigravity tiers.
		{"flash", "Gemini Flash"},
		{"flash_lite", "Gemini Flash Lite"},
		{"flash-lite", "Gemini Flash Lite"},
		{"pro", "Gemini Pro"},
		{"neon", "Gemini Neon"},
		// Gemini.
		{"gemini", "Gemini"},
		{"gemini-2.5-pro", "Gemini 2.5 Pro"},
		{"gemini-2.5-flash-lite", "Gemini 2.5 Flash Lite"},
		{"gemini-3-pro-preview", "Gemini 3 Pro"},
		{"gemini-3-flash-high", "Gemini 3 Flash (High)"},
		{"gemini-2.0-flash-exp-20250101", "Gemini 2.0 Flash"},
		{"gemini-pro-latest", "Gemini Pro"},
		// Anything else is title-cased.
		{"gpt-5_codex", "Gpt 5 Codex"},
		{"glm-4.6", "Glm 4.6"},
	}
	for _, tc := range tests {
		if got := HumanModel(tc.in); got != tc.want {
			t.Errorf("HumanModel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHumanTool(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", ""},
		{"view_file", "Read"},
		{"run_command", "Shell"},
		{"grep_search", "Grep"},
		{"Bash", "Bash"},
		{"Edit", "Edit"},
		{"mcp__github__create_issue", "github:create_issue"},
		{"mcp__claude_ai_Gmail__search", "Gmail:search"},
		{"mcp__plugin_x_srv__tool", "plugin_x_srv:tool"},
		{"mcp__solo", "solo"},
		{"browser_click", "Browser:click"},
		{"some_snake_tool", "SomeSnakeTool"},
	}
	for _, tc := range tests {
		if got := HumanTool(tc.in); got != tc.want {
			t.Errorf("HumanTool(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHumanProject(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", ""},
		{"/Users/alice/code/vibe-rpc", "vibe-rpc"},
		{`C:\Users\alice\code\site`, "site"},
		{"-Users-alice-code-app", "app"},
		{"-home-bob-proj", "proj"},
		{"-tmp-scratch", "scratch"},
		{"plain-name", "plain-name"},
		{"/work/report-2026-01-15", "report"},
	}
	for _, tc := range tests {
		got := HumanProject(tc.in)
		if tc.in == `C:\Users\alice\code\site` && filepath.Separator == '/' {
			// filepath.Base doesn't split on backslashes off Windows.
			continue
		}
		if got != tc.want {
			t.Errorf("HumanProject(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestStatusVerbose(t *testing.T) {
	tests := []struct {
		status, tool string
		idle         int64
		want         string
	}{
		{"working", "Edit", 0, "Using Edit"},
		{"working", "", 0, "Working"},
		{"thinking", "", 0, "Thinking"},
		{"compacting", "", 0, "Compacting context"},
		{"dual", "", 0, "Dual wielding"},
		{"notification", "", 0, "Waiting on you"},
		{"idle", "", 0, "Standing by"},
		{"idle", "", 60_000, "Standing by"},
		{"idle", "", 61_000, "Idle · 1m"},
		{"idle", "", 59 * 60_000, "Idle · 59m"},
		{"idle", "", 125 * 60_000, "Idle · 2h"},
		{"stale", "", 0, "Away"},
		{"shipped", "", 0, "shipped"},
		{"", "", 0, "Active"},
	}
	for _, tc := range tests {
		if got := StatusVerbose(tc.status, tc.tool, tc.idle); got != tc.want {
			t.Errorf("StatusVerbose(%q, %q, %d) = %q, want %q", tc.status, tc.tool, tc.idle, got, tc.want)
		}
	}
}

func TestLooksLikeUsernameLeak(t *testing.T) {
	t.Setenv("HOME", "/Users/Alice")
	t.Setenv("USERPROFILE", `C:\Users\alice`)
	t.Setenv("USER", "alice")
	t.Setenv("USERNAME", "")
	tests := []struct {
		cwd  string
		want bool
	}{
		{"", false},
		{"/Users/Alice", true},
		{"/users/alice/", true},
		{`C:\Users\alice`, true},
		{"/Users/Alice/code/project", false},
		{"/srv/alice", true}, // folder named after the user
		{"/srv/alice-tools", false},
	}
	for _, tc := range tests {
		if got := looksLikeUsernameLeak(tc.cwd); got != tc.want {
			t.Errorf("looksLikeUsernameLeak(%q) = %v, want %v", tc.cwd, got, tc.want)
		}
	}
}

func TestPrettyFilePath(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", ""},
		{"main.go", "main.go"},
		{"/a/b/c.go", "a/b/c.go"},
		{"/Users/alice/code/app/src/index.ts", "app/src/index.ts"},
		{`C:\code\app\src\main.rs`, "app/src/main.rs"},
		{"a//b///c", "a/b/c"},
	}
	for _, tc := range tests {
		if got := prettyFilePath(tc.in); got != tc.want {
			t.Errorf("prettyFilePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFillTemplate(t *testing.T) {
	vars := map[string]any{
		"project": "vibe-rpc",
		"model":   "Opus 4.5",
		"tokens":  int64(1234),
		"empty":   " ",
		"blank":   "",
		"nilval":  nil,
		"cost":    1.5,
	}
	tests := []struct{ tpl, want string }{
		{"", ""},
		{"plain text", "plain text"},
		{"  {project}  ", "vibe-rpc"},
		{"{project} on {model}", "vibe-rpc on Opus 4.5"},
		{"{tokens} tokens · ${cost}", "1234 tokens · $1.5"},
		// Unknown placeholders are left as-is.
		{"{unknown} · {project}", "{unknown} · vibe-rpc"},
		{"{nilval}x", "x"},
		// Empty segments around the separator collapse.
		{"{blank} · {project} · {blank}", "vibe-rpc"},
		{"{project}·{model}", "vibe-rpc · Opus 4.5"},
		{"{empty} · {blank}", ""},
		{"{project} ·  · {model}", "vibe-rpc · Opus 4.5"},
		// Placeholder syntax only matches word characters.
		{"{not-a-var} {project}", "{not-a-var} vibe-rpc"},
	}
	for _, tc := range tests {
		if got := FillTemplate(tc.tpl, vars); got != tc.want {
			t.Errorf("FillTemplate(%q) = %q, want %q", tc.tpl, got, tc.want)
		}
	}
}

func TestFramePasses(t *testing.T) {
	vars := map[string]any{
		"str": "x", "emptyStr": "",
		"i": 1, "zeroI": 0,
		"i64": int64(2), "zeroI64": int64(0),
		"f": 0.5, "zeroF": 0.0,
		"t": true, "f2": false,
		"nil":   nil,
		"other": []string{},
	}
	tests := []struct {
		req  config.Requires
		want bool
	}{
		{nil, true},
		{config.Requires{"str", "i", "i64", "f", "t", "other"}, true},
		{config.Requires{"emptyStr"}, false},
		{config.Requires{"zeroI"}, false},
		{config.Requires{"zeroI64"}, false},
		{config.Requires{"zeroF"}, false},
		{config.Requires{"f2"}, false},
		{config.Requires{"nil"}, false},
		{config.Requires{"missing"}, false},
		{config.Requires{"str", "missing"}, false},
	}
	for _, tc := range tests {
		if got := FramePasses(config.Frame{Requires: tc.req}, vars); got != tc.want {
			t.Errorf("FramePasses(%v) = %v, want %v", tc.req, got, tc.want)
		}
	}
}

func TestActiveAgents(t *testing.T) {
	if ActiveAgents(nil) != nil {
		t.Fatal("ActiveAgents(nil) != nil")
	}
	agg := &scanner.Aggregate{BySource: map[string]*scanner.SourceStats{
		"jcode":       {Sessions: 1},
		"claude":      {ActiveMs: 10},
		"antigravity": {},
		"codex":       nil,
	}}
	got := strings.Join(ActiveAgents(agg), ",")
	if got != "claude,jcode" {
		t.Fatalf("ActiveAgents = %q, want claude,jcode (display order)", got)
	}
}

// buildVarsEnv isolates BuildVars from the real user: no username match,
// HOME at a temp dir.
func buildVarsEnv(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("USER", "nobody-test-user")
	t.Setenv("USERNAME", "nobody-test-user")
	return home
}

func TestBuildVarsSession(t *testing.T) {
	buildVarsEnv(t)
	cwd := filepath.Join(t.TempDir(), "my-app")
	now := time.Now().UnixMilli()
	st := state.SessionState{
		Source:       "claude",
		Status:       "working",
		Model:        "claude-opus-4-5-20251101",
		Cwd:          cwd,
		CurrentTool:  "mcp__github__create_issue",
		CurrentFile:  "/x/y/src/pkg/main.go",
		SessionStart: now - 90*60_000,
		Messages:     1,
		Tools:        3,
		FilesEdited:  []string{"a", "b"},
		FilesRead:    []string{"c"},
		Tokens:       state.Tokens{Input: 1000, Output: 500, CacheRead: 8000, CacheWrite: 500},
	}
	v := BuildVars(st, config.Config{}, nil)

	want := map[string]any{
		"source":              "claude",
		"sourcePretty":        "Claude Code",
		"project":             "my-app",
		"cwd":                 cwd,
		"modelPretty":         "Opus 4.5",
		"appName":             "Antigravity",
		"statusVerbose":       "Using github:create_issue",
		"statusIcon":          "working",
		"currentToolPretty":   "github:create_issue",
		"currentFilePretty":   "src/pkg/main.go",
		"fileName":            "main.go",
		"fileExt":             ".go",
		"fileLang":            "Go",
		"fileLangUpper":       "GO",
		"tokens":              int64(10_000),
		"tokensFmt":           "10.0k",
		"tokensLabel":         "10.0k tokens",
		"messagesLabel":       "1 prompt",
		"toolsLabel":          "3 tool calls",
		"filesEditedLabel":    "2 edits",
		"filesReadLabel":      "1 file read",
		"durationHours":       "1.5h",
		"claudeProject":       "my-app",
		"claudeModel":         "Opus 4.5",
		"claudeFile":          "src/pkg/main.go",
		"agyModel":            "Antigravity",
		"agyProject":          "",
		"dualModels":          "Antigravity + Opus 4.5",
		"dualTargets":         "src/pkg/main.go",
		"streakLabel":         "no streak",
		"allCachePctLabel":    "",
		"gitBranch":           "",
		"gitRepo":             "my-app",
		"sessionMilestoneHit": 0,
		"empty":               " ",
	}
	for k, w := range want {
		if got := v[k]; got != w {
			t.Errorf("vars[%q] = %#v, want %#v", k, got, w)
		}
	}
	if d, _ := v["duration"].(string); !strings.HasPrefix(d, "1h 30m") {
		t.Errorf("duration = %q, want 1h 30m", d)
	}
}

func TestBuildVarsPrivacyMasksHomeAndUsername(t *testing.T) {
	home := buildVarsEnv(t)
	cfg := config.Config{AppName: "MyEditor"}

	for _, cwd := range []string{home, home + "/", filepath.Join(t.TempDir(), "nobody-test-user")} {
		st := state.SessionState{
			Source:     "antigravity",
			Status:     "idle",
			Cwd:        cwd,
			AgySession: &state.SessionSnapshot{Cwd: cwd, Model: "gemini-3-pro"},
		}
		v := BuildVars(st, cfg, nil)
		if v["project"] != "MyEditor" || v["projectPretty"] != "MyEditor" {
			t.Errorf("cwd %q: project = %v, want app name", cwd, v["project"])
		}
		if v["cwd"] != "" {
			t.Errorf("cwd %q leaked as cwd var %q", cwd, v["cwd"])
		}
		if v["agyProject"] != "MyEditor" {
			t.Errorf("cwd %q: agyProject = %v", cwd, v["agyProject"])
		}
		if v["gitRepo"] != "" || v["gitBranch"] != "" {
			t.Errorf("cwd %q: gitRepo=%q gitBranch=%q, want empty", cwd, v["gitRepo"], v["gitBranch"])
		}
		for k, val := range v {
			if s, ok := val.(string); ok && strings.Contains(s, "nobody-test-user") {
				t.Errorf("cwd %q: var %s = %q leaks the username", cwd, k, s)
			}
		}
	}

	// Dual sessions are masked the same way.
	st := state.SessionState{
		Status: "dual",
		DualSessions: []state.SessionSnapshot{
			{Source: "claude", Cwd: home},
			{Source: "codex", Cwd: filepath.Join(t.TempDir(), "visible")},
		},
	}
	v := BuildVars(st, cfg, nil)
	if got := v["dualProjects"]; got != "MyEditor & visible" {
		t.Errorf("dualProjects = %v", got)
	}
	if got := v["dualModels"]; got != "Claude Code + Codex" {
		t.Errorf("dualModels = %v", got)
	}
}

func TestBuildVarsAggregate(t *testing.T) {
	buildVarsEnv(t)
	nowMs := time.Now().UnixMilli()
	today := scanner.DayKey(nowMs)
	week := scanner.WeekKey(nowMs)
	days := 3
	agg := &scanner.Aggregate{
		InputTokens: 1000, OutputTokens: 1000, CacheReadTokens: 6000, CacheWriteTokens: 2000,
		ActiveMs: 3 * 3_600_000, Sessions: 1, UserMessages: 1500, ToolCalls: 42,
		EstimatedCost: 12.345, Streak: 14, LongestStreak: 20, DaysSinceFirst: 100,
		LinesAdded: 1200, LinesRemoved: 200, LinesNet: -50,
		ByDay: map[string]*scanner.DayBucket{
			today:        {ActiveMs: 2 * 3_600_000, UserMessages: 7, InputTokens: 100, OutputTokens: 50, Cost: 0.5},
			"1999-01-01": {Cost: 1000},
		},
		ByWeek: map[string]*scanner.DayBucket{week: {ActiveMs: 5 * 3_600_000, UserMessages: 30}},
		Languages: map[string]*scanner.LangStats{
			"Go": {Edits: 10}, "Rust": {Edits: 30}, "Nil": nil,
		},
		ModelSplit: []scanner.ModelSplitEntry{
			{Model: "opus-4-5", CostPct: 0.7},
			{Model: "gemini-3-pro", CostPct: 0.2},
			{Model: "haiku-4-5", CostPct: 0.06},
			{Model: "sonnet-4-5", CostPct: 0.04},
		},
		TopEditedFiles: []scanner.HotspotFile{{Path: "/repo/internal/server.go", Count: 9, DaysSinceLastEdit: &days}},
		BySource:       map[string]*scanner.SourceStats{"claude": {Sessions: 4, ActiveMs: 3_600_000}},
	}
	cfg := config.Config{Goals: config.GoalsConfig{DailyHours: 4}, Budget: config.BudgetConfig{Monthly: 10}}
	v := BuildVars(state.SessionState{Status: "idle"}, cfg, agg)

	want := map[string]any{
		"allTokens":           int64(10_000),
		"allTokensFmt":        "10.0k",
		"allFreshTokens":      int64(2000),
		"allCachePct":         80,
		"allCachePctLabel":    "80% from cache",
		"allHours":            "3.0h",
		"allMessagesFmt":      "1.5k",
		"allSessionsLabel":    "1 session",
		"allCostFmt":          "$12.35",
		"todayHours":          "2.0h",
		"todayPromptsLabel":   "7 prompts",
		"todayTokens":         int64(150),
		"todayCostFmt":        "$0.50",
		"weekHours":           "5.0h",
		"weekPromptsLabel":    "30 prompts",
		"streak":              14,
		"streakLabel":         "14-day streak",
		"streakIsMilestone":   1,
		"daysSinceFirstLabel": "Day 100",
		"topLanguage":         "Rust",
		"topLanguageEdits":    30,
		"modelSplitLabel":     "Opus 4.5 70% · Gemini 3 Pro 20% · Haiku 4.5 6%",
		"topEditedFile":       "server.go",
		"topEditedCountLabel": "9 edits",
		"topEditedAgeLabel":   "3d since last edit",
		"linesAddedFmt":       "1.2k",
		"linesNetFmt":         "−50",
		"claudeSessions":      4,
		"claudeHours":         "1.0h",
		"agySessions":         0,
		"goalLabel":           "2.0h / 4h · 50%",
		"goalHit":             0,
	}
	for k, w := range want {
		if got := v[k]; got != w {
			t.Errorf("vars[%q] = %#v, want %#v", k, got, w)
		}
	}
	// Only this month's spend counts toward the budget.
	if got := v["budgetLabel"]; got != "$0.50 / $10.00 · 5%" {
		t.Errorf("budgetLabel = %v", got)
	}
}

func TestBuildVarsGoals(t *testing.T) {
	buildVarsEnv(t)
	nowMs := time.Now().UnixMilli()
	agg := &scanner.Aggregate{
		ByDay:  map[string]*scanner.DayBucket{scanner.DayKey(nowMs): {ActiveMs: 3_600_000, UserMessages: 25}},
		ByWeek: map[string]*scanner.DayBucket{scanner.WeekKey(nowMs): {ActiveMs: 30 * 3_600_000}},
	}
	tests := []struct {
		goals   config.GoalsConfig
		label   string
		goalHit int
	}{
		{config.GoalsConfig{}, "", 0},
		{config.GoalsConfig{DailyHours: 0.5}, "1.0h / 0.5h · 200%", 1},
		{config.GoalsConfig{DailyPrompts: 50}, "25 / 50 prompts · 50%", 0},
		{config.GoalsConfig{DailyPrompts: 25}, "25 / 25 prompts · 100%", 1},
		{config.GoalsConfig{WeeklyHours: 20}, "30h / 20h this week · 150%", 1},
		// Daily hours win over the others.
		{config.GoalsConfig{DailyHours: 2, DailyPrompts: 1, WeeklyHours: 1}, "1.0h / 2h · 50%", 0},
		// Capped at 999%.
		{config.GoalsConfig{DailyHours: 0.01}, "1.0h / 0.01h · 999%", 1},
	}
	for _, tc := range tests {
		v := BuildVars(state.SessionState{}, config.Config{Goals: tc.goals}, agg)
		if v["goalLabel"] != tc.label || v["goalHit"] != tc.goalHit {
			t.Errorf("goals %+v: goalLabel=%q goalHit=%v, want %q %v", tc.goals, v["goalLabel"], v["goalHit"], tc.label, tc.goalHit)
		}
	}
}

func TestBuildVarsJustShippedAndSources(t *testing.T) {
	buildVarsEnv(t)
	shipped := []struct {
		kind, branch, want string
	}{
		{"push", "main", "Pushed to main"},
		{"push", "", "Pushed"},
		{"commit", "dev", "Committed on dev"},
		{"commit", "", "Committed"},
		{"pr", "x", "Opened a pull request"},
		{"issue", "", "Opened an issue"},
		{"tag", "v1.2.0", "Tagged v1.2.0"},
		{"tag", "", "Tagged a release"},
		{"", "", ""},
	}
	for _, tc := range shipped {
		v := BuildVars(state.SessionState{JustShippedKind: tc.kind, JustShippedBranch: tc.branch}, config.Config{}, nil)
		if v["justShippedLabel"] != tc.want {
			t.Errorf("ship %s/%s: label = %q, want %q", tc.kind, tc.branch, v["justShippedLabel"], tc.want)
		}
	}

	sources := []struct {
		name string
		st   state.SessionState
		want string
	}{
		{"no live sources", state.SessionState{Source: "codex"}, "Codex"},
		{"one active", state.SessionState{ActiveSources: []string{"jcode"}}, "jcode"},
		{"agy and claude", state.SessionState{ActiveSources: []string{"claude", "gemini"}}, "Antigravity & Claude"},
		{"three", state.SessionState{ActiveSources: []string{"codex", "claude", "copilot"}}, "Claude Code & Codex & Copilot"},
		{"legacy flags", state.SessionState{AntigravityActive: true, ClaudeActive: true}, "Antigravity & Claude"},
		{"live sessions", state.SessionState{LiveSessions: []state.LiveSession{{Source: "opencode"}, {Source: ""}}}, "Antigravity & OpenCode"},
	}
	for _, tc := range sources {
		v := BuildVars(tc.st, config.Config{}, nil)
		if v["sourcesActiveLabel"] != tc.want {
			t.Errorf("%s: sourcesActiveLabel = %q, want %q", tc.name, v["sourcesActiveLabel"], tc.want)
		}
	}
}

func TestBuildVarsTimers(t *testing.T) {
	buildVarsEnv(t)
	now := time.Now().UnixMilli()

	v := BuildVars(state.SessionState{Status: "idle", LastActivity: now - 5*60_000 - 500}, config.Config{}, nil)
	if v["statusVerbose"] != "Idle · 5m" {
		t.Errorf("idle statusVerbose = %q", v["statusVerbose"])
	}

	v = BuildVars(state.SessionState{Status: "working", ToolStartedAt: now - 2_000}, config.Config{}, nil)
	if v["toolElapsed"] != "" {
		t.Errorf("toolElapsed under 5s = %q, want empty", v["toolElapsed"])
	}
	v = BuildVars(state.SessionState{Status: "working", ToolStartedAt: now - 90_500}, config.Config{}, nil)
	if v["toolElapsed"] != "1.5min" {
		t.Errorf("toolElapsed = %q, want 1.5min", v["toolElapsed"])
	}

	v = BuildVars(state.SessionState{Status: "working", SessionStart: now - 2*3_600_000 - 60_000}, config.Config{}, nil)
	if v["sessionMilestoneHit"] != 1 || v["sessionMilestoneLabel"] != "2-hour session" {
		t.Errorf("milestone = %v %q", v["sessionMilestoneHit"], v["sessionMilestoneLabel"])
	}
	v = BuildVars(state.SessionState{Status: "working", SessionStart: now - 2*3_600_000 - 10*60_000}, config.Config{}, nil)
	if v["sessionMilestoneHit"] != 0 {
		t.Errorf("milestone 10 minutes past 2h should not fire")
	}
	v = BuildVars(state.SessionState{Status: "stale", SessionStart: now - 3_600_000 - 1000}, config.Config{}, nil)
	if v["sessionMilestoneHit"] != 0 {
		t.Errorf("stale session should not fire milestones")
	}
}

func TestBuildVarsStatusIconAndCompactLabel(t *testing.T) {
	buildVarsEnv(t)
	cfg := config.Config{StatusIcons: map[string]string{"thinking": "brain"}}
	if v := BuildVars(state.SessionState{Status: "thinking"}, cfg, nil); v["statusIcon"] != "brain" {
		t.Errorf("statusIcon = %v", v["statusIcon"])
	}
	for trig, want := range map[string]string{"manual": "manual compaction", "auto": "auto-compaction", "": "context squeeze"} {
		if v := BuildVars(state.SessionState{CompactTrigger: trig}, config.Config{}, nil); v["compactTriggerLabel"] != want {
			t.Errorf("compactTrigger %q label = %v, want %q", trig, v["compactTriggerLabel"], want)
		}
	}
}

func TestBuildVarsFillTemplateRoundTrip(t *testing.T) {
	buildVarsEnv(t)
	cwd := filepath.Join(t.TempDir(), "shop")
	st := state.SessionState{Source: "codex", Status: "thinking", Model: "gpt-5", Cwd: cwd, Messages: 2}
	v := BuildVars(st, config.Config{}, nil)
	got := FillTemplate("{statusVerbose} · {project} · {tokensLabel} · {messagesLabel}", v)
	if got != "Thinking · shop · 2 prompts" {
		t.Fatalf("filled = %q", got)
	}
}

func TestApplyShippedAndTrigger(t *testing.T) {
	now := time.Now().UnixMilli()
	cfg := config.Config{ShippedFrameSec: 60}
	if got := ApplyShipped(state.SessionState{Status: "idle", JustShipped: now - 10_000}, cfg).Status; got != "shipped" {
		t.Errorf("recent ship status = %q", got)
	}
	if got := ApplyShipped(state.SessionState{Status: "idle", JustShipped: now - 120_000}, cfg).Status; got != "idle" {
		t.Errorf("old ship status = %q", got)
	}
	if got := ApplyShipped(state.SessionState{Status: "stale", JustShipped: now}, cfg).Status; got != "stale" {
		t.Errorf("stale ship status = %q", got)
	}
	if got := ApplyShipped(state.SessionState{Status: "idle", JustShipped: now}, config.Config{}).Status; got != "idle" {
		t.Errorf("disabled ship frame status = %q", got)
	}

	tf := &state.TriggerFrame{}
	tcfg := config.Config{Triggers: []config.TriggerConfig{{Match: "x"}}}
	st := ApplyTrigger(state.SessionState{Status: "working", MatchedTrigger: tf, MatchedTriggerAt: now - 5_000}, tcfg)
	if st.Status != "trigger" || st.TriggerFrame == nil {
		t.Errorf("trigger not applied: %+v", st.Status)
	}
	if ApplyTrigger(state.SessionState{Status: "working", MatchedTrigger: tf, MatchedTriggerAt: now - 30_000}, tcfg).Status != "working" {
		t.Error("expired trigger applied (default window 20s)")
	}
	if ApplyTrigger(state.SessionState{Status: "shipped", MatchedTrigger: tf, MatchedTriggerAt: now}, tcfg).Status != "shipped" {
		t.Error("trigger overrode shipped")
	}
	if ApplyTrigger(state.SessionState{Status: "working", MatchedTrigger: tf, MatchedTriggerAt: now}, config.Config{}).Status != "working" {
		t.Error("trigger applied without configured triggers")
	}
}

func TestApplyIdle(t *testing.T) {
	now := time.Now().UnixMilli()
	alive := true
	cfg := config.Config{IdleThresholdSec: 60, StaleSessionMin: 10, NotificationWindowSec: 8}
	tests := []struct {
		name string
		st   state.SessionState
		cfg  config.Config
		want string
	}{
		{"fresh activity stays working", state.SessionState{Status: "working", LastActivity: now - 1000}, cfg, "working"},
		{"idle past threshold with process", state.SessionState{Status: "working", LastActivity: now - 2*60_000, AgentProcessAlive: &alive}, cfg, "idle"},
		{"idle past threshold, nothing open", state.SessionState{Status: "working", LastActivity: now - 2*60_000}, cfg, "stale"},
		{"idle when open keeps idle", state.SessionState{Status: "working", LastActivity: now - 2*60_000}, config.Config{IdleThresholdSec: 60, StaleSessionMin: 10, IdleWhenOpen: true}, "idle"},
		{"stale after stale window", state.SessionState{Status: "working", LastActivity: now - 20*60_000}, cfg, "stale"},
		{"stale window with process alive", state.SessionState{Status: "working", LastActivity: now - 20*60_000, AgentProcessAlive: &alive}, cfg, "idle"},
		{"agent closed", state.SessionState{Status: "working", LastActivity: now, AgentClosed: true}, cfg, "stale"},
		{"recent notification kept", state.SessionState{Status: "notification", LastActivity: now, LastNotification: now - 1000}, cfg, "notification"},
		{"old notification decays", state.SessionState{Status: "notification", LastActivity: now - 2*60_000, LastNotification: now - 60_000, AgentProcessAlive: &alive}, cfg, "idle"},
	}
	for _, tc := range tests {
		if got := ApplyIdle(tc.st, tc.cfg).Status; got != tc.want {
			t.Errorf("%s: status = %q, want %q", tc.name, got, tc.want)
		}
	}

	// A closed agent hands over to another live session in a different cwd.
	st := state.SessionState{
		Status: "working", Cwd: "/a", AgentClosed: true, LastActivity: now,
		LiveSessions: []state.LiveSession{{Source: "codex", Cwd: "/b", Mtime: now - 1000, Path: "/t.jsonl"}},
	}
	got := ApplyIdle(st, cfg)
	if got.Status != "working" || !got.Borrowed || got.Cwd != "/b" || got.Source != "codex" {
		t.Errorf("borrow: %+v", got)
	}

	// Staleness wipes session details.
	wiped := ApplyIdle(state.SessionState{Status: "working", LastActivity: now - 20*60_000, Cwd: "/secret", Messages: 5, CurrentFile: "f"}, cfg)
	if wiped.Cwd != "" || wiped.Messages != 0 || wiped.CurrentFile != "" {
		t.Errorf("stale state not wiped: %+v", wiped)
	}
}
