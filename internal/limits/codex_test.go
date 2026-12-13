package limits

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeRollout writes a synthetic Codex rollout under home/sessions/<day>/
// and sets its mtime, so tests control which file is "newest".
func writeRollout(t *testing.T, home, day, name string, mod time.Time, lines ...string) string {
	t.Helper()
	dir := filepath.Join(home, "sessions", filepath.FromSlash(day))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "rollout-"+name+".jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mod, mod); err != nil {
		t.Fatal(err)
	}
	return p
}

func tokenCount(ts, rateLimits string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":10,"output_tokens":2}},"rate_limits":%s}}`, ts, rateLimits)
}

func TestParseCodexLimitsLineVariants(t *testing.T) {
	ts := "2026-12-01T10:00:00.000Z"
	evSec := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Unix()
	cases := []struct {
		name     string
		rl       string
		p, s     *CodexWindow
		plan, id string
	}{
		{
			name: "resets_at, both windows",
			rl:   `{"limit_id":"codex","primary":{"used_percent":42.5,"window_minutes":300,"resets_at":1800000000},"secondary":{"used_percent":12,"window_minutes":10080,"resets_at":1800500000},"plan_type":"plus"}`,
			p:    &CodexWindow{Window{UsedPct: 42.5, ResetsAt: 1800000000}, 300},
			s:    &CodexWindow{Window{UsedPct: 12, ResetsAt: 1800500000}, 10080},
			plan: "plus", id: "codex",
		},
		{
			name: "free plan: one 30-day window",
			rl:   `{"limit_id":"codex","primary":{"used_percent":3,"window_minutes":43200,"resets_at":1800000000},"secondary":null,"plan_type":"free"}`,
			p:    &CodexWindow{Window{UsedPct: 3, ResetsAt: 1800000000}, 43200},
			plan: "free", id: "codex",
		},
		{
			name: "resets_in_seconds counts from the event",
			rl:   `{"primary":{"used_percent":50,"window_minutes":300,"resets_in_seconds":600},"secondary":{"used_percent":5,"window_minutes":10080,"resets_in_seconds":86400}}`,
			p:    &CodexWindow{Window{UsedPct: 50, ResetsAt: evSec + 600}, 300},
			s:    &CodexWindow{Window{UsedPct: 5, ResetsAt: evSec + 86400}, 10080},
		},
		{
			name: "oldest flat form",
			rl:   `{"primary_used_percent":70,"secondary_used_percent":20,"primary_window_minutes":300,"secondary_window_minutes":10080,"primary_resets_in_seconds":60}`,
			p:    &CodexWindow{Window{UsedPct: 70, ResetsAt: evSec + 60}, 300},
			s:    &CodexWindow{Window{UsedPct: 20}, 10080},
		},
	}
	for _, c := range cases {
		got, id := parseCodexLimitsLine([]byte(tokenCount(ts, c.rl)))
		if got == nil {
			t.Fatalf("%s: no snapshot", c.name)
		}
		if fmt.Sprint(got.Primary) != fmt.Sprint(c.p) || fmt.Sprint(got.Secondary) != fmt.Sprint(c.s) || got.PlanType != c.plan || id != c.id {
			t.Errorf("%s: got %+v %+v plan %q id %q", c.name, got.Primary, got.Secondary, got.PlanType, id)
		}
		if got.UpdatedAt != evSec*1000 {
			t.Errorf("%s: updatedAt = %d", c.name, got.UpdatedAt)
		}
	}
	for _, line := range []string{
		tokenCount(ts, "null"), // API-key sessions carry no limits
		tokenCount(ts, `{"primary":null,"secondary":null}`),
		`{"timestamp":"x","type":"response_item","payload":{"type":"message","text":"rate_limits token_count"}}`,
		`not json "rate_limits" "token_count"`,
	} {
		if got, _ := parseCodexLimitsLine([]byte(line)); got != nil {
			t.Errorf("expected nil for %s, got %+v", line, got)
		}
	}
}

func TestLoadCodexNewestRollout(t *testing.T) {
	home := t.TempDir()
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	limits := func(pct float64) string {
		return fmt.Sprintf(`{"limit_id":"codex","primary":{"used_percent":%g,"window_minutes":300,"resets_at":1800000000},"secondary":{"used_percent":9,"window_minutes":10080,"resets_at":1800400000}}`, pct)
	}
	meta := `{"timestamp":"2026-12-10T10:00:00Z","type":"session_meta","payload":{"id":"s"}}`

	if LoadCodex(home) != nil {
		t.Fatal("no sessions dir should be nil")
	}
	writeRollout(t, home, "2026/12/09", "old", base.Add(-24*time.Hour), meta, tokenCount("2026-12-09T10:00:00Z", limits(10)))
	// A session started on the 8th but still running is the newest by mtime.
	writeRollout(t, home, "2026/12/08", "resumed", base, meta,
		tokenCount("2026-12-10T11:00:00Z", limits(30)),
		tokenCount("2026-12-10T11:30:00Z", limits(35)),
		`{"timestamp":"2026-12-10T11:31:00Z","type":"event_msg","payload":{"type":"agent_message","message":"hi"}}`)
	// An API-key session: newest of all, but without limits, so it's skipped.
	writeRollout(t, home, "2026/12/10", "apikey", base.Add(time.Minute), meta, tokenCount("2026-12-10T11:59:00Z", "null"))
	// Not a rollout.
	if err := os.WriteFile(filepath.Join(home, "sessions", "2026", "12", "10", "notes.jsonl"), []byte(tokenCount("2026-12-10T12:00:00Z", limits(99))), 0o644); err != nil {
		t.Fatal(err)
	}

	c := LoadCodex(home)
	if c == nil || c.Primary.UsedPct != 35 || c.Secondary.UsedPct != 9 || c.Primary.Minutes != 300 {
		t.Fatalf("codex = %+v", c)
	}
	if n := len(c.Windows()); n != 2 {
		t.Fatalf("windows = %d", n)
	}
}

func TestParseCodexRolloutLimitsTailAndOtherLimitIDs(t *testing.T) {
	home := t.TempDir()
	mod := time.Now()
	main := `{"limit_id":"codex","primary":{"used_percent":61,"window_minutes":300,"resets_at":1800000000}}`
	model := `{"limit_id":"codex_other_model","primary":{"used_percent":5,"window_minutes":300,"resets_at":1800000000}}`

	// The main limit wins over a newer per-model one.
	p := writeRollout(t, home, "2026/12/10", "mixed", mod,
		tokenCount("2026-12-10T10:00:00Z", main), tokenCount("2026-12-10T10:05:00Z", model))
	if c := parseCodexRolloutLimits(p); c == nil || c.Primary.UsedPct != 61 {
		t.Fatalf("main limit = %+v", c)
	}
	// Only a per-model limit: it stands in.
	p = writeRollout(t, home, "2026/12/10", "model-only", mod, tokenCount("2026-12-10T10:05:00Z", model))
	if c := parseCodexRolloutLimits(p); c == nil || c.Primary.UsedPct != 5 {
		t.Fatalf("per-model limit = %+v", c)
	}

	// Bigger than the tail window: the limits near the start are still found
	// by the full read, and a newer one in the tail wins.
	filler := `{"timestamp":"2026-12-10T10:01:00Z","type":"response_item","payload":{"type":"message","content":"` + strings.Repeat("x", 4096) + `"}}`
	var lines []string
	lines = append(lines, tokenCount("2026-12-10T10:00:00Z", main))
	for i := 0; i < (codexTailBytes/4096)+16; i++ {
		lines = append(lines, filler)
	}
	p = writeRollout(t, home, "2026/12/10", "big", mod, lines...)
	if c := parseCodexRolloutLimits(p); c == nil || c.Primary.UsedPct != 61 {
		t.Fatalf("big file, early limits = %+v", c)
	}
	lines = append(lines, tokenCount("2026-12-10T11:00:00Z", strings.Replace(main, "61", "77", 1)))
	p = writeRollout(t, home, "2026/12/10", "big2", mod, lines...)
	if c := parseCodexRolloutLimits(p); c == nil || c.Primary.UsedPct != 77 {
		t.Fatalf("big file, tail limits = %+v", c)
	}
}
