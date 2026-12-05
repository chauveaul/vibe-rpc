package scanner

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseJcodeSessionWithJournal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("JCODE_HOME", home)
	sessionsDir := filepath.Join(home, "sessions")
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ts := func(sec int) string { return t0.Add(time.Duration(sec) * time.Second).Format(time.RFC3339) }

	snap := `{
		"id": "session_fox_1",
		"created_at": "` + ts(0) + `",
		"updated_at": "` + ts(30) + `",
		"working_dir": "/w/rust-app",
		"model": "claude-sonnet-4-6",
		"provider_key": "anthropic",
		"messages": [
			{
				"id": "m1",
				"role": "user",
				"timestamp": "` + ts(5) + `",
				"content": [{"type": "text", "text": "Fix main.rs"}]
			},
			{
				"id": "m2",
				"role": "assistant",
				"timestamp": "` + ts(15) + `",
				"content": [
					{"type": "tool_use", "id": "t1", "name": "read", "input": {"file_path": "src/main.rs"}},
					{"type": "tool_use", "id": "t2", "name": "edit", "input": {"file_path": "src/main.rs", "old_string": "a", "new_string": "b\nc"}}
				],
				"token_usage": {
					"input_tokens": 1000,
					"output_tokens": 250,
					"cache_read_input_tokens": 4000,
					"cache_creation_input_tokens": 500
				}
			},
			{
				"id": "m3",
				"role": "user",
				"display_role": "system",
				"timestamp": "` + ts(20) + `",
				"content": [{"type": "text", "text": "internal reminder"}]
			}
		]
	}`
	snapPath := filepath.Join(sessionsDir, "session_fox_1.json")
	if err := os.WriteFile(snapPath, []byte(snap), 0o644); err != nil {
		t.Fatal(err)
	}

	// Journal replays one already-seen message (must dedupe) and appends a bash commit + turn.
	journal := `{"meta":{"updated_at":"` + ts(30) + `","model":"claude-sonnet-4-6"},"append_messages":[{"id":"m2","role":"assistant","timestamp":"` + ts(15) + `","content":[{"type":"tool_use","id":"t1","name":"read","input":{"file_path":"src/main.rs"}}],"token_usage":{"input_tokens":9999,"output_tokens":9999}}]}` + "\n" +
		`{"meta":{"updated_at":"` + ts(60) + `","model":"claude-sonnet-4-6"},"append_messages":[{"id":"m4","role":"user","timestamp":"` + ts(40) + `","content":[{"type":"text","text":"Commit it"}]},{"id":"m5","role":"assistant","timestamp":"` + ts(55) + `","content":[{"type":"tool_use","id":"t3","name":"bash","input":{"command":"git commit -m fix"}}],"token_usage":{"input_tokens":500,"output_tokens":100}}]}` + "\n"
	if err := os.WriteFile(filepath.Join(sessionsDir, "session_fox_1.journal.jsonl"), []byte(journal), 0o644); err != nil {
		t.Fatal(err)
	}

	got := listJcodeSessions()
	if len(got) != 1 || got[0] != snapPath || !isJcodeSession(snapPath) {
		t.Fatalf("listJcodeSessions = %v", got)
	}
	s, err := ParseJcodeSession(snapPath)
	if err != nil || s == nil {
		t.Fatalf("parse = %+v, %v", s, err)
	}
	if s.Source != "jcode" || s.SessionID != "session_fox_1" || s.Project != "rust-app" || s.Model != "claude-sonnet-4-6" {
		t.Fatalf("meta: %+v", s)
	}
	if s.UserMessages != 2 {
		t.Fatalf("UserMessages = %d, want 2 (system display_role excluded)", s.UserMessages)
	}
	if s.ToolCalls != 3 || s.ToolBreakdown["read"] != 1 || s.ToolBreakdown["edit"] != 1 || s.ToolBreakdown["bash"] != 1 {
		t.Fatalf("tools = %d %v", s.ToolCalls, s.ToolBreakdown)
	}
	if s.Ships != 1 || s.BashCommands["git"] != 1 {
		t.Fatalf("ships=%d bash=%v", s.Ships, s.BashCommands)
	}
	if s.LinesAdded != 2 || s.LinesRemoved != 1 {
		t.Fatalf("lines +%d -%d, want +2 -1", s.LinesAdded, s.LinesRemoved)
	}
	if s.InputTokens != 1500 || s.OutputTokens != 350 || s.CacheReadTokens != 4000 || s.CacheWriteTokens != 500 {
		t.Fatalf("tokens = in:%d out:%d cr:%d cw:%d", s.InputTokens, s.OutputTokens, s.CacheReadTokens, s.CacheWriteTokens)
	}
	if s.Cost <= 0 {
		t.Fatalf("expected non-zero Claude API-equivalent cost, got %v", s.Cost)
	}
	if s.ActiveMs != 60_000 {
		t.Fatalf("ActiveMs = %d, want 60000", s.ActiveMs)
	}
}

func TestParseJcodeSessionSkipsDebug(t *testing.T) {
	home := t.TempDir()
	t.Setenv("JCODE_HOME", home)
	dir := filepath.Join(home, "sessions")
	_ = os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "debug_1.json")
	_ = os.WriteFile(p, []byte(`{"id":"debug_1","is_debug":true,"messages":[]}`), 0o644)
	s, err := ParseJcodeSession(p)
	if err != nil || s != nil {
		t.Fatalf("expected (nil, nil) for debug session, got (%+v, %v)", s, err)
	}
}

func TestJcodeNormalizeUsagePromptTokens(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	cases := []struct {
		name string
		raw  jcodeTokenUsage
		want int64
	}{
		// Anthropic: input is fresh only; prompt = input + cache read + cache write.
		{"disjoint", jcodeTokenUsage{PromptTokens: p(5500), InputTokens: 1000, CacheReadInputTokens: 4000, CacheCreationInputTokens: 500}, 1000},
		// Gemini/OpenAI-style: input already counts cache reads, even on a Claude session.
		{"inclusive", jcodeTokenUsage{PromptTokens: p(18872), InputTokens: 18872, CacheReadInputTokens: 16431}, 2441},
		// No prompt_tokens: keep the input as-is unless the provider is known to include cache reads.
		{"legacy", jcodeTokenUsage{InputTokens: 700, CacheReadInputTokens: 300}, 700},
	}
	for _, c := range cases {
		u := jcodeNormalizeUsage(&c.raw, false)
		if u.InputTokens != c.want || u.CacheReadTokens != c.raw.CacheReadInputTokens {
			t.Errorf("%s: got %+v, want input %d", c.name, u, c.want)
		}
	}
}

func TestJcodeIsUserPrompt(t *testing.T) {
	cases := []struct {
		blocks []jcodeBlock
		want   bool
	}{
		{[]jcodeBlock{{Type: "text", Text: "Fix the build"}}, true},
		{[]jcodeBlock{{Type: "image"}, {Type: "text", Text: "[image 1]"}}, true},
		{[]jcodeBlock{{Type: "tool_result"}}, false},
		{[]jcodeBlock{{Type: "tool_result"}, {Type: "image"}, {Type: "text", Text: "[Attached image associated with the preceding tool result: /tmp/shot.png]"}}, false},
		{[]jcodeBlock{{Type: "text", Text: "You have 3 incomplete todos. Continue working, or update the todo tool.\nActionable todos:"}}, false},
		{[]jcodeBlock{{Type: "text", Text: "You have 1 incomplete todo. Continue working, or update the todo tool."}}, false},
		{[]jcodeBlock{{Type: "text", Text: "  "}}, false},
	}
	for i, c := range cases {
		if got := jcodeIsUserPrompt(c.blocks); got != c.want {
			t.Errorf("case %d: got %v, want %v", i, got, c.want)
		}
	}
}
