package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestListSessionsPrefersOwnStateOverClaudeRPC(t *testing.T) {
	own, rpc := t.TempDir(), t.TempDir()
	write := func(dir, id string, st SessionState) {
		b, _ := json.Marshal(st)
		_ = os.WriteFile(filepath.Join(dir, "state-"+id+".json"), b, 0o644)
	}
	write(own, "s1", SessionState{Source: "claude", Status: "notification", AttentionKind: "question", LastActivity: 100})
	write(rpc, "s1", SessionState{Source: "claude", Status: "working", LastActivity: 200}) // fresher, but claude-rpc's
	write(rpc, "s2", SessionState{Source: "claude", Status: "working", LastActivity: 300}) // only claude-rpc knows it

	got := map[string]SessionState{}
	for _, s := range ListSessions(ListOptions{IncludeClaude: true, IncludeAntigravity: true, IncludeClaudeRPC: true, StateDir: own, ClaudeStateDir: rpc}) {
		got[s.SessionID] = s
	}
	if got["s1"].Status != "notification" || got["s1"].AttentionKind != "question" {
		t.Fatalf("vibe-rpc's own state should win: %+v", got["s1"])
	}
	if got["s2"].Status != "working" {
		t.Fatalf("claude-rpc-only sessions should still appear: %+v", got)
	}
}

func TestListSessionsOpenCodeToggle(t *testing.T) {
	own := t.TempDir()
	b, _ := json.Marshal(SessionState{Source: "opencode", Status: "working"})
	_ = os.WriteFile(filepath.Join(own, "state-oc.json"), b, 0o644)
	list := func(include bool) int {
		return len(ListSessions(ListOptions{IncludeAntigravity: true, IncludeClaude: true, IncludeOpenCode: include, StateDir: own, ClaudeStateDir: t.TempDir()}))
	}
	if list(true) != 1 || list(false) != 0 {
		t.Fatalf("include=%d exclude=%d", list(true), list(false))
	}
}

func TestToolRunning(t *testing.T) {
	now := int64(10_000_000)
	s := SessionState{Status: "working", CurrentTool: "bash", ToolStartedAt: now - 3*60_000}
	if !ToolRunning(s, now) {
		t.Fatal("3-minute tool should count as running")
	}
	if ToolRunning(SessionState{Status: "working", CurrentTool: "bash", ToolStartedAt: now - ToolRunWindowMs - 1}, now) {
		t.Fatal("tool past the window should not count")
	}
	if ToolRunning(SessionState{Status: "thinking", ToolStartedAt: now}, now) {
		t.Fatal("no tool in progress")
	}
}
