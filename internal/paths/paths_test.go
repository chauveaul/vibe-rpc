package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// isolate points every home/env lookup at a fresh temp dir.
func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("APPDATA", "")
	for _, k := range []string{
		"VIBE_RPC_CONFIG", "VIBE_RPC_STATE_DIR", "VIBE_RPC_DATA_DIR", "VIBE_RPC_PRIVATE_LIST",
		"VIBE_RPC_CLAUDE_CONFIG", "CLAUDE_CONFIG_DIR", "CLAUDE_RPC_STATE_DIR",
		"JCODE_HOME", "VIBE_RPC_JCODE_AGY_CACHE",
	} {
		t.Setenv(k, "")
	}
	return home
}

func TestEnvOverrides(t *testing.T) {
	isolate(t)
	t.Setenv("VIBE_RPC_CONFIG", "/x/config.json")
	t.Setenv("VIBE_RPC_STATE_DIR", "/x/state")
	t.Setenv("VIBE_RPC_DATA_DIR", "/x/data")
	t.Setenv("VIBE_RPC_PRIVATE_LIST", "/x/private.json")
	t.Setenv("CLAUDE_RPC_STATE_DIR", "/x/claude-rpc")
	t.Setenv("JCODE_HOME", "/x/jcode")

	tests := []struct {
		name string
		got  string
		want string
	}{
		{"ConfigPath", ConfigPath(), "/x/config.json"},
		{"StateDir", StateDir(), "/x/state"},
		{"StatePath", StatePath(), filepath.Join("/x/state", "state.json")},
		{"PidPath", PidPath(), filepath.Join("/x/state", "daemon.pid")},
		{"LogPath", LogPath(), filepath.Join("/x/state", "daemon.log")},
		{"DaemonInfoPath", DaemonInfoPath(), filepath.Join("/x/state", "daemon.json")},
		{"PausePath", PausePath(), filepath.Join("/x/state", "pause.json")},
		{"SpawnMarker", SpawnMarker(), filepath.Join("/x/state", "daemon-spawn.ts")},
		{"DataDir", DataDir(), "/x/data"},
		{"AggregatePath", AggregatePath(), filepath.Join("/x/data", "aggregate.json")},
		{"ScanCachePath", ScanCachePath(), filepath.Join("/x/data", "scan-cache.json")},
		{"EventsLogPath", EventsLogPath(), filepath.Join("/x/data", "events.jsonl")},
		{"SessionCwdsPath", SessionCwdsPath(), filepath.Join("/x/data", "session-cwds.json")},
		{"VersionStampPath", VersionStampPath(), filepath.Join("/x/data", "version")},
		{"StoppedPath", StoppedPath(), filepath.Join("/x/data", "stopped")},
		{"PrivateListPath", PrivateListPath(), "/x/private.json"},
		{"ClaudeRPCStateDir", ClaudeRPCStateDir(), "/x/claude-rpc"},
		{"ClaudeRPCPidPath", ClaudeRPCPidPath(), filepath.Join("/x/claude-rpc", "daemon.pid")},
		{"JcodeHome", JcodeHome(), "/x/jcode"},
		{"JcodeAnthropicUsageCachePath", JcodeAnthropicUsageCachePath(), filepath.Join("/x/jcode", "anthropic_usage_cache.json")},
		{"JcodeAntigravityModelsCachePath", JcodeAntigravityModelsCachePath(), filepath.Join("/x/jcode", "antigravity_models_cache.json")},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestDefaults(t *testing.T) {
	home := isolate(t)

	wantStateDir := filepath.Join(os.TempDir(), "vibe-rpc")
	if sharedDir(os.TempDir()) {
		wantStateDir = filepath.Join(os.TempDir(), fmt.Sprintf("vibe-rpc-%d", os.Getuid()))
	}

	tests := []struct {
		name string
		got  string
		want string
	}{
		{"HomeDir", HomeDir(), home},
		{"StateDir", StateDir(), wantStateDir},
		{"DataDir", DataDir(), filepath.Join(home, ".vibe-rpc")},
		{"PrivateListPath", PrivateListPath(), filepath.Join(home, ".vibe-rpc", "private-list.json")},
		{"GeminiHome", GeminiHome(), filepath.Join(home, ".gemini")},
		{"AgyHooksPath", AgyHooksPath(), filepath.Join(home, ".gemini", "config", "hooks.json")},
		{"AgyMcpConfigPath", AgyMcpConfigPath(), filepath.Join(home, ".gemini", "config", "mcp_config.json")},
		{"AgyCLISettingsPath", AgyCLISettingsPath(), filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")},
		{"ClaudeProjectsDir", ClaudeProjectsDir(), filepath.Join(home, ".claude", "projects")},
		{"ClaudeSettingsPath", ClaudeSettingsPath(), filepath.Join(home, ".claude", "settings.json")},
		{"ClaudeConfigPath", ClaudeConfigPath(), filepath.Join(home, ".claude.json")},
		{"ClaudeRPCStateDir", ClaudeRPCStateDir(), filepath.Join(os.TempDir(), "claude-rpc")},
		{"JcodeHome", JcodeHome(), filepath.Join(home, ".jcode")},
		{"ConfigPath", ConfigPath(), filepath.Join(UserConfigDir(), "config.json")},
		{"CanonicalExePath", CanonicalExePath(), filepath.Join(UserConfigDir(), "bin", CanonicalExeName())},
		{"JcodeAntigravityModelsCachePath", JcodeAntigravityModelsCachePath(), filepath.Join(userConfigDirFor("jcode"), "antigravity_models_cache.json")},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}

	brain := AgyBrainDirs()
	if len(brain) != 3 {
		t.Fatalf("AgyBrainDirs = %v", brain)
	}
	for _, d := range brain {
		if filepath.Dir(filepath.Dir(d)) != filepath.Join(home, ".gemini") || filepath.Base(d) != "brain" {
			t.Errorf("unexpected brain dir %q", d)
		}
	}
}

func TestUserConfigDirPerOS(t *testing.T) {
	home := isolate(t)
	var want string
	switch runtime.GOOS {
	case "darwin":
		want = filepath.Join(home, "Library", "Application Support", "vibe-rpc")
	case "windows":
		appdata := filepath.Join(home, "AppData-env")
		t.Setenv("APPDATA", appdata)
		want = filepath.Join(appdata, "vibe-rpc")
	default:
		xdg := filepath.Join(home, "xdg")
		t.Setenv("XDG_CONFIG_HOME", xdg)
		want = filepath.Join(xdg, "vibe-rpc")
	}
	if got := UserConfigDir(); got != want {
		t.Fatalf("UserConfigDir = %q, want %q", got, want)
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Setenv("XDG_CONFIG_HOME", "")
		if got, want := userConfigDirFor("x"), filepath.Join(home, ".config", "x"); got != want {
			t.Fatalf("userConfigDirFor without XDG = %q, want %q", got, want)
		}
	}
}

func TestClaudeConfigPathPrecedence(t *testing.T) {
	home := isolate(t)
	if got, want := ClaudeConfigPath(), filepath.Join(home, ".claude.json"); got != want {
		t.Fatalf("default = %q, want %q", got, want)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "/cfgdir")
	if got, want := ClaudeConfigPath(), filepath.Join("/cfgdir", ".claude.json"); got != want {
		t.Fatalf("CLAUDE_CONFIG_DIR = %q, want %q", got, want)
	}
	t.Setenv("VIBE_RPC_CLAUDE_CONFIG", "/explicit.json")
	if got := ClaudeConfigPath(); got != "/explicit.json" {
		t.Fatalf("VIBE_RPC_CLAUDE_CONFIG = %q", got)
	}
}

func TestJcodeAgyCachePrecedence(t *testing.T) {
	isolate(t)
	t.Setenv("JCODE_HOME", "/jh")
	t.Setenv("VIBE_RPC_JCODE_AGY_CACHE", "/explicit-cache.json")
	if got := JcodeAntigravityModelsCachePath(); got != "/explicit-cache.json" {
		t.Fatalf("got %q", got)
	}
}

func TestDataDirMigratesLegacyDir(t *testing.T) {
	home := isolate(t)
	legacy := filepath.Join(home, ".agy-rpc")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "aggregate.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := DataDir()
	if _, err := os.Stat(filepath.Join(dir, "aggregate.json")); err != nil {
		t.Fatalf("legacy data not migrated: %v", err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy dir still present: %v", err)
	}
}

func TestDataDirKeepsExistingNewDir(t *testing.T) {
	home := isolate(t)
	legacy := filepath.Join(home, ".agy-rpc")
	current := filepath.Join(home, ".vibe-rpc")
	for _, d := range []string{legacy, current} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(legacy, "old"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	DataDir()
	if _, err := os.Stat(filepath.Join(legacy, "old")); err != nil {
		t.Fatalf("legacy dir touched although new dir exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(current, "old")); !os.IsNotExist(err) {
		t.Fatal("legacy contents merged into existing dir")
	}
}

func TestEnsurePrivateDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	if err := EnsurePrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		t.Fatalf("dir not created: %v", err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
		t.Fatalf("perm = %v, want 0700", fi.Mode().Perm())
	}
	// Tightens an existing directory.
	loose := t.TempDir()
	if err := os.Chmod(loose, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsurePrivateDir(loose); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(loose); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
		t.Fatalf("existing dir perm = %v, want 0700", fi.Mode().Perm())
	}
}

func TestWriteFileAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "dir", "file.json")
	if err := WriteFileAtomic(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte("two"), 0o640); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "two" {
		t.Fatalf("content = %q, %v", b, err)
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Fatalf("perm = %v, want 0640", fi.Mode().Perm())
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("temp file left behind")
	}
}

func TestWriteFileAtomicFailsWhenParentIsFile(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parent, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(filepath.Join(parent, "child"), []byte("x"), 0o600); err == nil {
		t.Fatal("expected error writing below a regular file")
	}
}

func TestDefaultStateDirPrivateTemp(t *testing.T) {
	base := t.TempDir()
	if err := os.Chmod(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, want := defaultStateDir(base), filepath.Join(base, "vibe-rpc"); got != want {
		t.Errorf("private temp: %q, want %q", got, want)
	}
}

func TestDefaultStateDirSharedTemp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no shared temp dir on Windows")
	}
	base := t.TempDir()
	if err := os.Chmod(base, 0o1777); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, fmt.Sprintf("vibe-rpc-%d", os.Getuid()))
	if got := defaultStateDir(base); got != want {
		t.Fatalf("shared temp: %q, want %q", got, want)
	}
	if fi, err := os.Stat(want); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("state dir not created private: %v %v", fi, err)
	}

	// Someone planted that name as a symlink: state moves under home.
	base2 := t.TempDir()
	if err := os.Chmod(base2, 0o1777); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	planted := filepath.Join(base2, fmt.Sprintf("vibe-rpc-%d", os.Getuid()))
	if err := os.Symlink(t.TempDir(), planted); err != nil {
		t.Fatal(err)
	}
	if got, want := defaultStateDir(base2), filepath.Join(home, ".cache", "vibe-rpc", "state"); got != want {
		t.Errorf("planted symlink: %q, want %q", got, want)
	}
}

func TestWriteFileAtomicIgnoresPlantedTemp(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "state.json")
	if err := os.Symlink(victim, path+".tmp"); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if err := WriteFileAtomic(path, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "keep" {
		t.Errorf("write followed the planted symlink: victim = %q", b)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Errorf("state.json = %q", b)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 3 { // victim, the planted link, state.json
		t.Errorf("leftover temp files: %v", entries)
	}
}
