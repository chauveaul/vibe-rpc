package readmesync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/card"
	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
)

// State tracks the last README sync attempt so unchanged renders skip pushes
// and daemon restarts respect the configured interval.
type State struct {
	LastHash        string    `json:"lastHash,omitempty"`
	LastPushedAt    time.Time `json:"lastPushedAt,omitempty"`
	LastAttemptedAt time.Time `json:"lastAttemptedAt,omitempty"`
	LastRemote      string    `json:"lastRemote,omitempty"`
	LastBranch      string    `json:"lastBranch,omitempty"`
	LastFiles       []string  `json:"lastFiles,omitempty"`
	LastError       string    `json:"lastError,omitempty"`
}

// Options tunes a single Sync call.
type Options struct {
	Force     bool
	DryRun    bool
	Now       time.Time
	StatePath string
}

// Result describes the outcome of Sync.
type Result struct {
	Remote  string
	Branch  string
	Files   []string
	Bytes   int
	Hash    string
	Skipped bool
	DryRun  bool
}

// StatePath returns the persistent JSON path for sync state.
func StatePath() string {
	return filepath.Join(paths.DataDir(), "readme-sync.json")
}

// LoadState reads the last sync state from disk, returning an empty State if absent.
func LoadState(path string) State {
	if path == "" {
		path = StatePath()
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return State{}
	}
	var st State
	_ = json.Unmarshal(b, &st)
	return st
}

// SaveState atomically persists State to disk.
func SaveState(path string, st State) error {
	if path == "" {
		path = StatePath()
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return paths.WriteFileAtomic(path, b, 0o600)
}

// ShouldSync reports whether a periodic daemon sync is due.
func ShouldSync(cfg config.ReadmeSyncConfig, st State, now time.Time) bool {
	if !cfg.Enabled || cfg.ResolveRemote() == "" {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	interval := time.Duration(cfg.EffectiveIntervalMin()) * time.Minute
	last := st.LastAttemptedAt
	if st.LastPushedAt.After(last) {
		last = st.LastPushedAt
	}
	if last.IsZero() {
		return true
	}
	return now.Sub(last) >= interval
}

// CardFilename maps a configured card kind to its output filename on the stats branch.
func CardFilename(kind string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "activity", "calendar", "heatmap":
		return "activity.png", nil
	case "card", "stats":
		return "card.png", nil
	default:
		return "", fmt.Errorf("unknown card kind %q (supported: activity, card)", kind)
	}
}

// Render builds all configured PNG cards in memory and computes a deterministic
// content hash bound to the target remote and branch.
func Render(agg *scanner.Aggregate, cfg config.ReadmeSyncConfig, now time.Time) (map[string][]byte, string, error) {
	if agg == nil {
		agg = &scanner.Aggregate{}
	}
	if now.IsZero() {
		now = time.Now()
	}
	scale := cfg.EffectiveScale()
	files := map[string][]byte{}
	for _, kind := range cfg.EffectiveCards() {
		name, err := CardFilename(kind)
		if err != nil {
			return nil, "", err
		}
		if _, exists := files[name]; exists {
			continue
		}
		var buf bytes.Buffer
		switch name {
		case "activity.png":
			err = card.WriteHeatmapPNG(&buf, agg, now, scale)
		case "card.png":
			err = card.WritePNG(&buf, card.FromAggregate(agg), scale)
		}
		if err != nil {
			return nil, "", fmt.Errorf("render %s: %w", name, err)
		}
		files[name] = buf.Bytes()
	}
	return files, contentHash(cfg.ResolveRemote(), cfg.EffectiveBranch(), files), nil
}

func contentHash(remote, branch string, files map[string][]byte) string {
	h := sha256.New()
	_, _ = h.Write([]byte(remote))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(branch))
	_, _ = h.Write([]byte{0})
	names := sortedKeys(files)
	for _, name := range names {
		_, _ = h.Write([]byte(name))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write(files[name])
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func sortedKeys(m map[string][]byte) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Sync renders the configured cards and, if changed (or Force is set), pushes them
// as a single-commit orphan branch to the configured git remote.
func Sync(ctx context.Context, agg *scanner.Aggregate, cfg config.ReadmeSyncConfig, opts Options) (Result, error) {
	remote := cfg.ResolveRemote()
	if remote == "" {
		return Result{}, errors.New("README sync remote is not configured (run `vibe-rpc readme-sync setup <owner/repo>`)")
	}
	branch := cfg.EffectiveBranch()
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	statePath := opts.StatePath
	if statePath == "" {
		statePath = StatePath()
	}

	files, hash, err := Render(agg, cfg, now)
	if err != nil {
		return Result{}, err
	}
	names := sortedKeys(files)
	totalBytes := 0
	for _, b := range files {
		totalBytes += len(b)
	}

	res := Result{
		Remote: remote,
		Branch: branch,
		Files:  names,
		Bytes:  totalBytes,
		Hash:   hash,
		DryRun: opts.DryRun,
	}

	prev := LoadState(statePath)
	if !opts.Force && prev.LastHash == hash && prev.LastRemote == remote && prev.LastBranch == branch {
		res.Skipped = true
		if !opts.DryRun {
			prev.LastAttemptedAt = now.UTC()
			prev.LastError = ""
			_ = SaveState(statePath, prev)
		}
		return res, nil
	}

	if opts.DryRun {
		return res, nil
	}

	if err := Push(ctx, files, remote, branch); err != nil {
		prev.LastAttemptedAt = now.UTC()
		prev.LastError = err.Error()
		_ = SaveState(statePath, prev)
		return res, err
	}

	next := State{
		LastHash:        hash,
		LastPushedAt:    now.UTC(),
		LastAttemptedAt: now.UTC(),
		LastRemote:      remote,
		LastBranch:      branch,
		LastFiles:       names,
		LastError:       "",
	}
	_ = SaveState(statePath, next)
	return res, nil
}

// Push writes files to a fresh temporary git repository on an orphan branch
// and force-pushes a single commit to remote:refs/heads/<branch>.
func Push(ctx context.Context, files map[string][]byte, remote, branch string) error {
	if len(files) == 0 {
		return errors.New("no files to push")
	}
	if strings.TrimSpace(remote) == "" {
		return errors.New("remote is required")
	}
	if strings.TrimSpace(branch) == "" || strings.HasPrefix(branch, "-") {
		return fmt.Errorf("invalid branch name %q", branch)
	}

	tmpDir, err := os.MkdirTemp("", "vibe-rpc-readme-sync-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	names := sortedKeys(files)
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(tmpDir, name), files[name], 0o644); err != nil { //nolint:gosec // G306: card images committed to a public README branch
			return fmt.Errorf("write %s: %w", name, err)
		}
	}

	if err := runGit(ctx, tmpDir, "init", "-q", "-b", branch); err != nil {
		// Older git without `init -b`: fall back to `init` + `checkout -B`.
		if err2 := runGit(ctx, tmpDir, "init", "-q"); err2 != nil {
			return err
		}
		if err2 := runGit(ctx, tmpDir, "checkout", "-q", "-B", branch); err2 != nil {
			return err2
		}
	}
	if err := runGit(ctx, tmpDir, "config", "user.name", "vibe-rpc"); err != nil {
		return err
	}
	if err := runGit(ctx, tmpDir, "config", "user.email", "vibe-rpc@users.noreply.github.com"); err != nil {
		return err
	}
	addArgs := append([]string{"add", "--"}, names...)
	if err := runGit(ctx, tmpDir, addArgs...); err != nil {
		return err
	}
	if err := runGit(ctx, tmpDir, "commit", "-q", "-m", "Update vibe-rpc activity"); err != nil {
		return err
	}
	if err := runGit(ctx, tmpDir, "push", "-q", "--force", remote, "HEAD:refs/heads/"+branch); err != nil {
		return err
	}
	return nil
}

func runGit(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // G204: git with arguments built in this file
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String())
		if msg != "" {
			return fmt.Errorf("git %s: %s", args[0], msg)
		}
		return fmt.Errorf("git %s: %w", args[0], err)
	}
	return nil
}
