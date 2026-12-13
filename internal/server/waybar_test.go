package server

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestBuildWaybarIdleHidesModule(t *testing.T) {
	m := BuildWaybar(NotchFeed{Source: "claude", Status: "idle"}, "", time.Now())
	if m.Text != "" {
		t.Fatalf("idle text = %q, want empty so waybar hides the module", m.Text)
	}
	if !slices.Contains(m.Class, "idle") || !slices.Contains(m.Class, "claude") {
		t.Fatalf("classes = %v, want idle and claude", m.Class)
	}
}

func TestBuildWaybarWorking(t *testing.T) {
	now := time.UnixMilli(10_000_000)
	f := NotchFeed{
		Source: "claude", Status: "working", Active: true, Project: "vibe-rpc",
		SessionStart: now.Add(-(1*time.Hour + 3*time.Minute)).UnixMilli(),
		AppName:      "Claude Code", StatusLabel: "Editing", Details: "a < b & c",
	}
	m := BuildWaybar(f, "", now)
	if m.Text != "vibe-rpc · 1h 03m" {
		t.Fatalf("text = %q", m.Text)
	}
	if m.Class[0] != "working" || m.Alt != "claude" {
		t.Fatalf("class = %v alt = %q", m.Class, m.Alt)
	}
	if want := "a &lt; b &amp; c"; !strings.Contains(m.Tooltip, want) {
		t.Fatalf("tooltip %q should Pango-escape details to %q", m.Tooltip, want)
	}
}

func TestBuildWaybarAttentionWinsAndTemplateOverrides(t *testing.T) {
	f := NotchFeed{
		Source: "claude", Status: "working", Active: true, Paused: true,
		Attention: []notchAttention{{Source: "codex", Text: "Run tests?"}, {Source: "claude"}},
	}
	m := BuildWaybar(f, "", time.Now())
	if m.Class[0] != "attention" || m.Text != "Codex needs you (+1)" {
		t.Fatalf("class = %v text = %q", m.Class, m.Text)
	}
	if got := BuildWaybar(f, "custom", time.Now()).Text; got != "custom" {
		t.Fatalf("template text = %q", got)
	}
}

func TestBuildWaybarLimitPercentage(t *testing.T) {
	f := NotchFeed{Source: "claude"}
	f.Usage.Claude = claudeUsage{Source: "statusline", Session: &usageWindow{Pct: 0.42}, Week: &usageWindow{Pct: 0.93}}
	// Not recorded from a status line: ignored.
	f.Usage.Antigravity = agyUsage{Source: "setup", Session: &usageWindow{Pct: 1}}
	m := BuildWaybar(f, "", time.Now())
	if m.Percentage != 93 || !slices.Contains(m.Class, "limit-high") {
		t.Fatalf("percentage = %d classes = %v", m.Percentage, m.Class)
	}
	if !strings.Contains(m.Tooltip, "Claude 5h 42% · 7d 93%") {
		t.Fatalf("tooltip = %q", m.Tooltip)
	}
}

func TestShortElapsed(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Second:                    "0s",
		45 * time.Second:                "45s",
		12*time.Minute + 59*time.Second: "12m",
		2*time.Hour + 5*time.Minute:     "2h 05m",
	} {
		if got := shortElapsed(d); got != want {
			t.Errorf("shortElapsed(%v) = %q, want %q", d, got, want)
		}
	}
}
