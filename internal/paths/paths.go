package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Version is overridden at release build time via
// -ldflags "-X github.com/chauveaul/vibe-rpc/internal/paths.Version=<tag>".
var Version = "2.0.0"

func HomeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

func UserConfigDir() string {
	dir := userConfigDirFor("vibe-rpc")
	migrateOnce(userConfigDirFor("agy-rpc"), dir)
	return dir
}

// migrateOnce moves a pre-rename agy-rpc directory to its vibe-rpc location
// exactly once per process, only when the new location does not exist yet.
var migrated sync.Map

func migrateOnce(oldDir, newDir string) {
	if _, loaded := migrated.LoadOrStore(newDir, true); loaded {
		return
	}
	if _, err := os.Stat(newDir); err == nil {
		return
	}
	if fi, err := os.Stat(oldDir); err == nil && fi.IsDir() {
		_ = os.MkdirAll(filepath.Dir(newDir), 0o755) //nolint:gosec // G301: the parent of the data dir, e.g. ~/.config, which everyone creates 0755
		_ = os.Rename(oldDir, newDir)
	}
}

func userConfigDirFor(name string) string {
	switch runtime.GOOS {
	case "windows":
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			return filepath.Join(appdata, name)
		}
		return filepath.Join(HomeDir(), "AppData", "Roaming", name)
	case "darwin":
		return filepath.Join(HomeDir(), "Library", "Application Support", name)
	default:
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, name)
		}
		return filepath.Join(HomeDir(), ".config", name)
	}
}

func ConfigPath() string {
	if p := os.Getenv("VIBE_RPC_CONFIG"); p != "" {
		return p
	}
	return filepath.Join(UserConfigDir(), "config.json")
}

func StateDir() string {
	if d := os.Getenv("VIBE_RPC_STATE_DIR"); d != "" {
		return d
	}
	stateDirOnce.Do(func() { stateDir = defaultStateDir(os.TempDir()) })
	return stateDir
}

var (
	stateDirOnce sync.Once
	stateDir     string
)

// defaultStateDir picks where live state, sockets and logs go. macOS and
// Windows give each user a private temp dir, so <temp>/vibe-rpc is safe
// there (and VibeNotch's Swift code computes the same path). On Linux the
// temp dir is usually /tmp, which every user can write: anyone could create
// /tmp/vibe-rpc first, read our state and plant files we'd trust. There the
// folder gets the user's id in its name and must be ours; if someone else
// already holds that name, state moves under the home folder instead.
func defaultStateDir(base string) string {
	if !sharedDir(base) {
		return filepath.Join(base, "vibe-rpc")
	}
	dir := filepath.Join(base, fmt.Sprintf("vibe-rpc-%d", os.Getuid()))
	if EnsurePrivateDir(dir) == nil {
		return dir
	}
	return filepath.Join(HomeDir(), ".cache", "vibe-rpc", "state")
}

// sharedDir reports whether other users can create entries in dir.
func sharedDir(dir string) bool {
	if runtime.GOOS == "windows" {
		return false // per-user %TEMP%; Unix mode bits mean nothing there
	}
	fi, err := os.Stat(dir)
	return err == nil && fi.Mode().Perm()&0o002 != 0
}

func StatePath() string      { return filepath.Join(StateDir(), "state.json") }
func PidPath() string        { return filepath.Join(StateDir(), "daemon.pid") }
func LogPath() string        { return filepath.Join(StateDir(), "daemon.log") }
func DaemonInfoPath() string { return filepath.Join(StateDir(), "daemon.json") }
func PausePath() string      { return filepath.Join(StateDir(), "pause.json") }
func SpawnMarker() string    { return filepath.Join(StateDir(), "daemon-spawn.ts") }

func DataDir() string {
	if d := os.Getenv("VIBE_RPC_DATA_DIR"); d != "" {
		return d
	}
	dir := filepath.Join(HomeDir(), ".vibe-rpc")
	migrateOnce(filepath.Join(HomeDir(), ".agy-rpc"), dir)
	return dir
}

func AggregatePath() string   { return filepath.Join(DataDir(), "aggregate.json") }
func ScanCachePath() string   { return filepath.Join(DataDir(), "scan-cache.json") }
func EventsLogPath() string   { return filepath.Join(DataDir(), "events.jsonl") }
func DuetUsagePath() string   { return filepath.Join(DataDir(), "duet-usage.json") }
func SessionCwdsPath() string { return filepath.Join(DataDir(), "session-cwds.json") }
func PrivateListPath() string {
	if p := os.Getenv("VIBE_RPC_PRIVATE_LIST"); p != "" {
		return p
	}
	return filepath.Join(DataDir(), "private-list.json")
}
func VersionStampPath() string { return filepath.Join(DataDir(), "version") }
func StoppedPath() string      { return filepath.Join(DataDir(), "stopped") }

// Antigravity directories (CLI, Antigravity 2.0 App, Antigravity IDE).
func GeminiHome() string       { return filepath.Join(HomeDir(), ".gemini") }
func AgyConfigDir() string     { return filepath.Join(GeminiHome(), "config") }
func AgyHooksPath() string     { return filepath.Join(AgyConfigDir(), "hooks.json") }
func AgyMcpConfigPath() string { return filepath.Join(AgyConfigDir(), "mcp_config.json") }
func AgyCLISettingsPath() string {
	return filepath.Join(GeminiHome(), "antigravity-cli", "settings.json")
}

func AgyBrainDirs() []string {
	g := GeminiHome()
	return []string{
		filepath.Join(g, "antigravity-cli", "brain"),
		filepath.Join(g, "antigravity", "brain"),
		filepath.Join(g, "antigravity-ide", "brain"),
	}
}

// Claude Code directories for combined activity tracking.
func ClaudeHome() string        { return filepath.Join(HomeDir(), ".claude") }
func ClaudeProjectsDir() string { return filepath.Join(ClaudeHome(), "projects") }
func ClaudeSettingsPath() string {
	return filepath.Join(ClaudeHome(), "settings.json")
}
func ClaudeConfigPath() string {
	if p := os.Getenv("VIBE_RPC_CLAUDE_CONFIG"); p != "" {
		return p
	}
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, ".claude.json")
	}
	return filepath.Join(HomeDir(), ".claude.json")
}
func ClaudeRPCStateDir() string {
	if d := os.Getenv("CLAUDE_RPC_STATE_DIR"); d != "" {
		return d
	}
	return filepath.Join(os.TempDir(), "claude-rpc")
}
func ClaudeRPCPidPath() string { return filepath.Join(ClaudeRPCStateDir(), "daemon.pid") }

// JcodeHome is jcode's data dir ($JCODE_HOME, default ~/.jcode).
func JcodeHome() string {
	if d := os.Getenv("JCODE_HOME"); d != "" {
		return d
	}
	return filepath.Join(HomeDir(), ".jcode")
}

// JcodeAnthropicUsageCachePath is jcode's cross-process Anthropic OAuth usage
// cache, updated on every Anthropic OAuth response header and /usage fetch.
func JcodeAnthropicUsageCachePath() string {
	return filepath.Join(JcodeHome(), "anthropic_usage_cache.json")
}

// JcodeAntigravityModelsCachePath is jcode's persisted Antigravity model
// catalog cache, which records per-model 5-hour quota readings from
// /v1internal:fetchAvailableModels.
func JcodeAntigravityModelsCachePath() string {
	if p := os.Getenv("VIBE_RPC_JCODE_AGY_CACHE"); p != "" {
		return p
	}
	if d := os.Getenv("JCODE_HOME"); d != "" {
		return filepath.Join(d, "antigravity_models_cache.json")
	}
	return filepath.Join(userConfigDirFor("jcode"), "antigravity_models_cache.json")
}

func CanonicalExeName() string {
	if runtime.GOOS == "windows" {
		return "vibe-rpc.exe"
	}
	return "vibe-rpc"
}

func CanonicalInstallDir() string { return filepath.Join(UserConfigDir(), "bin") }
func CanonicalExePath() string    { return filepath.Join(CanonicalInstallDir(), CanonicalExeName()) }

// EnsurePrivateDir creates dir (and any missing parents) with owner-only
// permissions (0700). Existing directories outside vibe-rpc's own paths are
// left untouched; dir itself is tightened to 0700 when possible.
//
// It fails when dir is a symlink, not a directory, or owned by another user:
// a folder someone else made (say in /tmp) is not private, whatever its mode.
func EnsurePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if !ownedByMe(fi) {
		return fmt.Errorf("%s belongs to another user", dir)
	}
	_ = os.Chmod(dir, 0o700) //nolint:gosec // G302: dir is a directory and 0700 is owner-only
	return nil
}

// WriteFileAtomic writes data via a sibling temp file + atomic rename.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// A fresh, randomly named temp file (created with O_EXCL) rather than a
	// fixed "<path>.tmp": a predictable name could already be a symlink.
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp, perm)
	}
	if werr != nil {
		_ = os.Remove(tmp)
		return werr
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
