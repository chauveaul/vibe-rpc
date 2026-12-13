package limits

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeCopilotSession(t *testing.T, home, id string, mod time.Time, lines ...string) {
	t.Helper()
	dir := filepath.Join(home, "session-state", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "events.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func usageRecord(ts, initiator string, cost float64) string {
	return fmt.Sprintf(`{"type":"session.usage_record","timestamp":%q,"data":{"usage":{"model":"m","initiator":%q,"cost":%g,"inputTokens":5}}}`, ts, initiator, cost)
}

func shutdown(ts string, total float64) string {
	return fmt.Sprintf(`{"type":"session.shutdown","timestamp":%q,"data":{"totalPremiumRequests":%g,"modelMetrics":{}}}`, ts, total)
}

func TestLoadCopilotCountsThisMonthsPremiumRequests(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

	if LoadCopilot(home, 0, now) != nil {
		t.Fatal("no sessions and no allowance should be nil")
	}
	if c := LoadCopilot(home, 300, now); c == nil || c.Used != 0 || c.UsedPct() != 0 {
		t.Fatalf("allowance alone = %+v", c)
	}

	// Live session: user-initiated records count, agent follow-ups don't,
	// and last month's records don't either.
	writeCopilotSession(t, home, "a", now,
		usageRecord("2026-11-30T23:59:00Z", "user", 1),
		usageRecord("2026-12-02T09:00:00Z", "user", 1),
		usageRecord("2026-12-02T09:00:05Z", "agent", 1),
		usageRecord("2026-12-12T09:00:00Z", "user", 0.33),
		usageRecord("2026-12-12T09:01:00Z", "user", 0), // included model
		`{"type":"assistant.message","timestamp":"2026-12-12T09:02:00Z","data":{"content":"hi"}}`,
		shutdown("2026-12-12T09:03:00Z", 1.33), // already counted from the records
	)
	// An older CLI that only writes session.shutdown.
	writeCopilotSession(t, home, "b", now.Add(-time.Hour), shutdown("2026-12-05T10:00:00Z", 4))
	// Last written in November: not opened.
	writeCopilotSession(t, home, "c", time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), usageRecord("2026-12-05T10:00:00Z", "user", 50))

	c := LoadCopilot(home, 0, now)
	if c == nil || c.Used != 5.33 || c.Allowance != 0 || c.UsedPct() != -1 {
		t.Fatalf("copilot = %+v", c)
	}
	if want := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).Unix(); c.ResetsAt != want {
		t.Fatalf("resetsAt = %d, want %d", c.ResetsAt, want)
	}
	if want := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC).UnixMilli(); c.UpdatedAt != want {
		t.Fatalf("updatedAt = %d, want %d", c.UpdatedAt, want)
	}
	c = LoadCopilot(home, 50, now)
	if got := c.UsedPct(); got < 10.65 || got > 10.67 {
		t.Fatalf("pct = %v", got)
	}

	// A new month starts from zero, even with the cache warm.
	if c := LoadCopilot(home, 0, time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)); c != nil {
		t.Fatalf("january = %+v", c)
	}
}
