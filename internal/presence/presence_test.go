package presence

import (
	"testing"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

func TestResolveAppName(t *testing.T) {
	cfg := config.Default()

	// Only Antigravity active
	agyOnly := state.SessionState{Source: "antigravity", Status: "working", AntigravityActive: true}
	if got := ResolveAppName(agyOnly, cfg); got != "Antigravity" {
		t.Fatalf("expected Antigravity, got %q", got)
	}

	// Only Claude Code active
	ccOnly := state.SessionState{Source: "claude", Status: "working", ClaudeActive: true}
	if got := ResolveAppName(ccOnly, cfg); got != "Claude Code" {
		t.Fatalf("expected Claude Code, got %q", got)
	}

	// Both Antigravity & Claude Code active
	both := state.SessionState{Source: "antigravity", Status: "working", AntigravityActive: true, ClaudeActive: true}
	if got := ResolveAppName(both, cfg); got != "Antigravity & Claude" {
		t.Fatalf("expected Antigravity & Claude, got %q", got)
	}

	// Dynamic app name disabled -> always uses cfg.AppName
	cfgStatic := config.Default()
	cfgStatic.AppName = "Custom Name"
	cfgStatic.DynamicAppName = config.BoolPtr(false)
	if got := ResolveAppName(both, cfgStatic); got != "Custom Name" {
		t.Fatalf("expected Custom Name when dynamicAppName=false, got %q", got)
	}

	// Standalone agents always resolve to their own display name when dynamicAppName=true,
	// even if Antigravity / Claude Code are also active in the background.
	for _, tc := range []struct {
		source string
		want   string
	}{
		{"opencode", "OpenCode"},
		{"codex", "Codex"},
		{"copilot", "Copilot"},
		{"jcode", "jcode"},
	} {
		st := state.SessionState{
			Source:            tc.source,
			Status:            "working",
			AntigravityActive: true,
			ClaudeActive:      true,
			SourcesComputed:   true,
		}
		if got := ResolveAppName(st, cfg); got != tc.want {
			t.Fatalf("ResolveAppName(source=%q) = %q, want %q", tc.source, got, tc.want)
		}
	}
}

func TestComputeActiveSources(t *testing.T) {
	cfg := config.Default()
	now := int64(1_700_000_000_000)

	sessions := []state.SessionState{
		{Source: "antigravity", Status: "working", LastActivity: now - 5_000},
		{Source: "claude", Status: "thinking", LastActivity: now - 10_000},
	}
	agy, cc := ComputeActiveSources(sessions, nil, nil, nil, cfg, now)
	if !agy || !cc {
		t.Fatalf("expected both active, got agy=%v cc=%v", agy, cc)
	}

	// Closed Claude session should not count
	sessions[1].ClaudeClosed = true
	agy, cc = ComputeActiveSources(sessions, nil, nil, nil, cfg, now)
	if !agy || cc {
		t.Fatalf("expected only agy active, got agy=%v cc=%v", agy, cc)
	}

	// Running OS processes should also trigger both
	tTrue := true
	tFalse := false
	agy, cc = ComputeActiveSources(nil, nil, &tTrue, &tTrue, cfg, now)
	if !agy || !cc {
		t.Fatalf("expected both active from OS processes, got agy=%v cc=%v", agy, cc)
	}

	// Once Claude OS process exits (claudeProc=false), lingering recent sessions/transcripts must NOT keep Claude active.
	sessions[1].ClaudeClosed = false
	live := []state.LiveSession{
		{Source: "antigravity", Mtime: now - 2_000},
		{Source: "claude", Mtime: now - 3_000},
	}
	agy, cc = ComputeActiveSources(sessions, live, &tTrue, &tFalse, cfg, now)
	if !agy || cc {
		t.Fatalf("expected claude=false when claudeProc=false despite recent session/transcript, got agy=%v cc=%v", agy, cc)
	}
	st := state.SessionState{
		Source:            "antigravity",
		Status:            "working",
		LiveSessions:      live,
		AntigravityActive: agy,
		ClaudeActive:      cc,
		SourcesComputed:   true,
	}
	if got := ResolveAppName(st, cfg); got != "Antigravity" {
		t.Fatalf("expected Antigravity after Claude closes, got %q", got)
	}

	// Standalone agents (including jcode) must not mark Antigravity active.
	standalone := []state.SessionState{
		{Source: "jcode", Status: "working", LastActivity: now - 2_000},
		{Source: "copilot", Status: "working", LastActivity: now - 2_000},
		{Source: "codex", Status: "working", LastActivity: now - 2_000},
		{Source: "opencode", Status: "working", LastActivity: now - 2_000},
	}
	standaloneLive := []state.LiveSession{
		{Source: "jcode", Mtime: now - 2_000},
		{Source: "opencode", Mtime: now - 2_000},
	}
	agy, cc = ComputeActiveSources(standalone, standaloneLive, nil, nil, cfg, now)
	if agy || cc {
		t.Fatalf("standalone sessions should not activate agy/cc, got agy=%v cc=%v", agy, cc)
	}
}

func TestResolveDiscordImageKey(t *testing.T) {
	cfg := config.Default()
	gotAgy := ResolveDiscordImageKey(cfg, "antigravity", "working", "gemini-4-neon-high")
	wantAgy := config.DefaultGifBaseURL + "/agy-working.gif?v=" + config.GifAssetVersion
	if gotAgy != wantAgy {
		t.Fatalf("expected %q, got %q", wantAgy, gotAgy)
	}

	gotCC := ResolveDiscordImageKey(cfg, "claude", "working", "claude-sonnet-4-6")
	wantCC := config.DefaultGifBaseURL + "/claude-working.gif?v=" + config.GifAssetVersion
	if gotCC != wantCC {
		t.Fatalf("expected custom Claude GIF (%q), got %q", wantCC, gotCC)
	}

	gotDual := ResolveDiscordImageKey(cfg, "antigravity", "dual", "gemini-4-neon-high")
	wantDual := config.DefaultGifBaseURL + "/agy-dual.gif?v=" + config.GifAssetVersion
	if gotDual != wantDual {
		t.Fatalf("expected Dual Wielding GIF (%q), got %q", wantDual, gotDual)
	}

	gotJcode := ResolveDiscordImageKey(cfg, "jcode", "working", "claude-opus-5-5")
	wantJcode := config.DefaultGifBaseURL + "/jcode-working.gif?v=" + config.GifAssetVersion
	if gotJcode != wantJcode {
		t.Fatalf("expected jcode GIF (%q), got %q", wantJcode, gotJcode)
	}
}

func TestDualWieldingDetection(t *testing.T) {
	cfg := config.Default()
	now := int64(1_700_000_000_000)
	sessions := []state.SessionState{
		{Source: "antigravity", Status: "working", Cwd: "/tmp/vibe-rpc", Model: "gemini-4-neon-high", CurrentFile: "server.go", LastActivity: now - 2_000},
		{Source: "claude", Status: "working", Cwd: "/tmp/web-app", Model: "claude-opus-4-6", CurrentFile: "app.go", LastActivity: now - 3_000},
	}
	agySnap, ccSnap := PickDualSnapshots(sessions, nil, cfg, now)
	if agySnap == nil || ccSnap == nil {
		t.Fatalf("expected both snapshots, got agy=%v cc=%v", agySnap, ccSnap)
	}
	if agySnap.CurrentFile != "server.go" || ccSnap.CurrentFile != "app.go" {
		t.Fatalf("unexpected files: agy=%q cc=%q", agySnap.CurrentFile, ccSnap.CurrentFile)
	}
	st := state.SessionState{
		Source:            "antigravity",
		Status:            "working",
		AntigravityActive: true,
		ClaudeActive:      true,
		AgySession:        agySnap,
		ClaudeSession:     ccSnap,
	}
	if !IsDualWorking(st) {
		t.Fatal("expected IsDualWorking=true when both agents are active & working")
	}

	// Standalone sessions (e.g. jcode) must not be picked as AgySession or trigger dual mode.
	jcodeOnly := []state.SessionState{
		{Source: "jcode", Status: "working", Cwd: "/tmp/portfolio", Model: "claude-opus-5-5", LastActivity: now - 1_000},
	}
	if agySnap, ccSnap := PickDualSnapshots(jcodeOnly, nil, cfg, now); agySnap != nil || ccSnap != nil {
		t.Fatalf("expected nil dual snapshots for jcode-only, got agy=%+v cc=%+v", agySnap, ccSnap)
	}
	jcodeSt := state.SessionState{
		Source:            "jcode",
		Status:            "working",
		AntigravityActive: true,
		ClaudeActive:      true,
	}
	if IsDualWorking(jcodeSt) {
		t.Fatal("expected IsDualWorking=false for standalone jcode session")
	}
}

func TestDiscordFilters(t *testing.T) {
	cfg := config.Default()
	cfg.DiscordSources.Claude = config.BoolPtr(false)
	o := DiscordListOptions(cfg)
	if !o.IncludeAntigravity || o.IncludeClaude || !o.IncludeOpenCode {
		t.Fatalf("options = %+v", o)
	}
	live := []state.LiveSession{{Source: "claude"}, {Source: "antigravity"}, {Source: "opencode"}}
	got := FilterLiveForDiscord(live, cfg)
	if len(got) != 2 || got[0].Source != "antigravity" || got[1].Source != "opencode" {
		t.Fatalf("filtered = %+v", got)
	}
}

func TestUniversalDualWielding(t *testing.T) {
	cfg := config.Default()
	now := int64(1_700_000_000_000)

	// Antigravity + jcode concurrently active -> universal dual wielding.
	sessions := []state.SessionState{
		{Source: "antigravity", Status: "working", Cwd: "/tmp/vibe-rpc", Model: "gemini-4-neon-high", CurrentFile: "presence.go", LastActivity: now - 3_000},
		{Source: "jcode", Status: "working", Cwd: "/tmp/portfolio", Model: "claude-opus-5-5", CurrentFile: "page.tsx", LastActivity: now - 1_000},
	}
	st := sessions[1]
	ApplyActiveOverlay(&st, sessions, nil, nil, nil, cfg, now)
	if !IsDualWorking(st) {
		t.Fatalf("expected IsDualWorking=true for antigravity+jcode, active=%v dual=%+v", st.ActiveSources, st.DualSessions)
	}
	if got := ResolveAppName(st, cfg); got != "Antigravity & jcode" {
		t.Fatalf("ResolveAppName(antigravity+jcode) = %q, want %q", got, "Antigravity & jcode")
	}

	// Claude Code + Codex concurrently active -> universal dual wielding.
	ccCodex := []state.SessionState{
		{Source: "claude", Status: "idle", Cwd: "/tmp/api", Model: "claude-opus-4-6", LastActivity: now - 10_000},
		{Source: "codex", Status: "working", Cwd: "/tmp/web", Model: "gpt-5-codex", LastActivity: now - 2_000},
	}
	st2 := ccCodex[1]
	ApplyActiveOverlay(&st2, ccCodex, nil, nil, nil, cfg, now)
	if !IsDualWorking(st2) {
		t.Fatalf("expected IsDualWorking=true for claude+codex, active=%v", st2.ActiveSources)
	}
	if got := ResolveAppName(st2, cfg); got != "Claude & Codex" {
		t.Fatalf("ResolveAppName(claude+codex) = %q, want %q", got, "Claude & Codex")
	}

	// Three agents active at once -> "Antigravity, Claude & jcode".
	three := []state.SessionState{
		{Source: "antigravity", Status: "working", Cwd: "/tmp/a", LastActivity: now - 2_000},
		{Source: "claude", Status: "idle", Cwd: "/tmp/b", LastActivity: now - 5_000},
		{Source: "jcode", Status: "working", Cwd: "/tmp/c", LastActivity: now - 1_000},
	}
	st3 := three[2]
	ApplyActiveOverlay(&st3, three, nil, nil, nil, cfg, now)
	if !IsDualWorking(st3) {
		t.Fatalf("expected IsDualWorking=true for 3 agents")
	}
	if got := ResolveAppName(st3, cfg); got != "Antigravity, Claude & jcode" {
		t.Fatalf("ResolveAppName(3 agents) = %q, want %q", got, "Antigravity, Claude & jcode")
	}

	// Dormant Antigravity OS process (no recent session) must NOT turn solo jcode into dual wielding.
	tTrue := true
	soloJcode := []state.SessionState{
		{Source: "jcode", Status: "working", Cwd: "/tmp/portfolio", Model: "claude-opus-5-5", LastActivity: now - 1_000},
	}
	st4 := soloJcode[0]
	ApplyActiveOverlay(&st4, soloJcode, nil, &tTrue, nil, cfg, now)
	if IsDualWorking(st4) {
		t.Fatalf("dormant Antigravity process should not trigger dual wielding for solo jcode: active=%v", st4.ActiveSources)
	}
	if got := ResolveAppName(st4, cfg); got != "jcode" {
		t.Fatalf("ResolveAppName(solo jcode) = %q, want %q", got, "jcode")
	}
}
