package stats

import (
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/scanner"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

// at pins time.Local and the stats clock to a wall time in zone.
func at(t *testing.T, zone string, y int, mo time.Month, d, h, mi int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Skipf("tzdata for %s unavailable: %v", zone, err)
	}
	prevLocal, prevClock := time.Local, clock
	t.Cleanup(func() { time.Local, clock = prevLocal, prevClock })
	now := time.Date(y, mo, d, h, mi, 0, 0, loc)
	time.Local = loc
	clock = func() time.Time { return now }
	return now
}

func dayKeys(rows []WeekRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Day
	}
	return out
}

func TestRangeDays(t *testing.T) {
	tests := map[string]int{
		"7d": 7, "week": 7, " WEEK ": 7,
		"30d": 30, "month": 30,
		"90d": 90, "quarter": 90,
		"1y": 365, "year": 365, "365d": 365,
		"": 0, "all": 0, "14d": 0,
	}
	for in, want := range tests {
		if got := RangeDays(in); got != want {
			t.Errorf("RangeDays(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestWeekGridAcrossDST(t *testing.T) {
	tests := []struct {
		name        string
		zone        string
		now         [5]int // y, m, d, h, min
		days        int
		wantDays    []string
		wantWeekday []string
	}{
		{
			name:        "Zurich spring forward (2026-03-29 is 23h long)",
			zone:        "Europe/Zurich",
			now:         [5]int{2026, 3, 30, 0, 30},
			days:        3,
			wantDays:    []string{"2026-03-28", "2026-03-29", "2026-03-30"},
			wantWeekday: []string{"Sat", "Sun", "Mon"},
		},
		{
			name:        "Zurich fall back (2026-10-25 is 25h long), late evening",
			zone:        "Europe/Zurich",
			now:         [5]int{2026, 10, 25, 23, 59},
			days:        3,
			wantDays:    []string{"2026-10-23", "2026-10-24", "2026-10-25"},
			wantWeekday: []string{"Fri", "Sat", "Sun"},
		},
		{
			name:        "New York spring forward (2026-03-08)",
			zone:        "America/New_York",
			now:         [5]int{2026, 3, 9, 0, 5},
			days:        7,
			wantDays:    []string{"2026-03-03", "2026-03-04", "2026-03-05", "2026-03-06", "2026-03-07", "2026-03-08", "2026-03-09"},
			wantWeekday: []string{"Tue", "Wed", "Thu", "Fri", "Sat", "Sun", "Mon"},
		},
		{
			name:        "New York fall back (2026-11-01), just before midnight",
			zone:        "America/New_York",
			now:         [5]int{2026, 11, 1, 23, 30},
			days:        2,
			wantDays:    []string{"2026-10-31", "2026-11-01"},
			wantWeekday: []string{"Sat", "Sun"},
		},
		{
			name:        "year boundary",
			zone:        "Europe/Zurich",
			now:         [5]int{2027, 1, 1, 0, 0},
			days:        2,
			wantDays:    []string{"2026-12-31", "2027-01-01"},
			wantWeekday: []string{"Thu", "Fri"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			at(t, tc.zone, tc.now[0], time.Month(tc.now[1]), tc.now[2], tc.now[3], tc.now[4])
			rows := WeekGrid(nil, tc.days)
			if got := strings.Join(dayKeys(rows), ","); got != strings.Join(tc.wantDays, ",") {
				t.Fatalf("days = %s, want %s", got, strings.Join(tc.wantDays, ","))
			}
			for i, r := range rows {
				if r.Weekday != tc.wantWeekday[i] {
					t.Errorf("%s weekday = %s, want %s", r.Day, r.Weekday, tc.wantWeekday[i])
				}
				if r.IsToday != (i == len(rows)-1) {
					t.Errorf("%s IsToday = %v", r.Day, r.IsToday)
				}
			}
		})
	}
}

func TestWeekGridFillsFromAggregate(t *testing.T) {
	at(t, "Europe/Zurich", 2026, 3, 30, 12, 0)
	agg := &scanner.Aggregate{ByDay: map[string]*scanner.DayBucket{
		"2026-03-29": {ActiveMs: 1000, UserMessages: 3, InputTokens: 1, OutputTokens: 2, CacheReadTokens: 3, CacheWriteTokens: 4, Cost: 0.5},
		"2026-03-20": {ActiveMs: 99}, // outside the window
	}}
	rows := WeekGrid(agg, 0) // defaults to 7
	if len(rows) != 7 {
		t.Fatalf("len = %d, want 7", len(rows))
	}
	r := rows[5]
	if r.Day != "2026-03-29" || r.ActiveMs != 1000 || r.Prompts != 3 || r.Tokens != 10 || r.Cost != 0.5 {
		t.Fatalf("row = %+v", r)
	}
	for _, r := range rows {
		if r.Day != "2026-03-29" && r.ActiveMs != 0 {
			t.Errorf("unexpected data on %s", r.Day)
		}
	}
}

func TestSummarizeRange(t *testing.T) {
	at(t, "America/New_York", 2026, 3, 9, 8, 0)
	agg := &scanner.Aggregate{
		ActiveMs: 1, Sessions: 2, UserMessages: 3, ToolCalls: 4,
		InputTokens: 10, OutputTokens: 20, CacheReadTokens: 30, CacheWriteTokens: 40,
		EstimatedCost: 9.5, LinesAdded: 5, LinesRemoved: 6, Ships: 7,
		ByDay: map[string]*scanner.DayBucket{
			// current 7-day window: 03-03 .. 03-09 (crosses the DST switch on 03-08)
			"2026-03-09": {ActiveMs: 100, Sessions: 1, UserMessages: 2, ToolCalls: 3, InputTokens: 10, OutputTokens: 5, CacheReadTokens: 100, Cost: 1, LinesAdded: 4, LinesRemoved: 1, Ships: 1},
			"2026-03-08": {ActiveMs: 200, Sessions: 2, CacheWriteTokens: 50, Cost: 2},
			"2026-03-03": {ActiveMs: 300},
			// previous window: 02-24 .. 03-02
			"2026-03-02": {ActiveMs: 1000},
			"2026-02-24": {ActiveMs: 2000},
			// outside both
			"2026-02-23": {ActiveMs: 50_000},
		},
	}

	s := SummarizeRange(agg, "7d")
	if s.Days != 7 || len(s.DailySeries) != 7 || s.DailySeries[0].Day != "2026-03-03" || !s.DailySeries[6].IsToday {
		t.Fatalf("series = %+v", dayKeys(s.DailySeries))
	}
	if s.ActiveMs != 600 || s.PrevActiveMs != 3000 {
		t.Errorf("ActiveMs=%d PrevActiveMs=%d, want 600 / 3000", s.ActiveMs, s.PrevActiveMs)
	}
	if s.Sessions != 3 || s.Prompts != 2 || s.ToolCalls != 3 || s.Ships != 1 || s.LinesAdded != 4 || s.LinesRemoved != 1 {
		t.Errorf("counts = %+v", s)
	}
	if s.Tokens != 165 || s.FreshTokens != 15 || s.CacheTokens != 150 || s.Cost != 3 {
		t.Errorf("tokens=%d fresh=%d cache=%d cost=%v", s.Tokens, s.FreshTokens, s.CacheTokens, s.Cost)
	}

	all := SummarizeRange(agg, "all")
	if all.Range != "all" || all.Days != 0 || all.ActiveMs != 1 || all.Tokens != 100 || all.FreshTokens != 30 || all.CacheTokens != 70 || all.Cost != 9.5 || all.Ships != 7 {
		t.Errorf("all-time = %+v", all)
	}
	if len(all.DailySeries) != 30 {
		t.Errorf("all-time series len = %d, want 30", len(all.DailySeries))
	}

	if got := SummarizeRange(nil, "7d"); got.Range != "7d" || got.ActiveMs != 0 || got.DailySeries != nil {
		t.Errorf("nil agg = %+v", got)
	}
}

func TestBuildRecap(t *testing.T) {
	at(t, "Europe/Zurich", 2026, 10, 26, 0, 15) // day after the 25h fall-back day
	agg := &scanner.Aggregate{ByDay: map[string]*scanner.DayBucket{
		"2026-10-26": {ActiveMs: 10, Sessions: 1},
		"2026-10-25": {
			ActiveMs: 100, Sessions: 2, UserMessages: 3, InputTokens: 1, OutputTokens: 1, CacheReadTokens: 1, CacheWriteTokens: 1,
			Cost: 1.5, LinesAdded: 10, LinesRemoved: 2, Ships: 1,
			Projects: map[string]*scanner.ProjectDay{"api": {ActiveMs: 30, Tokens: 3}, "web": {ActiveMs: 70, Tokens: 1}, "nil": nil},
		},
		"2026-10-24": {ActiveMs: 1000, Projects: map[string]*scanner.ProjectDay{"api": {ActiveMs: 1000, Tokens: 5}}},
		"2026-10-19": {ActiveMs: 5000},
	}}

	tests := []struct {
		rng       string
		label     string
		days      int
		first     string
		activeMs  int64
		wantProjs string
	}{
		{"", "Yesterday (2026-10-25)", 1, "2026-10-25", 100, "web,api"},
		{"yesterday", "Yesterday (2026-10-25)", 1, "2026-10-25", 100, "web,api"},
		{"TODAY", "Today (2026-10-26)", 1, "2026-10-26", 10, ""},
		{"week", "Last 7 days", 7, "2026-10-20", 1110, "api,web"},
		{"7d", "Last 7 days", 7, "2026-10-20", 1110, "api,web"},
		{"8d", "Last 8 days", 8, "2026-10-19", 6110, "api,web"},
		{"3", "Last 3 days", 3, "2026-10-24", 1110, "api,web"},
		{"bogus", "Last 7 days", 7, "2026-10-20", 1110, "api,web"},
		{"0d", "Last 7 days", 7, "2026-10-20", 1110, "api,web"},
		{"366d", "Last 7 days", 7, "2026-10-20", 1110, "api,web"},
	}
	for _, tc := range tests {
		r := BuildRecap(agg, tc.rng)
		if r.Label != tc.label || len(r.Days) != tc.days || r.Days[0] != tc.first || r.ActiveMs != tc.activeMs {
			t.Errorf("BuildRecap(%q) = label %q, %d days from %s, active %d; want %q, %d from %s, %d",
				tc.rng, r.Label, len(r.Days), r.Days[0], r.ActiveMs, tc.label, tc.days, tc.first, tc.activeMs)
			continue
		}
		var names []string
		for _, p := range r.Projects {
			names = append(names, p.Name)
		}
		if got := strings.Join(names, ","); got != tc.wantProjs {
			t.Errorf("BuildRecap(%q) projects = %q, want %q", tc.rng, got, tc.wantProjs)
		}
	}

	r := BuildRecap(agg, "week")
	if r.Sessions != 3 || r.Prompts != 3 || r.Tokens != 4 || r.Cost != 1.5 || r.LinesAdded != 10 || r.LinesRemoved != 2 || r.Ships != 1 {
		t.Errorf("week totals = %+v", r)
	}
	if r.Projects[0].ActiveMs != 1030 || r.Projects[0].Tokens != 8 {
		t.Errorf("api project = %+v", r.Projects[0])
	}

	if nilRec := BuildRecap(nil, "today"); nilRec.Label != "Today (2026-10-26)" || nilRec.ActiveMs != 0 {
		t.Errorf("nil agg recap = %+v", nilRec)
	}
}

func TestRenderRecapMarkdown(t *testing.T) {
	rec := Recap{
		Label: "Last 7 days", ActiveMs: 90 * 60_000, Sessions: 3, Prompts: 12,
		Tokens: 1_500_000, Cost: 4.2, LinesAdded: 1200, LinesRemoved: 30, Ships: 2,
	}
	for i := 0; i < 8; i++ {
		rec.Projects = append(rec.Projects, RecapProject{Name: string(rune('a' + i)), ActiveMs: 60_000, Tokens: 10})
	}
	md := RenderRecapMarkdown(rec)
	for _, want := range []string{
		"## Coding Recap — Last 7 days\n",
		"- **Active time:** 1.5h (3 sessions, 12 prompts)\n",
		"- **Tokens / API equiv:** 1.50M tokens ($4.20)\n",
		"- **Code churn:** +1.2k / -30 lines · 2 ships\n",
		"### Projects\n",
		"- **f**: 1m (10 tokens)\n",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "**g**") {
		t.Error("more than 6 projects rendered")
	}

	empty := RenderRecapMarkdown(Recap{Label: "x"})
	if strings.Contains(empty, "ships") || strings.Contains(empty, "### Projects") {
		t.Errorf("empty recap has optional sections:\n%s", empty)
	}
}

func TestAggregateToCSV(t *testing.T) {
	agg := &scanner.Aggregate{ByDay: map[string]*scanner.DayBucket{
		"2026-03-02": {ActiveMs: 5_400_000, Sessions: 1, UserMessages: 2, ToolCalls: 3, InputTokens: 4, OutputTokens: 5, CacheReadTokens: 6, CacheWriteTokens: 7, LinesAdded: 8, LinesRemoved: 9, Ships: 1, Cost: 0.12345},
		"2026-03-01": {},
		"2026-03-03": nil,
	}}
	recs, err := csv.NewReader(strings.NewReader(AggregateToCSV(agg))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 3 {
		t.Fatalf("rows = %d, want header + 2", len(recs))
	}
	if recs[0][0] != "day" || recs[0][len(recs[0])-1] != "cost_usd" {
		t.Errorf("header = %v", recs[0])
	}
	if recs[1][0] != "2026-03-01" || recs[2][0] != "2026-03-02" {
		t.Errorf("days not sorted: %s, %s", recs[1][0], recs[2][0])
	}
	want := []string{"2026-03-02", "5400000", "1.50", "1", "2", "3", "4", "5", "6", "7", "8", "9", "1", "0.1235"}
	if strings.Join(recs[2], ",") != strings.Join(want, ",") {
		t.Errorf("row = %v, want %v", recs[2], want)
	}

	if got := AggregateToCSV(nil); strings.Count(got, "\n") != 1 {
		t.Errorf("nil agg CSV = %q, want header only", got)
	}
}

func TestGenerateInsights(t *testing.T) {
	if got := GenerateInsights(nil); len(got) != 1 || !strings.HasPrefix(got[0], "No sessions") {
		t.Fatalf("nil = %v", got)
	}
	if got := GenerateInsights(&scanner.Aggregate{}); len(got) != 1 {
		t.Fatalf("empty = %v", got)
	}

	peak := func(h int) string {
		agg := &scanner.Aggregate{Sessions: 1, PeakHour: &scanner.PeakHour{Hour: h, DayBucket: scanner.DayBucket{ActiveMs: 3_600_000}}}
		return GenerateInsights(agg)[0]
	}
	for h, want := range map[int]string{0: "12AM", 9: "9AM", 12: "12PM", 13: "1PM", 23: "11PM"} {
		if got := peak(h); !strings.Contains(got, "Peak coding hour is "+want+" ") {
			t.Errorf("hour %d: %q", h, got)
		}
	}

	agg := &scanner.Aggregate{
		Sessions: 5,
		BySource: map[string]*scanner.SourceStats{
			"antigravity": {Sessions: 2, ActiveMs: 3_600_000},
			"claude":      {Sessions: 3, ActiveMs: 7_200_000},
		},
		PeakHour:        &scanner.PeakHour{Hour: 14, DayBucket: scanner.DayBucket{ActiveMs: 3_600_000}},
		InputTokens:     100,
		CacheReadTokens: 300,
		Streak:          4, LongestStreak: 9,
		TopEditedFiles: []scanner.HotspotFile{{Path: "/repo/internal/server/server.go", Count: 12}},
		BestDay:        &scanner.BestDay{Day: "2026-03-08", DayBucket: scanner.DayBucket{ActiveMs: 3_600_000, Cost: 2}},
	}
	got := GenerateInsights(agg)
	if len(got) != 5 {
		t.Fatalf("insights capped at 5, got %d: %v", len(got), got)
	}
	wants := []string{
		"Dual-agent workflow: 2 Antigravity sessions (1.0h) + 3 Claude Code sessions (2.0h).",
		"Peak coding hour is 2PM (1.0h total active time in that hour).",
		"Prompt cache served 75% of your 400 lifetime tokens.",
		"Active 4-day streak (personal best: 9 days).",
		"Most-edited hotspot: server.go (12 edits).",
	}
	for i, w := range wants {
		if got[i] != w {
			t.Errorf("insight %d = %q, want %q", i, got[i], w)
		}
	}

	agg.BySource["codex"] = &scanner.SourceStats{Sessions: 1}
	if got := GenerateInsights(agg)[0]; !strings.HasPrefix(got, "Multi-agent workflow:") {
		t.Errorf("three agents: %q", got)
	}
}

func TestSVGs(t *testing.T) {
	agg := &scanner.Aggregate{
		ActiveMs: 2 * 3_600_000, Sessions: 3, Streak: 5, EstimatedCost: 1.5, LinesAdded: 2500,
		InputTokens: 1000, OutputTokens: 500,
		BySource: map[string]*scanner.SourceStats{"claude": {Sessions: 1}, "codex": {Sessions: 2}},
	}
	badges := map[string]string{
		"":         "2.0h coded",
		"tokens":   "1.5k tokens",
		"STREAK":   "5d streak",
		"cost":     "$1.50",
		"sessions": "3 sessions",
		"lines":    "+2.5k",
	}
	for metric, want := range badges {
		svg := BadgeSVG(agg, metric)
		if !strings.Contains(svg, ">"+want+"</text>") || !strings.HasPrefix(svg, "<svg") {
			t.Errorf("BadgeSVG(%q) missing %q", metric, want)
		}
	}
	if svg := BadgeSVG(nil, ""); !strings.Contains(svg, ">0h coded<") {
		t.Errorf("BadgeSVG(nil) = %s", svg)
	}

	poster := PosterCardSVG(agg)
	for _, want := range []string{">2.0h<", "3 SESSIONS · 5-DAY STREAK", ">1.5k<", ">$1.50<", ">+2.5k<", "vibe-rpc · Claude Code + Codex<"} {
		if !strings.Contains(poster, want) {
			t.Errorf("poster missing %q", want)
		}
	}
	if p := PosterCardSVG(nil); !strings.Contains(p, "github.com/chauveaul/vibe-rpc</text>") {
		t.Error("poster with no agents should have no agent suffix")
	}

	sc := SessionCardSVG(state.SessionState{Source: "claude", Status: "working", Cwd: "/x/<script>&co", Model: "claude-opus-4-5", Messages: 2, Tools: 3,
		Tokens: state.Tokens{Input: 1000, Output: 1000}})
	if strings.Contains(sc, "<script>") || !strings.Contains(sc, "&lt;script&gt;&amp;co") {
		t.Errorf("session card not escaped: %s", sc)
	}
	if !strings.Contains(sc, "CLAUDE CODE · WORKING") || !strings.Contains(sc, "Opus 4.5 · 2 prompts · 3 tools · 2.0k tokens") {
		t.Errorf("session card content: %s", sc)
	}
	if sc := SessionCardSVG(state.SessionState{Source: "codex"}); !strings.Contains(sc, ">Codex</text>") {
		t.Errorf("session card without cwd should show agent name: %s", sc)
	}
}

func TestHeatmapSVGLevels(t *testing.T) {
	at(t, "Europe/Zurich", 2026, 3, 30, 12, 0)
	agg := &scanner.Aggregate{ByDay: map[string]*scanner.DayBucket{
		"2026-03-30": {ActiveMs: 100}, // max -> level 4
		"2026-03-29": {ActiveMs: 60},  // 0.6 -> level 3
		"2026-03-28": {ActiveMs: 30},  // 0.3 -> level 2
		"2026-03-27": {ActiveMs: 10},  // 0.1 -> level 1
	}}
	svg := HeatmapSVG(agg, 7)
	if !strings.Contains(svg, "LAST 7 DAYS") {
		t.Error("missing title")
	}
	if n := strings.Count(svg, "<rect x="); n != 7 {
		t.Errorf("cells = %d, want 7", n)
	}
	for day, color := range map[string]string{
		"2026-03-30": "#8ab4f8", "2026-03-29": "#4285f4", "2026-03-28": "#3464b2", "2026-03-27": "#264679", "2026-03-24": "#22283a",
	} {
		if !strings.Contains(svg, `fill="`+color+`"><title>`+day+":") {
			t.Errorf("%s not coloured %s", day, color)
		}
	}
	if HeatmapSVG(nil, 0) == "" || strings.Count(HeatmapSVG(nil, 0), "<rect x=") != 91 {
		t.Error("default heatmap should have 91 cells")
	}
}
