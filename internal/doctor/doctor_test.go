package doctor

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/ecosystem"
	"github.com/chauveaul/vibe-rpc/internal/install"
	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// sandbox points every path doctor reads at a fresh temp home, and fakes
// the daemon, Discord and the ecosystem as absent. It returns the home.
func sandbox(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("VIBE_RPC_CONFIG", filepath.Join(home, "vibe", "config.json"))
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(home, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(home, "data"))
	t.Setenv("VIBE_RPC_PRIVATE_LIST", filepath.Join(home, "private.txt"))
	t.Setenv("CLAUDE_RPC_STATE_DIR", filepath.Join(home, "claude-rpc"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))

	oldGoos, oldAlive, oldDiscord, oldEco, oldInstalled := goos, alivePID, discordSockets, ecosystemEnv, agentInstalled
	t.Cleanup(func() {
		goos, alivePID, discordSockets, ecosystemEnv, agentInstalled = oldGoos, oldAlive, oldDiscord, oldEco, oldInstalled
	})
	// Antigravity and Claude Code "installed", nothing else, whatever this
	// machine really has.
	agentInstalled = func(key string) bool { return key == "antigravity" || key == "claude" }
	goos = "linux" // no Ecosystem section unless a test asks for it
	alivePID = func() int { return 0 }
	discordSockets = func() []string { return nil }
	ecosystemEnv = func() ecosystem.Env { return emptyEcoEnv(home) }
	return home
}

func emptyEcoEnv(home string) ecosystem.Env {
	return ecosystem.Env{
		Home:             home,
		Getenv:           func(string) string { return "" },
		MakiSocket:       filepath.Join(home, "no-maki.sock"),
		NorenSocket:      filepath.Join(home, "no-noren.sock"),
		Timeout:          time.Second,
		ConfigBases:      []string{filepath.Join(home, ".config")},
		Installed:        func(string) bool { return false },
		VibeNotchRunning: func() bool { return false },
		IsBuiltinDisplay: ecosystem.LooksBuiltin,
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func find(t *testing.T, checks []Check, name string) Check {
	t.Helper()
	for _, c := range checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no %q check in %+v", name, checks)
	return Check{}
}

func hasCheck(checks []Check, name string) bool {
	for _, c := range checks {
		if c.Name == name {
			return true
		}
	}
	return false
}

const goodConfig = `{"clientId": "1575595772760559656"}`

func TestHooksMissing(t *testing.T) {
	sandbox(t)
	writeFile(t, paths.ConfigPath(), goodConfig)
	checks := Run()
	if c := find(t, checks, "Antigravity hooks"); c.Status != Fail || !strings.Contains(c.Detail, "not found") {
		t.Errorf("agy hooks = %+v", c)
	}
	if c := find(t, checks, "Claude Code hooks"); c.Status != Warn || !strings.Contains(c.Detail, "not found") {
		t.Errorf("claude hooks = %+v", c)
	}
}

func TestHooksPresent(t *testing.T) {
	sandbox(t)
	writeFile(t, paths.ConfigPath(), goodConfig)
	writeFile(t, paths.AgyHooksPath(), `{"vibe-rpc": {"hooks": []}}`)
	writeFile(t, paths.ClaudeSettingsPath(), `{"hooks": {"Stop": [{"_vibeRpc": true}]}}`)
	checks := Run()
	if c := find(t, checks, "Antigravity hooks"); c.Status != OK {
		t.Errorf("agy hooks = %+v", c)
	}
	if c := find(t, checks, "Claude Code hooks"); c.Status != OK {
		t.Errorf("claude hooks = %+v", c)
	}
}

func TestHooksWithoutVibeRpc(t *testing.T) {
	sandbox(t)
	writeFile(t, paths.ConfigPath(), goodConfig)
	writeFile(t, paths.AgyHooksPath(), `{"other": {}}`)
	writeFile(t, paths.ClaudeSettingsPath(), `{"hooks": {}}`)
	checks := Run()
	if c := find(t, checks, "Antigravity hooks"); c.Status != Fail || !strings.Contains(c.Detail, "missing") {
		t.Errorf("agy hooks = %+v", c)
	}
	if c := find(t, checks, "Claude Code hooks"); c.Status != Warn || !strings.Contains(c.Detail, "without vibe-rpc hooks") {
		t.Errorf("claude hooks = %+v", c)
	}
}

func TestClaudeHooksSkippedWhenClaudeOff(t *testing.T) {
	sandbox(t)
	writeFile(t, paths.ConfigPath(), `{"clientId": "1575595772760559656", "sources": {"claude": false}}`)
	if hasCheck(Run(), "Claude Code hooks") {
		t.Error("Claude Code hooks checked with the Claude source off")
	}
}

func TestHooksSkippedForAgentsNotInstalled(t *testing.T) {
	sandbox(t)
	agentInstalled = func(key string) bool { return key == "claude" }
	writeFile(t, paths.ConfigPath(), goodConfig)
	checks := Run()
	if hasCheck(checks, "Antigravity hooks") {
		t.Error("Antigravity hooks checked without Antigravity installed")
	}
	if !hasCheck(checks, "Claude Code hooks") {
		t.Error("Claude Code hooks not checked")
	}
}

func TestOtherAgentHooks(t *testing.T) {
	sandbox(t)
	agentInstalled = func(key string) bool { return key == "codex" || key == "jcode" }
	writeFile(t, paths.ConfigPath(), `{"clientId": "1575595772760559656", "sources": {"jcode": false}}`)
	checks := Run()
	if c := find(t, checks, "Codex hooks"); c.Status != Warn || !strings.Contains(c.Detail, "not wired") {
		t.Errorf("codex hooks = %+v", c)
	}
	for _, name := range []string{"jcode hooks", "Copilot CLI hooks", "OpenCode plugin", "Antigravity hooks"} {
		if hasCheck(checks, name) {
			t.Errorf("%s checked though the agent is off or not installed", name)
		}
	}
	if _, err := install.InstallCodexHooks("/usr/local/bin/vibe-rpc"); err != nil {
		t.Fatal(err)
	}
	if c := find(t, Run(), "Codex hooks"); c.Status != OK {
		t.Errorf("codex hooks after install = %+v", c)
	}
}

func TestConfigErrors(t *testing.T) {
	sandbox(t)
	writeFile(t, paths.ConfigPath(), `{"clientId": "123"}`)
	if c := find(t, Run(), "Config"); c.Status != Fail || !strings.Contains(c.Detail, "malformed") {
		t.Errorf("malformed client id = %+v", c)
	}
	writeFile(t, paths.ConfigPath(), `{"clientId": `)
	if c := find(t, Run(), "Config"); c.Status != Fail || !strings.Contains(c.Detail, "parse failed") {
		t.Errorf("broken JSON = %+v", c)
	}
	writeFile(t, paths.ConfigPath(), goodConfig)
	if c := find(t, Run(), "Config"); c.Status != OK {
		t.Errorf("good config = %+v", c)
	}
}

func TestDaemonDown(t *testing.T) {
	sandbox(t)
	if c := find(t, Run(), "Daemon"); c.Status != Warn || c.Detail != "not running" {
		t.Errorf("daemon = %+v", c)
	}
}

func TestDaemonUp(t *testing.T) {
	sandbox(t)
	// The real liveness check, pointed at this test process.
	alivePID = daemon.AlivePID
	pid := os.Getpid()
	writeFile(t, paths.PidPath(), strconv.Itoa(pid))
	info, _ := json.Marshal(map[string]any{"pid": pid, "beatAt": time.Now().Add(-3 * time.Second).UnixMilli()})
	writeFile(t, paths.DaemonInfoPath(), string(info))
	c := find(t, Run(), "Daemon")
	if c.Status != OK || !strings.Contains(c.Detail, "pid "+strconv.Itoa(pid)) || !strings.Contains(c.Detail, "heartbeat") {
		t.Errorf("daemon = %+v", c)
	}
}

func TestDiscordConnection(t *testing.T) {
	sandbox(t)
	if c := find(t, Run(), "Discord IPC"); c.Status != Warn {
		t.Errorf("no socket, no log = %+v", c)
	}
	discordSockets = func() []string { return []string{"/fake/discord-ipc-0"} }
	if c := find(t, Run(), "Discord IPC"); c.Status != OK || !strings.Contains(c.Detail, "/fake/discord-ipc-0") {
		t.Errorf("socket only = %+v", c)
	}
	writeFile(t, paths.LogPath(), "12:00 connected to Discord IPC (arRPC bridge)\n")
	if c := find(t, Run(), "Discord IPC"); c.Status != OK || !strings.Contains(c.Detail, "arRPC") {
		t.Errorf("bridge = %+v", c)
	}
	writeFile(t, paths.LogPath(), "12:00 connected to Discord IPC\n12:05 IPC disconnected\n")
	discordSockets = func() []string { return nil }
	if c := find(t, Run(), "Discord IPC"); c.Status != Warn {
		t.Errorf("disconnected, no socket = %+v", c)
	}
}

func TestIPCStateFromLog(t *testing.T) {
	for log, want := range map[string]string{
		"":                            "unknown",
		"a\nconnected to Discord IPC": "connected",
		"connected to Discord IPC\nIPC disconnected": "disconnected",
		"Discord not running":                        "absent",
		"Discord IPC connect failed: x":              "error",
	} {
		if got, _ := IPCStateFromLog(log); got != want {
			t.Errorf("IPCStateFromLog(%q) = %q, want %q", log, got, want)
		}
	}
}

func TestClaudeRPCConflict(t *testing.T) {
	sandbox(t)
	writeFile(t, paths.ClaudeRPCPidPath(), strconv.Itoa(os.Getpid()))
	if c := find(t, Run(), "claude-rpc daemon"); c.Status != Warn {
		t.Errorf("conflict = %+v", c)
	}
}

func TestNoEcosystemOffMacOSOrWithoutTools(t *testing.T) {
	sandbox(t)
	for _, c := range Run() {
		if c.Section == ecoSection {
			t.Fatalf("Ecosystem check off macOS: %+v", c)
		}
	}
	goos = "darwin"
	for _, c := range Run() {
		if c.Section == ecoSection {
			t.Fatalf("Ecosystem check with neither tool installed: %+v", c)
		}
	}
}

// fakeSocket serves one reply per request line, in a short temp dir (macOS
// caps Unix socket paths at 104 bytes).
func fakeSocket(t *testing.T, replies map[string]string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "doc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				line, err := bufio.NewReader(c).ReadString('\n')
				if err != nil {
					return
				}
				if r, ok := replies[strings.TrimSpace(line)]; ok {
					_, _ = c.Write([]byte(r + "\n"))
				}
			}(c)
		}
	}()
	return sock
}

// ecoFixture is a home with a noren config and style sheet, and running
// fake makiwm and noren sockets.
type ecoFixture struct {
	home, config, style string
	env                 ecosystem.Env
}

func newEcoFixture(t *testing.T, barConfig, css string, modules string) *ecoFixture {
	t.Helper()
	home := sandbox(t)
	goos = "darwin"
	f := &ecoFixture{home: home}
	f.config = filepath.Join(home, ".config", "noren", "config.jsonc")
	f.style = filepath.Join(home, ".config", "noren", "style.css")
	writeFile(t, f.config, barConfig)
	writeFile(t, f.style, css)
	state, _ := json.Marshal(map[string]any{"ok": map[string]any{"state": map[string]any{
		"version": "1.0.0", "protocol": 3, "config": f.config, "style": f.style,
		"bars":    []any{map[string]any{"id": "builtin", "display": "Built-in Retina Display", "visible": true}},
		"modules": json.RawMessage(modules),
	}}})
	f.env = emptyEcoEnv(home)
	f.env.MakiSocket = fakeSocket(t, map[string]string{`"Version"`: `{"Ok":{"Version":"0.4.12"}}`})
	f.env.NorenSocket = fakeSocket(t, map[string]string{`"state"`: string(state)})
	f.env.VibeNotchRunning = func() bool { return true }
	maki := f.env.MakiSocket
	f.env.UnixSockets = func() ([]byte, error) {
		return []byte("p1\ncmakiwm\nf5\nd0xaa\nn" + maki + "\np2\ncVibeNotch\nf3\nd0xbb\nn->0xaa\n"), nil
	}
	ecosystemEnv = func() ecosystem.Env { return f.env }
	return f
}

func ecoChecks(t *testing.T) []Check {
	t.Helper()
	var out []Check
	for _, c := range Run() {
		if c.Section == ecoSection {
			out = append(out, c)
		}
	}
	return out
}

const goodBar = `// two bars sharing nothing
[
  {"name": "builtin", "output": "Built-in Retina Display", "spacing": 8, "notch-margin": 80,
   "modules-right": ["custom/vibe-rpc", "clock"],
   "custom/vibe-rpc": {"exec": "vibe-rpc statusline --format waybar --watch", "return-type": "json"}},
  {"name": "external", "output": ["!Built-in Retina Display", "*"]},
]`

const goodCSS = `@define-color fg #cdd6f4;
@define-color accent #89b4fa;
window#waybar { color: @fg; }`

const loadedModule = `[{"name": "custom/vibe-rpc", "bars": ["builtin"], "visible": true, "text": ""}]`

func TestEcosystemAllGood(t *testing.T) {
	newEcoFixture(t, goodBar, goodCSS, loadedModule)
	checks := ecoChecks(t)
	for _, name := range []string{"makiwm", "VibeNotch ↔ makiwm", "noren", "noren config", "noren notch-margin", "noren module", "Notch theme"} {
		if c := find(t, checks, name); c.Status != OK {
			t.Errorf("%s = %+v", name, c)
		}
	}
	if c := find(t, checks, "makiwm"); !strings.Contains(c.Detail, "v0.4.12") {
		t.Errorf("makiwm version missing: %+v", c)
	}
	if c := find(t, checks, "Notch theme"); !strings.Contains(c.Detail, "foreground @fg") {
		t.Errorf("theme = %+v", c)
	}
	if fixes := ecosystemFixes(ecosystemEnv()); len(fixes) != 0 {
		t.Errorf("nothing to fix, got %v", fixes)
	}
}

func TestEcosystemProblems(t *testing.T) {
	bar := `{"spacing": 8, "notch-margin": 60,
	  "modules-right": ["custom/vibe-rpc"],
	  "custom/vibe-rpc": {"exec": "vibe-rpc statusline --format waybar", "interval": 5}}`
	css := `@define-color fg mix(#fff, #000, 0.5);
@define-color red @nope;`
	f := newEcoFixture(t, bar, css, `[]`)
	f.env.UnixSockets = func() ([]byte, error) { return []byte("p2\ncVibeNotch\nf3\nd0xbb\nn->0xcc\n"), nil }
	checks := ecoChecks(t)

	if c := find(t, checks, "VibeNotch ↔ makiwm"); c.Status != Warn {
		t.Errorf("stream = %+v", c)
	}
	c := find(t, checks, "noren notch-margin")
	if c.Status != Warn || !strings.Contains(c.Detail, "52 pt") || !strings.Contains(c.Fix, "68") {
		t.Errorf("margin 60 with spacing 8 should narrow ears to 52: %+v", c)
	}
	c = find(t, checks, "noren module")
	if c.Status != Warn || !strings.Contains(c.Detail, "--watch") || !strings.Contains(c.Detail, "raw JSON") {
		t.Errorf("module = %+v", c)
	}
	c = find(t, checks, "Notch theme")
	if c.Status != Warn || !strings.Contains(c.Detail, "mix()") || !strings.Contains(c.Detail, "@nope") || c.Fix == "" {
		t.Errorf("theme = %+v", c)
	}

	fixes := ecosystemFixes(ecosystemEnv())
	if len(fixes) != 1 || !strings.Contains(fixes[0], "statusline --format waybar --watch") || !strings.Contains(fixes[0], f.config) {
		t.Errorf("fix should print the README snippet: %v", fixes)
	}
	// --fix only prints: the config is untouched.
	if b, _ := os.ReadFile(f.config); string(b) != bar {
		t.Error("doctor --fix edited the noren config")
	}
}

func TestEcosystemNotchMarginTooSmallAndModuleMissing(t *testing.T) {
	newEcoFixture(t, `{"spacing": 10, "notch-margin": 40, "modules-right": ["clock"]}`, goodCSS, `[]`)
	checks := ecoChecks(t)
	if c := find(t, checks, "noren notch-margin"); c.Status != Warn || !strings.Contains(c.Detail, "overlap") {
		t.Errorf("margin = %+v", c)
	}
	if c := find(t, checks, "noren module"); c.Status != Info || !strings.Contains(c.Fix, "--fix") {
		t.Errorf("module = %+v", c)
	}
}

func TestEcosystemNorenNotRunning(t *testing.T) {
	f := newEcoFixture(t, `{"modules-right": [] /* defaults */}`, goodCSS, `[]`)
	f.env.NorenSocket = filepath.Join(f.home, "gone.sock")
	f.env.Installed = func(name string) bool { return name == "noren" }
	checks := ecoChecks(t)
	if c := find(t, checks, "noren"); c.Status != Info || !strings.Contains(c.Detail, "not running") {
		t.Errorf("noren = %+v", c)
	}
	// Its files are still read: the default notch-margin (80) fits.
	if c := find(t, checks, "noren config"); c.Status != OK || !strings.Contains(c.Detail, f.config) {
		t.Errorf("config = %+v", c)
	}
	if c := find(t, checks, "noren notch-margin"); c.Status != OK || !strings.Contains(c.Detail, "default") {
		t.Errorf("margin = %+v", c)
	}
	if c := find(t, checks, "Notch theme"); c.Status != OK || !strings.Contains(c.Detail, f.style) {
		t.Errorf("theme = %+v", c)
	}
}

func TestEcosystemBrokenConfig(t *testing.T) {
	newEcoFixture(t, "{\n  \"spacing\": 8\n  \"notch-margin\": 80\n}", goodCSS, `[]`)
	checks := ecoChecks(t)
	c := find(t, checks, "noren config")
	if c.Status != Fail || !strings.Contains(c.Detail, "config.jsonc:3:") {
		t.Errorf("config = %+v", c)
	}
	if hasCheck(checks, "noren notch-margin") {
		t.Error("margin checked on a config that doesn't load")
	}
}

func TestEcosystemMonoTheme(t *testing.T) {
	newEcoFixture(t, goodBar, "", loadedModule)
	writeFile(t, paths.ConfigPath(), `{"clientId": "1575595772760559656", "notch": {"theme": "mono"}}`)
	if c := find(t, ecoChecks(t), "Notch theme"); c.Status != Info || !strings.Contains(c.Detail, "mono") {
		t.Errorf("theme = %+v", c)
	}
}

func TestEcosystemMakiwmOnly(t *testing.T) {
	f := newEcoFixture(t, goodBar, goodCSS, loadedModule)
	f.env.NorenSocket = filepath.Join(f.home, "gone.sock")
	f.env.VibeNotchRunning = func() bool { return false }
	checks := ecoChecks(t)
	if hasCheck(checks, "noren") || hasCheck(checks, "Notch theme") {
		t.Errorf("noren checks without noren: %+v", checks)
	}
	if c := find(t, checks, "VibeNotch ↔ makiwm"); c.Status != Info {
		t.Errorf("stream with VibeNotch off = %+v", c)
	}
}

func TestEcosystemStaleSockets(t *testing.T) {
	f := newEcoFixture(t, goodBar, goodCSS, loadedModule)
	silent := fakeSocket(t, nil) // accepts but never answers
	f.env.MakiSocket, f.env.NorenSocket = silent, silent
	f.env.Timeout = 100 * time.Millisecond
	checks := ecoChecks(t)
	if c := find(t, checks, "makiwm"); c.Status != Warn {
		t.Errorf("makiwm = %+v", c)
	}
	if c := find(t, checks, "noren"); c.Status != Warn {
		t.Errorf("noren = %+v", c)
	}
}
