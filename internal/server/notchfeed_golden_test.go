package server

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
)

// The notch feed's golden fixtures, shared with every client that decodes it:
// VibeNotchCore (macos/VibeNotch, NotchFeedFixtureTests.swift), the Linux
// notch (linux/vibenotch/tests/test_feed_contract.py) and the Android app
// (android/app/src/test/.../NotchFeedFixtureTest.kt). /api/mobile/feed and
// the /api/mobile/stream SSE events send the same NotchFeed, so there's no
// separate mobile fixture.
//
// After changing NotchFeed, fill the new field in fullNotchFeed and
// regenerate:
//
//	go test ./internal/server -run TestNotchFeedGolden -update
//	UPDATE_GOLDEN=1 go test ./internal/server -run TestNotchFeedGolden
var updateGolden = flag.Bool("update", false, "rewrite the golden fixtures in testdata/")

const notchFeedFixtureDir = "../../testdata/notchfeed"

// fixtureNow is the fixed "now" every fixture is built at.
var fixtureNow = time.Date(2026, 6, 1, 14, 30, 0, 0, time.UTC)

func fixtureMs(d time.Duration) int64 { return fixtureNow.Add(d).UnixMilli() }

// minimalNotchFeed is what a fresh install sends once the notch is turned on
// and nothing is tracked yet: the defaults from the same helpers
// BuildNotchFeed uses, empty lists as [].
func minimalNotchFeed() NotchFeed {
	cfg := config.Default()
	return NotchFeed{
		Version: "2.11.2",
		Enabled: true, // `vibe-rpc notch` turns it on
		Edge:    cfg.Notch.DockEdge(),
		Offset:  cfg.Notch.DockOffset(),
		Theme:   cfg.Notch.ThemeName(),
		Display: cfg.Notch.DisplayName(),
		// Quiet during Focus is on by default.
		QuietDuringFocus: cfg.Notch.WantsQuietDuringFocus(),
		Status:           "idle",
		StatusLabel:      "Idle",
		AppName:          cfg.AppName,
		Details:          "Away — no active session",
		State:            "Open " + agentsOr(cfg) + " to start tracking",
		Source:           "antigravity",
		Today:            notchTodayFrom(nil, 0, nil),
		Running:          []notchSession{},
		Usage:            buildUsage(nil, nil, "", nil, "", "", fixtureNow),
		Limits:           buildLimits(buildUsage(nil, nil, "", nil, "", "", fixtureNow), nil, nil, fixtureNow),
		Attention:        []notchAttention{},
		Finished:         []notchFinished{},
		LimitResets:      []notchLimitReset{},
	}
}

// fullNotchFeed has every field set to a non-zero value, so a client that
// reads a key under the wrong name gets a default and its test notices.
// TestNotchFeedFullCoversEveryField fails until a new field is filled here.
func fullNotchFeed() NotchFeed {
	return NotchFeed{
		Version:     "2.11.2",
		Enabled:     true,
		DaemonUp:    true,
		Paused:      true,
		PausedUntil: fixtureMs(45 * time.Minute),
		Edge:        "left",
		Offset:      0.25,
		Theme:       "mono",
		Display:     "focused",
		// true is also the default; it's here so the key is checked.
		QuietDuringFocus: true,

		Status:       "working",
		StatusLabel:  "Editing main.go",
		Active:       true,
		AppName:      "Claude Code",
		Details:      "Editing main.go",
		State:        "demo-app · Opus 4.5",
		Source:       "claude",
		Model:        "Opus 4.5",
		Project:      "demo-app",
		HostApp:      "/Applications/Ghostty.app",
		HostAppPID:   4242,
		SessionStart: fixtureMs(-42 * time.Minute),
		GifPath:      "/tmp/vibe-rpc-fixture/gifs/working.gif",
		GifURL:       "https://example.com/vibe-rpc/working.gif",
		Antigravity:  true,
		Claude:       true,

		Today: notchToday{
			Hours: "3.2h", ActiveMs: 11_520_000, Prompts: 42, Tokens: "1.2M", Cost: "$4.20",
			Streak: 9, GoalLabel: "3.2h / 4h · 80%", GoalPct: 0.8, DualHours: "0.5h",
		},
		Running: []notchSession{
			{Source: "claude", Project: "demo-app", Status: "working", StatusText: "Working",
				Doing: "Editing main.go", Elapsed: "42m", OnDiscord: true,
				HostApp: "/Applications/Ghostty.app", HostAppPID: 4242},
			{Source: "antigravity", Project: "sample-api", Status: "thinking", StatusText: "Thinking",
				Elapsed: "7m", HostApp: "/Applications/Cursor.app", HostAppPID: 4300},
		},
		Usage: notchUsage{
			Claude: claudeUsage{
				Source:    "statusline",
				Session:   &usageWindow{Pct: 0.42, ResetsAt: fixtureMs(2 * time.Hour)},
				Week:      &usageWindow{Pct: 0.91, ResetsAt: fixtureMs(72 * time.Hour)},
				UpdatedAt: fixtureMs(-time.Minute),
			},
			Antigravity: agyUsage{
				Source:         "statusline",
				Pool:           "gemini",
				Session:        &usageWindow{Pct: 0.15, ResetsAt: fixtureMs(3 * time.Hour)},
				Week:           &usageWindow{Pct: 0.33, ResetsAt: fixtureMs(120 * time.Hour)},
				UpdatedAt:      fixtureMs(-2 * time.Minute),
				WindowActiveMs: 5_400_000,
				WindowHours:    "1.5h",
				Pct:            0.3,
			},
		},
		// The same windows as Usage, then Codex and Copilot (a count without
		// its allowance set).
		Limits: []notchLimit{
			{ID: "claude-5h", Agent: "claude", Window: "5h", Label: "Claude 5h", Pct: 0.42, ResetsAt: fixtureMs(2 * time.Hour)},
			{ID: "claude-7d", Agent: "claude", Window: "week", Label: "Claude 7d", Pct: 0.91, ResetsAt: fixtureMs(72 * time.Hour)},
			{ID: "agy-gemini-5h", Agent: "antigravity", Window: "5h", Label: "Agy 5h", Pct: 0.15,
				ResetsAt: fixtureMs(3 * time.Hour), Pool: "gemini"},
			{ID: "agy-gemini-7d", Agent: "antigravity", Window: "week", Label: "Agy 7d", Pct: 0.33,
				ResetsAt: fixtureMs(120 * time.Hour), Pool: "gemini"},
			{ID: "codex-5h", Agent: "codex", Window: "5h", Label: "Codex 5h", Pct: 0.64, ResetsAt: fixtureMs(90 * time.Minute)},
			{ID: "codex-week", Agent: "codex", Window: "week", Label: "Codex 7d", Pct: 0.2, ResetsAt: fixtureMs(96 * time.Hour)},
			{ID: "copilot-month", Agent: "copilot", Window: "month", Label: "Copilot mo",
				ResetsAt: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC).UnixMilli(), Value: "37 req", NoPct: true},
		},
		Models: []notchModelUsage{
			{
				ID: "gpt-5-3-codex", Name: "GPT-5.3 Codex", Provider: "openai",
				TodayTokens: 185_000, TodayCost: 0.58,
				Week7dTokens: 1_120_000, Week7dCost: 3.45,
				Month30dTokens: 4_200_000, Month30dCost: 12.80,
				InputRate: 2.00, OutputRate: 12.00,
			},
			{
				ID: "sonnet-5-5", Name: "Claude Sonnet 5.5", Provider: "claude",
				TodayTokens: 640_000, TodayCost: 2.44,
				Week7dTokens: 3_480_000, Week7dCost: 13.90,
				Month30dTokens: 11_800_000, Month30dCost: 47.20,
				InputRate: 2.00, OutputRate: 10.00,
			},
			{
				ID: "gemini-4-neon", Name: "Gemini 4 Neon", Provider: "gemini",
				TodayTokens: 520_000, TodayCost: 2.60,
				Week7dTokens: 2_900_000, Week7dCost: 14.10,
				Month30dTokens: 9_600_000, Month30dCost: 42.50,
				InputRate: 2.50, OutputRate: 15.00,
			},
		},
		Agents: []notchAgentUsage{
			{
				Agent: "claude", Name: "Claude", Active: true, PrimaryPct: 0.42,
				TodayTokens: 640_000, TodayCost: 2.44, WeekTokens: 3_480_000, WeekCost: 13.90,
				Windows: []notchAgentWindow{
					{ID: "claude-5h", Window: "5h", Label: "5h", Pct: 0.42, ResetsAt: fixtureMs(2 * time.Hour)},
					{ID: "claude-7d", Window: "week", Label: "Weekly", Pct: 0.91, ResetsAt: fixtureMs(72 * time.Hour)},
				},
			},
			{
				Agent: "antigravity", Name: "Antigravity", Active: true, PrimaryPct: 0.15, ActivePool: "gemini",
				TodayTokens: 520_000, TodayCost: 2.60, WeekTokens: 2_900_000, WeekCost: 14.10,
				Windows: []notchAgentWindow{
					{ID: "agy-gemini-5h", Window: "5h", Label: "5h", Pool: "gemini", Pct: 0.15, ResetsAt: fixtureMs(3 * time.Hour)},
					{ID: "agy-gemini-7d", Window: "week", Label: "Weekly", Pool: "gemini", Pct: 0.33, ResetsAt: fixtureMs(120 * time.Hour)},
					{ID: "agy-3p-5h", Window: "5h", Label: "5h", Pool: "3p", Pct: 0.48, ResetsAt: fixtureMs(90 * time.Minute)},
					{ID: "agy-3p-7d", Window: "week", Label: "Weekly", Pool: "3p", Pct: 0.22, ResetsAt: fixtureMs(120 * time.Hour)},
				},
			},
			{
				Agent: "copilot", Name: "Copilot", PrimaryPct: 0,
				TodayTokens: 12_000, TodayCost: 0.10, WeekTokens: 84_000, WeekCost: 0.70,
				Windows: []notchAgentWindow{
					{
						ID: "copilot-month", Window: "month", Label: "Monthly",
						ResetsAt: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC).UnixMilli(),
						Value:    "37 req", NoPct: true,
					},
				},
			},
		},
		Attention: []notchAttention{
			{ID: "sess-a1:" + itoa(fixtureMs(-30*time.Second)), Source: "claude", Project: "demo-app",
				Kind: "permission", Text: "Run go test ./...", Since: fixtureMs(-30 * time.Second),
				HostApp: "/Applications/Terminal.app", HostAppPID: 4242,
				Decidable: true, RequestID: "abcdefghijklmnopqrstuvwx23", Tool: "Bash",
				Detail: "go test ./...", DecideBy: fixtureMs(30 * time.Second)},
			{ID: "sess-b2:" + itoa(fixtureMs(-90*time.Second)), Source: "antigravity", Project: "sample-api",
				Kind: "question", Text: "Which database should I use?", Since: fixtureMs(-90 * time.Second)},
		},
		Finished: []notchFinished{
			{ID: "sess-c3:" + itoa(fixtureMs(-5*time.Second)), Source: "codex", Project: "demo-app",
				At: fixtureMs(-5 * time.Second), TurnMs: 95_000,
				HostApp: "/Applications/Terminal.app", HostAppPID: 4243},
		},
		LimitResets: []notchLimitReset{
			{ID: "claude-5h:" + itoa(fixtureMs(-10*time.Minute)/1000), Source: "claude", Window: "5h",
				ResetAt: fixtureMs(-10 * time.Minute), PrevPct: 87},
			{ID: "agy-gemini-7d:" + itoa(fixtureMs(-time.Hour)/1000), Source: "antigravity", Pool: "gemini",
				Window: "7d", ResetAt: fixtureMs(-time.Hour), PrevPct: 64},
		},
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// The feed as vibe-rpc v2.2.0 (the first with VibeNotch) sent it. Frozen:
// don't add fields. Newer fields (edge, offset, theme, finished,
// limitResets, …) drop out when a current feed is copied through it, which
// proves clients still decode an old daemon.
type v220NotchFeed struct {
	Version      string               `json:"version"`
	Enabled      bool                 `json:"enabled"`
	DaemonUp     bool                 `json:"daemonUp"`
	Paused       bool                 `json:"paused"`
	PausedUntil  int64                `json:"pausedUntil,omitempty"`
	Status       string               `json:"status"`
	StatusLabel  string               `json:"statusLabel"`
	Active       bool                 `json:"active"`
	AppName      string               `json:"appName"`
	Details      string               `json:"details"`
	State        string               `json:"state"`
	Source       string               `json:"source"`
	Model        string               `json:"model"`
	Project      string               `json:"project"`
	SessionStart int64                `json:"sessionStart,omitempty"`
	GifPath      string               `json:"gifPath,omitempty"`
	GifURL       string               `json:"gifUrl,omitempty"`
	Antigravity  bool                 `json:"antigravity"`
	Claude       bool                 `json:"claude"`
	Today        v220Today            `json:"today"`
	Running      []v220Session        `json:"running"`
	Usage        v220Usage            `json:"usage"`
	Attention    []v220NotchAttention `json:"attention"`
}

type v220NotchAttention struct {
	ID         string `json:"id"`
	Source     string `json:"source"`
	Project    string `json:"project"`
	Kind       string `json:"kind"`
	Text       string `json:"text"`
	Since      int64  `json:"since"`
	HostApp    string `json:"hostApp,omitempty"`
	HostAppPID int32  `json:"hostAppPid,omitempty"`
}

type v220Usage struct {
	Claude struct {
		Source    string      `json:"source"`
		Session   *v220Window `json:"session,omitempty"`
		Week      *v220Window `json:"week,omitempty"`
		UpdatedAt int64       `json:"updatedAt,omitempty"`
	} `json:"claude"`
	Antigravity struct {
		Source         string      `json:"source"`
		Pool           string      `json:"pool,omitempty"`
		Session        *v220Window `json:"session,omitempty"`
		Week           *v220Window `json:"week,omitempty"`
		UpdatedAt      int64       `json:"updatedAt,omitempty"`
		WindowActiveMs int64       `json:"windowActiveMs"`
		WindowHours    string      `json:"windowHours"`
		Pct            float64     `json:"pct"`
	} `json:"antigravity"`
}

type v220Window struct {
	Pct      float64 `json:"pct"`
	ResetsAt int64   `json:"resetsAt"`
}

type v220Today struct {
	Hours     string  `json:"hours"`
	ActiveMs  int64   `json:"activeMs"`
	Prompts   int     `json:"prompts"`
	Tokens    string  `json:"tokens"`
	Cost      string  `json:"cost"`
	Streak    int     `json:"streak"`
	GoalLabel string  `json:"goalLabel,omitempty"`
	GoalPct   float64 `json:"goalPct"`
	DualHours string  `json:"dualHours"`
}

type v220Session struct {
	Source     string `json:"source"`
	Project    string `json:"project"`
	Status     string `json:"status"`
	StatusText string `json:"statusText"`
	Doing      string `json:"doing,omitempty"`
	Elapsed    string `json:"elapsed,omitempty"`
	OnDiscord  bool   `json:"onDiscord"`
}

// legacyNotchFeed is a busy v2.2.0 feed: Claude working, one prompt waiting,
// Claude limits from the status line, no goal and no Antigravity limits.
func legacyNotchFeed(t *testing.T) any {
	f := fullNotchFeed()
	f.Version = "2.2.0"
	f.Paused, f.PausedUntil = false, 0
	f.Antigravity = false
	f.GifURL = ""
	f.Today.GoalLabel, f.Today.GoalPct = "", 0
	f.Running = f.Running[:1]
	f.Usage.Antigravity = agyUsage{Source: "setup", WindowActiveMs: 1_800_000, WindowHours: "0.5h", Pct: 0.1}
	f.Attention = f.Attention[:1]
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var old v220NotchFeed
	if err := json.Unmarshal(b, &old); err != nil {
		t.Fatal(err)
	}
	return old
}

func encodeFixture(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

func notchFeedFixtures(t *testing.T) map[string][]byte {
	return map[string][]byte{
		"minimal.json": encodeFixture(t, minimalNotchFeed()),
		"full.json":    encodeFixture(t, fullNotchFeed()),
		"legacy.json":  encodeFixture(t, legacyNotchFeed(t)),
	}
}

func TestNotchFeedGolden(t *testing.T) {
	update := *updateGolden || os.Getenv("UPDATE_GOLDEN") == "1"
	for name, want := range notchFeedFixtures(t) {
		path := filepath.Join(notchFeedFixtureDir, name)
		if update {
			if err := os.MkdirAll(notchFeedFixtureDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (regenerate with UPDATE_GOLDEN=1 go test ./internal/server -run TestNotchFeedGolden)", err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("testdata/notchfeed/%s is out of date with NotchFeed. Regenerate it with\n"+
				"  UPDATE_GOLDEN=1 go test ./internal/server -run TestNotchFeedGolden\n"+
				"and make sure the Swift, Python and Kotlin clients still decode it.\n%s", name, firstLineDiff(got, want))
		}
	}
}

// firstLineDiff points at the first line where the file and the generated
// fixture differ.
func firstLineDiff(got, want []byte) string {
	g, w := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		var gl, wl string
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl {
			return fmt.Sprintf("first difference at line %d:\n  on disk:   %s\n  generated: %s", i+1, gl, wl)
		}
	}
	return ""
}

// Every fixture decodes back into NotchFeed; minimal and full carry no key
// NotchFeed doesn't know, and full survives the round trip unchanged.
func TestNotchFeedFixturesDecode(t *testing.T) {
	for name, b := range notchFeedFixtures(t) {
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		var f NotchFeed
		if err := dec.Decode(&f); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if name == "full.json" && !reflect.DeepEqual(f, fullNotchFeed()) {
			t.Fatalf("full.json doesn't round-trip:\n%+v", f)
		}
	}
}

// Adding a field to NotchFeed (or any type inside it) without filling it in
// fullNotchFeed fails here, which forces a fixture update the clients see.
func TestNotchFeedFullCoversEveryField(t *testing.T) {
	var full map[string]any
	if err := json.Unmarshal(encodeFixture(t, fullNotchFeed()), &full); err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	collectSetKeys(full, "", set)
	var missing []string
	for _, p := range jsonFieldPaths(reflect.TypeOf(NotchFeed{}), "") {
		if !set[p] {
			missing = append(missing, p)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("fullNotchFeed leaves these NotchFeed fields empty or zero; fill them so full.json covers them:\n  %s",
			strings.Join(missing, "\n  "))
	}
}

// jsonFieldPaths lists the JSON key path of every field reachable from t,
// with "[]" for list elements: "today.hours", "attention[].since", ….
func jsonFieldPaths(t reflect.Type, prefix string) []string {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		if t.Kind() != reflect.Pointer {
			prefix += "[]"
		}
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	var out []string
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = sf.Name
		}
		p := name
		if prefix != "" {
			p = prefix + "." + name
		}
		out = append(out, p)
		out = append(out, jsonFieldPaths(sf.Type, p)...)
	}
	return out
}

// collectSetKeys records the path of every key whose value isn't empty: not
// null, "", 0, false, [] or {}. A list's fields count when any element sets them.
func collectSetKeys(v any, prefix string, set map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			p := k
			if prefix != "" {
				p = prefix + "." + k
			}
			if !isEmptyJSON(val) {
				set[p] = true
			}
			collectSetKeys(val, p, set)
		}
	case []any:
		for _, el := range x {
			collectSetKeys(el, prefix+"[]", set)
		}
	}
}

func isEmptyJSON(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case float64:
		return x == 0
	case bool:
		return !x
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}
