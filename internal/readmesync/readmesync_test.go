package readmesync

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
)

func TestSyncToLocalBareRepoAndSkipUnchanged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	bare := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", "-q", bare).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare failed: %v (%s)", err, string(out))
	}

	stateFile := filepath.Join(t.TempDir(), "readme-sync.json")
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	agg := &scanner.Aggregate{
		Sessions:      12,
		ActiveMs:      3600_000,
		Streak:        4,
		LongestStreak: 7,
		ByDay: map[string]*scanner.DayBucket{
			"2026-12-04": {ActiveMs: 3600_000, Sessions: 2},
		},
	}
	cfg := config.ReadmeSyncConfig{
		Enabled:     true,
		Remote:      bare,
		Branch:      "vibe-rpc-stats",
		IntervalMin: 60,
		Scale:       1,
		Cards:       []string{"activity"},
	}

	res, err := Sync(context.Background(), agg, cfg, Options{Now: now, StatePath: stateFile})
	if err != nil {
		t.Fatalf("first Sync failed: %v", err)
	}
	if res.Skipped {
		t.Fatalf("expected first sync not to be skipped")
	}
	if len(res.Files) != 1 || res.Files[0] != "activity.png" {
		t.Fatalf("unexpected files: %v", res.Files)
	}
	if res.Bytes == 0 {
		t.Fatalf("expected non-empty PNG payload")
	}

	// Verify bare repo has exactly 1 commit on vibe-rpc-stats containing activity.png.
	countOut, err := exec.Command("git", "--git-dir", bare, "rev-list", "--count", "refs/heads/vibe-rpc-stats").CombinedOutput()
	if err != nil {
		t.Fatalf("rev-list failed: %v (%s)", err, string(countOut))
	}
	if strings.TrimSpace(string(countOut)) != "1" {
		t.Fatalf("expected 1 orphan commit, got %q", strings.TrimSpace(string(countOut)))
	}
	lsOut, err := exec.Command("git", "--git-dir", bare, "ls-tree", "--name-only", "refs/heads/vibe-rpc-stats").CombinedOutput()
	if err != nil {
		t.Fatalf("ls-tree failed: %v (%s)", err, string(lsOut))
	}
	if strings.TrimSpace(string(lsOut)) != "activity.png" {
		t.Fatalf("expected activity.png on branch, got %q", strings.TrimSpace(string(lsOut)))
	}

	// Second call with identical data should skip push cleanly.
	res2, err := Sync(context.Background(), agg, cfg, Options{Now: now, StatePath: stateFile})
	if err != nil {
		t.Fatalf("second Sync failed: %v", err)
	}
	if !res2.Skipped {
		t.Fatalf("expected unchanged sync to be skipped")
	}

	// Force should push again and still leave a single orphan commit.
	res3, err := Sync(context.Background(), agg, cfg, Options{Now: now, StatePath: stateFile, Force: true})
	if err != nil {
		t.Fatalf("forced Sync failed: %v", err)
	}
	if res3.Skipped {
		t.Fatalf("expected forced sync not to skip")
	}
	countOut, err = exec.Command("git", "--git-dir", bare, "rev-list", "--count", "refs/heads/vibe-rpc-stats").CombinedOutput()
	if err != nil {
		t.Fatalf("rev-list after force failed: %v (%s)", err, string(countOut))
	}
	if strings.TrimSpace(string(countOut)) != "1" {
		t.Fatalf("expected single orphan commit after force push, got %q", strings.TrimSpace(string(countOut)))
	}
}

func TestShouldSyncRespectsInterval(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	cfg := config.ReadmeSyncConfig{Enabled: true, Remote: "chauveaul/chauveaul", IntervalMin: 60}

	if !ShouldSync(cfg, State{}, now) {
		t.Fatalf("expected initial sync to be due")
	}
	if ShouldSync(cfg, State{LastPushedAt: now.Add(-30 * time.Minute)}, now) {
		t.Fatalf("expected sync within interval not to be due")
	}
	if !ShouldSync(cfg, State{LastPushedAt: now.Add(-61 * time.Minute)}, now) {
		t.Fatalf("expected sync after interval to be due")
	}
	disabled := cfg
	disabled.Enabled = false
	if ShouldSync(disabled, State{}, now) {
		t.Fatalf("disabled config should never sync")
	}
}

func TestRemoteAndRawURLHelpers(t *testing.T) {
	cfg := config.ReadmeSyncConfig{Remote: "chauveaul/chauveaul"}
	if got := cfg.ResolveRemote(); got != "git@github.com:chauveaul/chauveaul.git" {
		t.Fatalf("ResolveRemote = %q", got)
	}
	if got := cfg.RawURL("activity.png"); got != "https://raw.githubusercontent.com/chauveaul/chauveaul/vibe-rpc-stats/activity.png" {
		t.Fatalf("RawURL = %q", got)
	}

	sshCfg := config.ReadmeSyncConfig{Remote: "git@github.com:chauveaul/chauveaul.git", Branch: "stats"}
	if got := sshCfg.GitHubSlug(); got != "chauveaul/chauveaul" {
		t.Fatalf("GitHubSlug = %q", got)
	}
	if got := sshCfg.RawURL("activity.png"); got != "https://raw.githubusercontent.com/chauveaul/chauveaul/stats/activity.png" {
		t.Fatalf("RawURL(custom branch) = %q", got)
	}
}
