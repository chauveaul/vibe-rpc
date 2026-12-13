package agylog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// glog header for t, as the Antigravity CLI writes it.
func hdr(t time.Time) string {
	return "I" + t.Format("0102 15:04:05.000000") + "    1665 "
}

func writeLog(t *testing.T, dir, name string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPending(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().Truncate(time.Second)
	start := now.Add(-20 * time.Second) // PreToolUse of the call in progress
	at := func(d time.Duration) string { return hdr(start.Add(d)) }

	// conv-wait: the classifier took 6s, then the CLI asked; no answer yet.
	writeLog(t, dir, "cli-1.log",
		at(-time.Minute)+"latency_breakdown.go:168] SEND_USER_CASCADE_MESSAGE_LATENCY map[cascade_id:conv-wait]",
		at(-30*time.Second)+`tool_confirmation_manager.go:237] Surfacing tool confirmation: "Bash" at step 7`,
		at(-29*time.Second)+"server.go:2854] Tool confirmation for conversation conv-wait step 7 (type=x approved=true)",
		at(6*time.Second)+`tool_confirmation_manager.go:237] Surfacing tool confirmation: "Bash" at step 12`,
	)
	// conv-done: asked and answered; conv-auto: nothing surfaced for this call.
	writeLog(t, dir, "cli-2.log",
		at(-time.Minute)+"cascade_id:conv-done cascade_id:conv-auto",
		at(2*time.Second)+`tool_confirmation_manager.go:237] Surfacing tool confirmation: "McpTool" at step 40`,
		at(5*time.Second)+"input_loop.go:821] Responding to tool confirmation: convID=conv-done, stepIdx=40, approved=true, sandboxOverride=false",
	)

	waiting, since, known := pendingIn(dir, "conv-wait", start, now)
	if !known || !waiting || !since.Equal(start.Add(6*time.Second)) {
		t.Fatalf("conv-wait: waiting=%v since=%v known=%v", waiting, since, known)
	}
	if waiting, _, known := pendingIn(dir, "conv-done", start, now); !known || waiting {
		t.Fatalf("conv-done: answered confirmation still pending (waiting=%v known=%v)", waiting, known)
	}
	// The earlier answered step 7 is before this call; nothing else surfaced.
	if waiting, _, known := pendingIn(dir, "conv-wait", start.Add(10*time.Second), now); !known || waiting {
		t.Fatalf("conv-wait later call: waiting=%v known=%v", waiting, known)
	}
	if _, _, known := pendingIn(dir, "conv-app", start, now); known {
		t.Fatal("a conversation no CLI log mentions (the desktop app) must be unknown")
	}
}

func TestLineTimeYearRollover(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 5, 0, time.Local)
	got, ok := lineTime("I1231 23:59:58.000000 1 x.go:1] y", now)
	if !ok || got.Year() != 2026 || got.Month() != 12 {
		t.Fatalf("lineTime = %v %v", got, ok)
	}
}
