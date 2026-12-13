package tray

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func titles(ts []Toast) []string {
	out := []string{}
	for _, t := range ts {
		out = append(out, t.Title)
	}
	return out
}

func wantTitles(t *testing.T, label string, got []Toast, want ...string) {
	t.Helper()
	if fmt.Sprint(titles(got)) != fmt.Sprint(append([]string{}, want...)) {
		t.Errorf("%s: toasts %q, want %q", label, titles(got), want)
	}
}

func TestAttentionToastsOncePerPrompt(t *testing.T) {
	p := NewPlanner("")
	one := feed(t, `{"attention":[{"id":"s1:100","source":"claude","project":"vibe-rpc","kind":"permission","text":"Allow Bash: rm -rf build?"}]}`)
	got := p.Plan(one, now)
	wantTitles(t, "new prompt", got, "Claude Code needs your permission")
	if got[0].Body != "vibe-rpc · Allow Bash: rm -rf build?" || got[0].Kind != ToastAttention || !got[0].Warning() {
		t.Errorf("toast %+v", got[0])
	}
	wantTitles(t, "same prompt again", p.Plan(one, now.Add(time.Second)))

	two := feed(t, `{"attention":[{"id":"s2:200","source":"codex","kind":"question","text":"Which DB?"},{"id":"s1:100","source":"claude","kind":"permission"}]}`)
	wantTitles(t, "second prompt", p.Plan(two, now.Add(2*time.Second)), "Codex has a question")

	// Answered, then the same session asks again: a new id, a new toast.
	wantTitles(t, "all answered", p.Plan(feed(t, `{}`), now.Add(3*time.Second)))
	if len(p.seenAttention) != 0 {
		t.Errorf("answered prompts not forgotten: %v", p.seenAttention)
	}
	again := feed(t, `{"attention":[{"id":"s1:400","source":"claude","kind":"permission","text":"Allow Edit?"}]}`)
	wantTitles(t, "next prompt", p.Plan(again, now.Add(4*time.Second)), "Claude Code needs your permission")
}

func TestToastsSkipTheAppInFront(t *testing.T) {
	p := NewPlanner("")
	p.IsFront = func(pid int32) bool { return pid == 42 }
	f := feed(t, fmt.Sprintf(`{"attention":[{"id":"a","source":"claude","hostAppPid":42},{"id":"b","source":"codex","hostAppPid":7}],
		"finished":[{"id":"f1","source":"claude","at":%d,"hostAppPid":42}]}`, ms(now)))
	wantTitles(t, "front app", p.Plan(f, now), "Codex needs your permission")
	// Seen while in front counts as seen.
	p.IsFront = nil
	wantTitles(t, "after leaving the app", p.Plan(f, now.Add(time.Second)))
}

func TestFinishedToasts(t *testing.T) {
	p := NewPlanner("")
	f := feed(t, fmt.Sprintf(`{"finished":[
		{"id":"s1:1","source":"claude","project":"vibe-rpc","at":%d,"turnMs":134000},
		{"id":"s2:1","source":"codex","at":%d,"turnMs":0},
		{"id":"s3:1","source":"opencode","at":%d,"turnMs":50000}]}`,
		ms(now.Add(-2*time.Second)), ms(now.Add(-5*time.Second)), ms(now.Add(-25*time.Second))))
	got := p.Plan(f, now)
	// The 25-second-old one predates the tray: skipped, like on macOS.
	wantTitles(t, "fresh turns", got, "Claude Code finished", "Codex finished")
	if got[0].Body != "vibe-rpc · ready for your next prompt (2m 14s)" || got[1].Body != "Ready for your next prompt" {
		t.Errorf("bodies %q / %q", got[0].Body, got[1].Body)
	}
	if got[0].Warning() {
		t.Error("finished toast uses the warning icon")
	}
	wantTitles(t, "same turns again", p.Plan(f, now.Add(time.Second)))
}

func TestTurnLength(t *testing.T) {
	for in, want := range map[int64]string{0: "", 999: "", 45_000: "45s", 134_000: "2m 14s", 3_780_000: "1h 3m"} {
		if got := TurnLength(in); got != want {
			t.Errorf("TurnLength(%d) = %q, want %q", in, got, want)
		}
	}
}

func usageFeed(t *testing.T, sessionPct float64, resetsAt time.Time) string {
	return fmt.Sprintf(`{"usage":{"claude":{"source":"statusline","session":{"pct":%g,"resetsAt":%d}},
		"antigravity":{"source":"setup"}}}`, sessionPct, ms(resetsAt))
}

func TestLimitToastsOncePerThreshold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tray.json")
	p := NewPlanner(path)
	reset := now.Add(80 * time.Minute)
	step := func(pct float64, at time.Time) []Toast { return p.Plan(feed(t, usageFeed(t, pct, reset)), at) }

	wantTitles(t, "89%", step(0.89, now))
	got := step(0.90, now)
	wantTitles(t, "90%", got, "Claude 5h limit at 90%")
	if got[0].Body != "5-hour window · resets in 1h 20m" || !got[0].Warning() {
		t.Errorf("toast %+v", got[0])
	}
	wantTitles(t, "92%", step(0.92, now))
	wantTitles(t, "96%", step(0.96, now), "Claude 5h limit at 96%")
	wantTitles(t, "100%", step(1, now), "Claude 5h limit reached")
	wantTitles(t, "still 100%", step(1, now))

	// A restart (or upgrade) remembers what was shown.
	p = NewPlanner(path)
	wantTitles(t, "after restart", step(1, now))

	// The next cycle starts over.
	reset = reset.Add(5 * time.Hour)
	wantTitles(t, "next cycle", step(0.91, now.Add(2*time.Hour)), "Claude 5h limit at 91%")
}

func TestLimitToastsPruneOldCycles(t *testing.T) {
	p := NewPlanner("")
	reset := now.Add(10 * time.Minute)
	p.Plan(feed(t, usageFeed(t, 0.95, reset)), now)
	if len(p.mem.NotifiedLimitTiers) != 1 {
		t.Fatalf("tiers %v", p.mem.NotifiedLimitTiers)
	}
	p.Plan(feed(t, `{}`), reset.Add(time.Second))
	if len(p.mem.NotifiedLimitTiers) != 0 {
		t.Errorf("reset cycle kept: %v", p.mem.NotifiedLimitTiers)
	}
}

func TestAntigravityWeeklyLimit(t *testing.T) {
	p := NewPlanner("")
	reset := time.Date(2026, 12, 14, 9, 0, 0, 0, time.Local) // tomorrow, a Monday
	f := feed(t, fmt.Sprintf(`{"usage":{"claude":{"source":"setup"},"antigravity":{"source":"statusline","pool":"3p","week":{"pct":0.97,"resetsAt":%d}}}}`, ms(reset)))
	got := p.Plan(f, now)
	wantTitles(t, "agy weekly", got, "Antigravity weekly limit at 97%")
	if got[0].Body != "3P weekly · resets Mon" {
		t.Errorf("body %q", got[0].Body)
	}
	// Limits from a status line that isn't set up are ignored.
	q := NewPlanner("")
	notSetUp := feed(t, `{"usage":{"claude":{"source":"waiting","session":{"pct":1}}}}`)
	wantTitles(t, "not set up", q.Plan(notSetUp, now))
}

func TestLimitResetToasts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tray.json")
	p := NewPlanner(path)
	resetAt := now.Add(-30 * time.Second)
	f := feed(t, fmt.Sprintf(`{"limitResets":[{"id":"claude-5h:%d","source":"claude","window":"5h","resetAt":%d,"prevPct":62}]}`,
		resetAt.Unix(), ms(resetAt)))
	got := p.Plan(f, now)
	wantTitles(t, "reset", got, "Claude 5h limit reset")
	if got[0].Body != "5-hour window · ready to use" || got[0].Warning() {
		t.Errorf("toast %+v", got[0])
	}
	wantTitles(t, "same reset", p.Plan(f, now.Add(time.Second)))
	wantTitles(t, "after restart", NewPlanner(path).Plan(f, now.Add(2*time.Second)))

	// A timestamp a few seconds off is the same reset.
	jitter := feed(t, fmt.Sprintf(`{"limitResets":[{"id":"x","source":"claude","window":"5h","resetAt":%d}]}`, ms(resetAt.Add(40*time.Second))))
	wantTitles(t, "jitter", p.Plan(jitter, now.Add(3*time.Second)))

	// An older reset that wasn't shown (overnight) says when it happened.
	q := NewPlanner("")
	old := time.Date(2026, 12, 13, 4, 0, 0, 0, time.Local)
	f = feed(t, fmt.Sprintf(`{"limitResets":[{"id":"agy","source":"antigravity","pool":"gemini","window":"7d","resetAt":%d}]}`, ms(old)))
	got = q.Plan(f, now)
	wantTitles(t, "overnight", got, "Antigravity weekly limit reset")
	if got[0].Body != "Gemini weekly · reset 04:00" {
		t.Errorf("body %q", got[0].Body)
	}
}

func TestToastTextFitsWindows(t *testing.T) {
	p := NewPlanner("")
	long := strings.Repeat("x", 400)
	f := feed(t, `{"attention":[{"id":"a","source":"claude","project":"`+long+`","text":"`+long+`"}]}`)
	got := p.Plan(f, now)[0]
	if utf16Len(got.Title) > maxToastTitle || utf16Len(got.Body) > maxToastBody {
		t.Errorf("title %d / body %d UTF-16 units", utf16Len(got.Title), utf16Len(got.Body))
	}
}

func TestLimitWindowKey(t *testing.T) {
	for _, c := range [][4]string{
		{"claude", "", "5h", "claude-5h"},
		{"antigravity", "", "7d", "agy-gemini-7d"},
		{"antigravity", "3p", "5h", "agy-3p-5h"},
	} {
		if got := LimitWindowKey(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("LimitWindowKey%v = %q", c[:3], got)
		}
	}
}

func TestLimitToastsFromLimitsList(t *testing.T) {
	p := NewPlanner("")
	reset := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)
	f := feed(t, fmt.Sprintf(`{"limits":[
		{"id":"codex-week","agent":"codex","window":"week","label":"Codex wk","pct":0.93,"resetsAt":%d},
		{"id":"copilot-month","agent":"copilot","window":"month","label":"Copilot mo","pct":1,"resetsAt":%d},
		{"id":"copilot-count","agent":"copilot","window":"month","label":"Copilot mo","pct":5,"noPct":true}],
		"usage":{"claude":{"source":"statusline","session":{"pct":0.99}}}}`, ms(reset), ms(reset)))
	got := p.Plan(f, now)
	// The list wins over usage, and a count with no allowance never warns.
	wantTitles(t, "limits list", got, "Codex weekly limit at 93%", "Copilot monthly limit reached")
	if got[1].Body != "Monthly · resets Jan 1" {
		t.Errorf("body %q", got[1].Body)
	}
}
