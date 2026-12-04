package privacy

import (
	"path/filepath"
	"testing"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

func TestAutoDetectGithubPrivateDefaultsOff(t *testing.T) {
	cfg := config.Default()
	if cfg.Privacy.AutoDetectGithubPrivate == nil || *cfg.Privacy.AutoDetectGithubPrivate {
		t.Fatalf("AutoDetectGithubPrivate should default to false (opt-in), got %v", cfg.Privacy.AutoDetectGithubPrivate)
	}
}

func TestApplyRedactsSensitiveFieldsAcrossSnapshots(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))

	secretRepo := filepath.Join(tmp, "secret-repo")
	namedRepo := filepath.Join(tmp, "named-repo")
	if _, err := SetCwdVisibility(secretRepo, "hidden"); err != nil {
		t.Fatal(err)
	}
	if _, err := SetCwdVisibility(namedRepo, "name-only"); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	base := state.SessionState{
		Source:             "claude",
		Status:             "working",
		Cwd:                secretRepo,
		TranscriptPath:     "/home/user/.claude/secret.jsonl",
		CurrentFile:        "secret.go",
		CurrentTool:        "Edit",
		AttentionKind:      "permission",
		AttentionText:      "Run secret deploy?",
		JustShippedKind:    "commit",
		JustShippedSubject: "fix secret vulnerability",
		JustShippedBranch:  "sec/cve-123",
		MatchedTrigger:     &state.TriggerFrame{Details: "Deploying prod"},
		MatchedTriggerAt:   12345,
		TriggerFrame:       &state.TriggerFrame{Details: "Custom"},
		AgySession: &state.SessionSnapshot{
			Cwd:         secretRepo,
			CurrentTool: "edit_file",
			CurrentFile: "secret.go",
		},
		ClaudeSession: &state.SessionSnapshot{
			Cwd:         namedRepo,
			CurrentTool: "Edit",
			CurrentFile: "internal.go",
		},
		LiveSessions: []state.LiveSession{
			{Source: "claude", Cwd: secretRepo, Project: "secret-repo", Path: "/home/user/.claude/s1.jsonl"},
			{Source: "codex", Cwd: namedRepo, Project: "named-repo", Path: "/home/user/.codex/s2.jsonl"},
		},
		DualSessions: []state.SessionSnapshot{
			{Source: "jcode", Cwd: secretRepo, CurrentTool: "bash", CurrentFile: "secret.go"},
			{Source: "codex", Cwd: namedRepo, CurrentTool: "edit", CurrentFile: "internal.go"},
		},
	}

	out := Apply(base, cfg)
	if out.Privacy == nil || out.Privacy.Visibility != "hidden" {
		t.Fatalf("privacy = %+v, want hidden", out.Privacy)
	}
	if out.Cwd != "" || out.TranscriptPath != "" || out.CurrentFile != "" || out.CurrentTool != "" {
		t.Fatalf("hidden mode left workspace/file fields: %+v", out)
	}
	if out.JustShippedSubject != "" || out.JustShippedBranch != "" || out.JustShippedKind != "" {
		t.Fatalf("hidden mode left shipped fields: %+v", out)
	}
	if out.MatchedTrigger != nil || out.TriggerFrame != nil || out.AttentionText != "" || out.AttentionKind != "" {
		t.Fatalf("hidden mode left trigger/attention fields: %+v", out)
	}
	if out.AgySession.Cwd != "" || out.AgySession.CurrentFile != "" || out.AgySession.CurrentTool != "" {
		t.Fatalf("hidden AgySession not sanitized: %+v", out.AgySession)
	}
	if out.ClaudeSession.CurrentFile != "" || out.ClaudeSession.CurrentTool != "" {
		t.Fatalf("name-only ClaudeSession leaked file/tool: %+v", out.ClaudeSession)
	}
	if out.LiveSessions[0].Cwd != "" || out.LiveSessions[0].Project != "" || out.LiveSessions[0].Path != "" {
		t.Fatalf("hidden LiveSession not sanitized: %+v", out.LiveSessions[0])
	}
	if out.LiveSessions[1].Project != "named-repo" {
		t.Fatalf("name-only LiveSession should keep project name: %+v", out.LiveSessions[1])
	}
	if out.DualSessions[0].Cwd != "" || out.DualSessions[0].CurrentFile != "" || out.DualSessions[0].CurrentTool != "" {
		t.Fatalf("hidden DualSession not sanitized: %+v", out.DualSessions[0])
	}
	if out.DualSessions[1].Cwd != namedRepo || out.DualSessions[1].CurrentFile != "" || out.DualSessions[1].CurrentTool != "" {
		t.Fatalf("name-only DualSession leaked file/tool: %+v", out.DualSessions[1])
	}

	// Name-only repo keeps project cwd but strips branch/commit subject/file/triggers/attention.
	named := base
	named.Cwd = namedRepo
	out2 := Apply(named, cfg)
	if out2.Privacy == nil || out2.Privacy.Visibility != "name-only" {
		t.Fatalf("privacy = %+v, want name-only", out2.Privacy)
	}
	if out2.Cwd != namedRepo || out2.CurrentFile != "" || out2.JustShippedSubject != "" || out2.JustShippedBranch != "" || out2.MatchedTrigger != nil || out2.AttentionText != "" {
		t.Fatalf("name-only mode leaked sensitive fields: %+v", out2)
	}
}
