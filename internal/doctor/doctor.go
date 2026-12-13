package doctor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/detect"
	"github.com/chauveaul/vibe-rpc/internal/discord"
	"github.com/chauveaul/vibe-rpc/internal/ecosystem"
	"github.com/chauveaul/vibe-rpc/internal/install"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/privacy"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
)

type Status string

const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fail Status = "fail"
	Info Status = "info"
)

type Check struct {
	Name   string `json:"name"`
	Status Status `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
	// Section groups related checks ("Ecosystem"); empty for the core ones.
	Section string `json:"section,omitempty"`
}

func IPCStateFromLog(logText string) (state, detail string) {
	lines := strings.Split(strings.TrimSpace(logText), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if strings.Contains(line, "connected to Discord IPC") {
			return "connected", line
		}
		if strings.Contains(line, "IPC disconnected") {
			return "disconnected", line
		}
		if strings.Contains(line, "Discord not running") {
			return "absent", line
		}
		if strings.Contains(line, "Discord IPC connect failed") {
			return "error", line
		}
	}
	return "unknown", ""
}

func BridgeFromLog(logText string) bool {
	lines := strings.Split(strings.TrimSpace(logText), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], "connected to Discord IPC") {
			return strings.Contains(lines[i], "arRPC bridge")
		}
	}
	return false
}

var pidRe = regexp.MustCompile(`^\d+$`)

func checkClaudeRPCConflict() *Check {
	b, err := os.ReadFile(paths.ClaudeRPCPidPath())
	if err != nil {
		return nil
	}
	s := strings.TrimSpace(string(b))
	if !pidRe.MatchString(s) {
		return nil
	}
	pid, _ := strconv.Atoi(s)
	if daemon.IsAlive(pid) {
		return &Check{
			Name:   "claude-rpc daemon",
			Status: Warn,
			Detail: fmt.Sprintf("claude-rpc daemon is also running (pid %d) — both daemons will compete for Discord Rich Presence", pid),
			Fix:    "Stop claude-rpc (`claude-rpc stop`) so vibe-rpc manages combined Antigravity + Claude Code presence cleanly",
		}
	}
	return nil
}

// What Run and Fix look at beyond the files internal/paths points to, so
// tests can fake a running daemon, a Discord socket, another OS, or makiwm
// and noren without touching the real ones.
var (
	goos           = runtime.GOOS
	alivePID       = daemon.AlivePID
	discordSockets = discord.CandidatePaths
	ecosystemEnv   = ecosystem.DefaultEnv
	agentInstalled = func(key string) bool {
		for _, a := range detect.All() {
			if a.Key == key {
				return a.Installed
			}
		}
		return false
	}
)

// usesAgent says whether doctor should look at an agent's hooks: the config
// tracks it and it's installed here. Someone who only runs Claude Code
// shouldn't be told their Antigravity hooks are missing, nor get them
// installed by --fix.
func usesAgent(cfg config.Config, key string) bool {
	return cfg.Sources.Tracks(key) && agentInstalled(key)
}

// otherHooks are the agents whose hooks are a single yes/no check: wired or
// not. Antigravity and Claude Code have richer checks of their own.
var otherHooks = []struct {
	key, name string
	installed func() bool
	install   func() (bool, error)
	where     func() string
}{
	{"opencode", "OpenCode plugin", install.OpenCodePluginInstalled, func() (bool, error) { return install.InstallOpenCodePlugin("") }, install.OpenCodePluginPath},
	{"codex", "Codex hooks", install.CodexHooksInstalled, func() (bool, error) { return install.InstallCodexHooks("") }, install.CodexHooksPath},
	{"copilot", "Copilot CLI hooks", install.CopilotHooksInstalled, func() (bool, error) { return install.InstallCopilotHooks("") }, install.CopilotHooksPath},
	{"jcode", "jcode hooks", install.JcodeHooksInstalled, func() (bool, error) { return install.InstallJcodeHooks("") }, install.JcodeConfigPath},
}

func otherHookChecks(cfg config.Config) []Check {
	var out []Check
	for _, h := range otherHooks {
		if !usesAgent(cfg, h.key) {
			continue
		}
		if h.installed() {
			out = append(out, Check{Name: h.name, Status: OK, Detail: "wired in " + h.where()})
			continue
		}
		out = append(out, Check{
			Name:   h.name,
			Status: Warn,
			Detail: "not wired in " + h.where() + " (no live status from " + config.AgentName(h.key) + ")",
			Fix:    "Run `vibe-rpc setup` or `vibe-rpc doctor --fix`",
		})
	}
	return out
}

func Run() []Check {
	var checks []Check
	checks = append(checks, binaryCheck())

	var loadErr string
	cfg := config.LoadFrom(paths.ConfigPath(), func(msg string) { loadErr = msg })
	checks = append(checks, configCheck(cfg, loadErr))
	if usesAgent(cfg, "antigravity") {
		checks = append(checks, agyHooksCheck())
	}
	if usesAgent(cfg, "claude") {
		checks = append(checks, claudeHooksCheck())
	}
	checks = append(checks, otherHookChecks(cfg)...)
	checks = append(checks, daemonCheck(), discordCheck())
	if c := checkClaudeRPCConflict(); c != nil {
		checks = append(checks, *c)
	}
	checks = append(checks, transcriptsCheck(), aggregateCheck())

	// Current directory privacy
	if cwd, err := os.Getwd(); err == nil {
		res := privacy.Resolve(cwd, cfg)
		checks = append(checks, Check{
			Name:   "CWD privacy",
			Status: Info,
			Detail: fmt.Sprintf("%s -> %s (%s)", filepath.Base(cwd), res.Visibility, res.Reason),
		})
	}

	if goos == "darwin" {
		checks = append(checks, ecosystemChecks(ecosystemEnv(), cfg)...)
	}
	return checks
}

func binaryCheck() Check {
	exe, _ := os.Executable()
	return Check{
		Name:   "Binary",
		Status: OK,
		Detail: fmt.Sprintf("vibe-rpc v%s (%s, %s/%s) at %s", paths.Version, runtime.Version(), goos, runtime.GOARCH, exe),
	}
}

// configCheck reports the Discord client ID, and a config.json that doesn't
// parse: vibe-rpc then quietly runs on defaults, which is easy to miss.
func configCheck(cfg config.Config, loadErr string) Check {
	if loadErr != "" {
		return Check{
			Name:   "Config",
			Status: Fail,
			Detail: loadErr,
			Fix:    "Fix the JSON in " + paths.ConfigPath() + " or run `vibe-rpc settings`",
		}
	}
	if cidClass := config.ClassifyClientID(cfg.ClientID); cidClass != "ok" {
		return Check{
			Name:   "Config",
			Status: Fail,
			Detail: fmt.Sprintf("clientId is %s in %s", cidClass, paths.ConfigPath()),
			Fix:    "Run `vibe-rpc settings` or edit config.json to set a valid 17–21 digit Discord Application ID",
		}
	}
	return Check{
		Name:   "Config",
		Status: OK,
		Detail: fmt.Sprintf("%s (clientId=%s, appName=%q, sources=agy:%v,claude:%v)",
			paths.ConfigPath(), cfg.ClientID, cfg.AppName, cfg.Sources.WantAntigravity(), cfg.Sources.WantClaude()),
	}
}

func agyHooksCheck() Check {
	b, err := os.ReadFile(paths.AgyHooksPath())
	if err != nil {
		return Check{
			Name:   "Antigravity hooks",
			Status: Fail,
			Detail: fmt.Sprintf("%s not found", paths.AgyHooksPath()),
			Fix:    "Run `vibe-rpc setup` or `vibe-rpc doctor --fix`",
		}
	}
	var m map[string]any
	if json.Unmarshal(b, &m) == nil && m[install.AgyHookGroupKey] != nil {
		return Check{
			Name:   "Antigravity hooks",
			Status: OK,
			Detail: fmt.Sprintf("wired in %s", paths.AgyHooksPath()),
		}
	}
	return Check{
		Name:   "Antigravity hooks",
		Status: Fail,
		Detail: fmt.Sprintf("%s exists but missing %q group", paths.AgyHooksPath(), install.AgyHookGroupKey),
		Fix:    "Run `vibe-rpc setup` or `vibe-rpc doctor --fix`",
	}
}

func claudeHooksCheck() Check {
	b, err := os.ReadFile(paths.ClaudeSettingsPath())
	switch {
	case err != nil:
		return Check{
			Name:   "Claude Code hooks",
			Status: Warn,
			Detail: fmt.Sprintf("%s not found (passive transcript & claude-rpc state tracking still active)", paths.ClaudeSettingsPath()),
			Fix:    "Run `vibe-rpc setup` to wire live Claude Code hooks",
		}
	case strings.Contains(string(b), `"_vibeRpc"`) || strings.Contains(string(b), "vibe-rpc hook"):
		return Check{
			Name:   "Claude Code hooks",
			Status: OK,
			Detail: fmt.Sprintf("wired in %s", paths.ClaudeSettingsPath()),
		}
	default:
		return Check{
			Name:   "Claude Code hooks",
			Status: Warn,
			Detail: fmt.Sprintf("%s exists without vibe-rpc hooks", paths.ClaudeSettingsPath()),
			Fix:    "Run `vibe-rpc setup` or `vibe-rpc doctor --fix`",
		}
	}
}

// daemonCheck reports whether the daemon runs and how fresh its heartbeat is.
func daemonCheck() Check {
	pid := alivePID()
	if pid <= 0 {
		return Check{
			Name:   "Daemon",
			Status: Warn,
			Detail: "not running",
			Fix:    "Run `vibe-rpc start` or `vibe-rpc doctor --fix`",
		}
	}
	extra := ""
	if info := daemon.ReadInfo(""); info != nil && info.BeatAt > 0 {
		age := time.Since(time.UnixMilli(info.BeatAt)).Round(time.Second)
		extra = fmt.Sprintf(", heartbeat %s ago", age)
	}
	return Check{
		Name:   "Daemon",
		Status: OK,
		Detail: fmt.Sprintf("running (pid %d%s)", pid, extra),
	}
}

// discordCheck reads the daemon log's last connection line, and falls back
// to whether a Discord IPC socket exists.
func discordCheck() Check {
	logBytes, _ := os.ReadFile(paths.LogPath())
	ipcState, _ := IPCStateFromLog(string(logBytes))
	bridge := BridgeFromLog(string(logBytes))
	sockFound := ""
	if socks := discordSockets(); len(socks) > 0 {
		sockFound = socks[0]
	}
	switch {
	case ipcState == "connected":
		via := "desktop client"
		if bridge {
			via = "arRPC / Vesktop bridge"
		}
		return Check{
			Name:   "Discord IPC",
			Status: OK,
			Detail: fmt.Sprintf("connected (%s)", via),
		}
	case sockFound != "":
		return Check{
			Name:   "Discord IPC",
			Status: OK,
			Detail: fmt.Sprintf("socket present at %s (log state: %s)", sockFound, ipcState),
		}
	default:
		return Check{
			Name:   "Discord IPC",
			Status: Warn,
			Detail: "no Discord IPC socket found (is Discord open?)",
		}
	}
}

func transcriptsCheck() Check {
	agyDirs := scanner.DiscoverBrainDirs()
	ccDirs := scanner.DiscoverClaudeProjectDirs()
	if len(agyDirs) == 0 && len(ccDirs) == 0 {
		return Check{
			Name:   "Transcripts",
			Status: Warn,
			Detail: "no Antigravity brain or Claude Code project directories found yet",
		}
	}
	return Check{
		Name:   "Transcripts",
		Status: OK,
		Detail: fmt.Sprintf("%d Antigravity dir(s), %d Claude Code dir(s)", len(agyDirs), len(ccDirs)),
	}
}

func aggregateCheck() Check {
	agg := scanner.ReadAggregate()
	if agg == nil {
		return Check{
			Name:   "Aggregate cache",
			Status: Warn,
			Detail: "not built yet",
			Fix:    "Run `vibe-rpc scan`",
		}
	}
	return Check{
		Name:   "Aggregate cache",
		Status: OK,
		Detail: fmt.Sprintf("%d sessions (%d agy, %d claude) in %s",
			agg.Sessions,
			agg.BySource["antigravity"].Sessions,
			agg.BySource["claude"].Sessions,
			paths.AggregatePath()),
	}
}

// Fix repairs hooks, config seed, aggregate cache, and daemon liveness.
func Fix() []string {
	var actions []string
	if created, err := install.SeedConfig(""); err == nil && created {
		actions = append(actions, "seeded "+paths.ConfigPath())
	}
	cfg := config.Load()
	if usesAgent(cfg, "antigravity") {
		if changed, err := install.InstallAntigravityHooks("", ""); err == nil && changed {
			actions = append(actions, "wired Antigravity hooks in "+paths.AgyHooksPath())
		}
	}
	if usesAgent(cfg, "claude") {
		if changed, err := install.InstallClaudeHooks("", ""); err == nil && changed {
			actions = append(actions, "wired Claude Code hooks in "+paths.ClaudeSettingsPath())
		}
	}
	for _, h := range otherHooks {
		if !usesAgent(cfg, h.key) || h.installed() {
			continue
		}
		if changed, err := h.install(); err == nil && changed {
			actions = append(actions, "wired "+h.name+" in "+h.where())
		}
	}
	if scanner.ReadAggregate() == nil {
		res := scanner.Scan(scanner.ScanOptions{})
		actions = append(actions, fmt.Sprintf("scanned %d transcripts", res.Total))
	}
	if goos == "darwin" {
		actions = append(actions, ecosystemFixes(ecosystemEnv())...)
	}
	if alivePID() == 0 {
		daemon.ClearStopped()
		if pid, err := daemon.SpawnDetached(); err == nil {
			actions = append(actions, fmt.Sprintf("started daemon (pid %d)", pid))
		}
	}
	return actions
}
