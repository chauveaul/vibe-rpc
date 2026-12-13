package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/card"
	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/detect"
	"github.com/chauveaul/vibe-rpc/internal/doctor"
	"github.com/chauveaul/vibe-rpc/internal/format"
	"github.com/chauveaul/vibe-rpc/internal/hook"
	"github.com/chauveaul/vibe-rpc/internal/install"
	"github.com/chauveaul/vibe-rpc/internal/limits"
	"github.com/chauveaul/vibe-rpc/internal/mcp"
	"github.com/chauveaul/vibe-rpc/internal/notch"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/pause"
	"github.com/chauveaul/vibe-rpc/internal/presence"
	"github.com/chauveaul/vibe-rpc/internal/pricing"
	"github.com/chauveaul/vibe-rpc/internal/privacy"
	"github.com/chauveaul/vibe-rpc/internal/proc"
	"github.com/chauveaul/vibe-rpc/internal/readmesync"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
	"github.com/chauveaul/vibe-rpc/internal/server"
	"github.com/chauveaul/vibe-rpc/internal/state"
	"github.com/chauveaul/vibe-rpc/internal/stats"
	"github.com/chauveaul/vibe-rpc/internal/tui"
	"github.com/chauveaul/vibe-rpc/internal/update"
)

// openBrowser opens u shortly after the server starts listening.
func openBrowser(u string) {
	go func() {
		time.Sleep(250 * time.Millisecond)
		openBrowserNow(u)
	}()
}

// openBrowserNow opens u and waits for the opener, for callers that exit
// right after (a background openBrowser would die with the process).
func openBrowserNow(u string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	_ = cmd.Run()
}

func loadAggOrScan() *scanner.Aggregate {
	if agg := scanner.ReadAggregate(); agg != nil {
		return agg
	}
	return scanner.Scan(scanner.ScanOptions{}).Aggregate
}

func resolveLiveState() (config.Config, *scanner.Aggregate, state.SessionState) {
	cfg := config.Load()
	agg := loadAggOrScan()
	if agg == nil {
		agg = &scanner.Aggregate{}
	}
	sessions := state.ListSessions(presence.DiscordListOptions(cfg))
	idleMs := int64(cfg.IdleThresholdSec) * 1000
	if idleMs <= 0 {
		idleMs = 60_000
	}
	now := time.Now().UnixMilli()
	picked := presence.PickActiveSession(sessions, "", now, idleMs)
	var st state.SessionState
	if picked.State != nil {
		st = *picked.State
	} else {
		st = state.Read("")
	}
	var agyProc, claudeProc *bool
	if cfg.IsProcessDetection() {
		ag := proc.Detect(cfg.Sources.WantAntigravity(), cfg.Sources.WantClaude())
		agyProc, claudeProc = ag.Antigravity, ag.Claude
		st.AgentProcessAlive = ag.Any
	}
	presence.ApplyActiveOverlay(&st, sessions, nil, agyProc, claudeProc, cfg, now)
	st = format.ApplyIdle(st, cfg)
	st = format.ApplyShipped(st, cfg)
	st = format.ApplyTrigger(st, cfg)
	if presence.IsDualWorking(st) {
		st.Status = "dual"
	}
	return cfg, agg, st
}

func main() {
	hook.EnsureDaemonFn = daemon.EnsureRunning
	daemon.MobileHandlerFn = server.NewMobileHandler

	root := &cobra.Command{
		Use:     "vibe-rpc",
		Short:   "Discord Rich Presence and local coding stats for AI coding agents",
		Version: paths.Version,
		// Print just the error, not the whole usage block, when a command fails.
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return tui.Run()
		},
	}

	// setup / install
	var noAutostart, noClaude, noOpenCode, noCodex, noCopilot, noJcode bool
	var agentsFlag string
	setupCmd := &cobra.Command{
		Use:     "setup",
		Aliases: []string{"install"},
		Short:   "Pick agents, wire their hooks, start the daemon",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("Setting up vibe-rpc…")
			if created, err := install.SeedConfig(""); err != nil {
				return err
			} else if created {
				fmt.Printf("  ✓ seeded %s\n", paths.ConfigPath())
			} else {
				fmt.Printf("  · config already exists at %s\n", paths.ConfigPath())
			}

			tracked, err := chooseAgents(agentsFlag, os.Stdin, os.Stdout)
			if err != nil {
				return err
			}
			if err := saveTrackedAgents(tracked); err != nil {
				return err
			}

			if tracked["antigravity"] {
				if changed, err := install.InstallAntigravityHooks("", ""); err != nil {
					return err
				} else if changed {
					fmt.Printf("  ✓ wired Antigravity hooks in %s\n", paths.AgyHooksPath())
				} else {
					fmt.Printf("  · Antigravity hooks already up to date in %s\n", paths.AgyHooksPath())
				}
			}

			if !noClaude && tracked["claude"] {
				if changed, err := install.InstallClaudeHooks("", ""); err != nil {
					fmt.Printf("  ! skipped Claude Code hooks: %v\n", err)
				} else if changed {
					fmt.Printf("  ✓ wired Claude Code hooks in %s\n", paths.ClaudeSettingsPath())
				} else {
					fmt.Printf("  · Claude Code hooks already up to date in %s\n", paths.ClaudeSettingsPath())
				}
			}

			if !noCodex && tracked["codex"] {
				if changed, err := install.InstallCodexHooks(""); err != nil {
					fmt.Printf("  ! Codex hooks: %v\n", err)
				} else if changed {
					fmt.Printf("  ✓ wired Codex hooks in %s (Codex asks you to trust them on next launch)\n", install.CodexHooksPath())
				} else {
					fmt.Printf("  · Codex hooks already up to date in %s\n", install.CodexHooksPath())
				}
			}
			if !noCopilot && tracked["copilot"] {
				if changed, err := install.InstallCopilotHooks(""); err != nil {
					fmt.Printf("  ! Copilot hooks: %v\n", err)
				} else if changed {
					fmt.Printf("  ✓ wired Copilot CLI hooks in %s (applies to Copilot sessions started from now on)\n", install.CopilotHooksPath())
				} else {
					fmt.Printf("  · Copilot CLI hooks already up to date in %s\n", install.CopilotHooksPath())
				}
			}
			if !noJcode && tracked["jcode"] {
				if changed, err := install.InstallJcodeHooks(""); err != nil {
					fmt.Printf("  ! jcode hooks: %v\n", err)
				} else if changed {
					fmt.Printf("  ✓ wired jcode hooks in %s\n", install.JcodeConfigPath())
				} else {
					fmt.Printf("  · jcode hooks already up to date in %s\n", install.JcodeConfigPath())
				}
			}
			if !noOpenCode && tracked["opencode"] && scanner.OpenCodeBinary() != "" {
				if changed, err := install.InstallOpenCodePlugin(""); err != nil {
					fmt.Printf("  ! OpenCode plugin: %v\n", err)
				} else if changed {
					fmt.Printf("  ✓ installed OpenCode plugin at %s\n", install.OpenCodePluginPath())
				} else {
					fmt.Println("  ✓ OpenCode plugin already installed")
				}
			}
			if claude, agy := install.RepairStatusLines("", true); claude || agy {
				fmt.Println("  ✓ pointed the usage-limit status line at this binary")
			}
			if err := install.SelfTestHooks(); err != nil {
				return err
			}
			fmt.Println("  ✓ hook self-test passed (Antigravity fail-closed allow + Claude continue)")

			if !noAutostart {
				if p, err := install.InstallAutostart(""); err != nil {
					fmt.Printf("  ! autostart skipped: %v\n", err)
				} else if p != "" {
					fmt.Printf("  ✓ installed login autostart (%s)\n", p)
				}
			}

			res := scanner.Scan(scanner.ScanOptions{})
			fmt.Printf("  ✓ scanned %d transcript(s) (%d new, %d cached)\n", res.Total, res.Scanned, res.Skipped)

			daemon.ClearStopped()
			daemon.StopAndWait()
			pid, err := daemon.SpawnDetached()
			if err != nil {
				return err
			}
			fmt.Printf("  ✓ started daemon (pid %d)\n", pid)
			fmt.Printf("\nOpen settings: vibe-rpc settings\nOpen dashboard: vibe-rpc serve\n")
			return nil
		},
	}
	setupCmd.Flags().BoolVar(&noAutostart, "no-autostart", false, "Skip installing OS login autostart")
	setupCmd.Flags().BoolVar(&noClaude, "no-claude", false, "Skip wiring Claude Code hooks")
	setupCmd.Flags().BoolVar(&noOpenCode, "no-opencode", false, "Skip installing the OpenCode plugin")
	setupCmd.Flags().BoolVar(&noCodex, "no-codex", false, "Skip wiring Codex hooks")
	setupCmd.Flags().BoolVar(&noCopilot, "no-copilot", false, "Skip wiring Copilot CLI hooks")
	setupCmd.Flags().BoolVar(&noJcode, "no-jcode", false, "Skip wiring jcode hooks")
	setupCmd.Flags().StringVar(&agentsFlag, "agents", "", "Agents to track, comma-separated: antigravity,claude,opencode,codex,copilot,jcode (or \"all\"); asks interactively if omitted")

	// uninstall
	uninstallCmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove hooks and autostart; keeps your stats",
		RunE: func(cmd *cobra.Command, args []string) error {
			daemon.MarkStopped()
			daemon.StopAndWait()
			fmt.Println("  ✓ stopped daemon")
			if ok, _ := install.UninstallAntigravityHooks(""); ok {
				fmt.Printf("  ✓ removed Antigravity hooks from %s\n", paths.AgyHooksPath())
			}
			if ok, _ := install.UninstallClaudeStatusLine(""); ok {
				fmt.Println("✓ Removed vibe-rpc's Claude Code status line")
			}
			if ok, _ := install.UninstallAgyStatusLine(""); ok {
				fmt.Println("✓ Removed vibe-rpc's Antigravity CLI status line")
			}
			notch.Quit()
			if ok, _ := install.UninstallCodexHooks(); ok {
				fmt.Println("✓ Removed vibe-rpc's Codex hooks")
			}
			if ok, _ := install.UninstallCopilotHooks(); ok {
				fmt.Println("✓ Removed vibe-rpc's Copilot CLI hooks")
			}
			if ok, _ := install.UninstallJcodeHooks(); ok {
				fmt.Println("✓ Removed vibe-rpc's jcode hooks")
			}
			if ok, _ := install.UninstallOpenCodePlugin(); ok {
				fmt.Println("✓ Removed the OpenCode plugin")
			}
			if ok, _ := install.UninstallClaudeHooks(""); ok {
				fmt.Printf("  ✓ removed Claude Code hooks from %s\n", paths.ClaudeSettingsPath())
			}
			if ok, _ := mcp.UninstallConfig(""); ok {
				fmt.Printf("  ✓ removed MCP entry from %s\n", paths.AgyMcpConfigPath())
			}
			_ = install.UninstallAutostart()
			fmt.Println("  ✓ removed autostart")
			return nil
		},
	}

	// Web surfaces: serve, settings, wrapped
	var noOpen bool
	var portFlag int
	servePage := func(route string) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			p := server.Port()
			if portFlag > 0 {
				p = portFlag
			}
			addr := fmt.Sprintf("127.0.0.1:%d", p)
			u := fmt.Sprintf("http://%s%s", addr, route)
			// A vibe-rpc dashboard is already running there: just open it.
			if server.IsRunningAt(addr) {
				fmt.Printf("vibe-rpc is already serving at %s\n", u)
				if !noOpen {
					openBrowserNow(u)
				}
				return nil
			}
			fmt.Printf("Serving vibe-rpc at %s (Ctrl+C to stop)\n", u)
			if !noOpen {
				openBrowser(u)
			}
			return server.Serve(addr)
		}
	}
	serveCmd := &cobra.Command{Use: "serve", Short: "Open the web dashboard", RunE: servePage("/")}
	serveCmd.Flags().BoolVar(&noOpen, "no-open", false, "Do not automatically open the browser")
	serveCmd.Flags().IntVar(&portFlag, "port", 0, "Port to bind on 127.0.0.1 (default 47475)")

	settingsCmd := &cobra.Command{Use: "settings", Short: "Edit your card, agents and privacy in the browser", RunE: servePage("/settings")}
	settingsCmd.Flags().BoolVar(&noOpen, "no-open", false, "Do not automatically open the browser")
	settingsCmd.Flags().IntVar(&portFlag, "port", 0, "Port to bind on 127.0.0.1 (default 47475)")

	wrappedCmd := &cobra.Command{Use: "wrapped", Short: "Your stats as a slide-by-slide story", RunE: servePage("/wrapped")}
	wrappedCmd.Flags().BoolVar(&noOpen, "no-open", false, "Do not automatically open the browser")
	wrappedCmd.Flags().IntVar(&portFlag, "port", 0, "Port to bind on 127.0.0.1 (default 47475)")

	// daemon & lifecycle
	daemonCmd := &cobra.Command{
		Use:    "daemon",
		Short:  "Run the Discord Rich Presence daemon in the foreground",
		Hidden: true,
		RunE:   func(cmd *cobra.Command, args []string) error { return daemon.Run() },
	}
	startCmd := &cobra.Command{
		Use:   "start",
		Short: "Start the background daemon",
		RunE: func(cmd *cobra.Command, args []string) error {
			daemon.ClearStopped()
			if pid := daemon.AlivePID(); pid > 0 {
				fmt.Printf("vibe-rpc daemon already running (pid %d)\n", pid)
				return nil
			}
			pid, err := daemon.SpawnDetached()
			if err != nil {
				return err
			}
			fmt.Printf("vibe-rpc daemon started (pid %d)\n", pid)
			return nil
		},
	}
	stopCmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop the daemon",
		Run: func(cmd *cobra.Command, args []string) {
			daemon.MarkStopped()
			daemon.StopAndWait()
			fmt.Println("vibe-rpc daemon stopped")
		},
	}
	restartCmd := &cobra.Command{
		Use:   "restart",
		Short: "Restart the daemon",
		RunE: func(cmd *cobra.Command, args []string) error {
			daemon.ClearStopped()
			daemon.StopAndWait()
			pid, err := daemon.SpawnDetached()
			if err != nil {
				return err
			}
			fmt.Printf("vibe-rpc daemon restarted (pid %d)\n", pid)
			return nil
		},
	}

	// hook
	var sourceFlag string
	hookCmd := &cobra.Command{
		Use:    "hook <event>",
		Short:  "Internal hook entrypoint invoked by the coding agents",
		Hidden: true,
		Args:   cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			ev := "unknown"
			if len(args) > 0 {
				ev = args[0]
			}
			hook.RunCLI(ev, sourceFlag, os.Stdin, os.Stdout)
		},
	}
	hookCmd.Flags().StringVar(&sourceFlag, "source", "", "Explicit source: antigravity or claude")

	// status / dump
	var dumpFlag bool
	statusCmd := &cobra.Command{
		Use:     "status",
		Aliases: []string{"dump"},
		Short:   "Daemon state and what Discord shows right now",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, agg, st := resolveLiveState()
			discordSt := privacy.Apply(st, cfg)
			vars := format.BuildVars(discordSt, cfg, agg)
			act, cleared := daemon.BuildActivity(discordSt, cfg, agg, &presence.RotationCursor{})
			if dumpFlag || cmd.CalledAs() == "dump" {
				b, _ := json.MarshalIndent(map[string]any{
					"pid":      daemon.AlivePID(),
					"state":    st,
					"activity": act,
					"cleared":  cleared,
					"vars":     vars,
				}, "", "  ")
				fmt.Println(string(b))
				return
			}
			pid := daemon.AlivePID()
			if pid > 0 {
				fmt.Printf("Daemon   : running (pid %d)\n", pid)
			} else {
				fmt.Println("Daemon   : stopped")
			}
			if u := pause.Until(""); !u.IsZero() {
				fmt.Printf("Paused   : until %s\n", u.Format(time.Kitchen))
			}
			fmt.Printf("Agent    : %v (%s)\n", vars["sourcePretty"], st.Status)
			fmt.Printf("Project  : %v\n", vars["project"])
			fmt.Printf("Model    : %v\n", vars["modelPretty"])
			if cleared || act == nil {
				fmt.Println("Discord  : (hidden / paused)")
			} else {
				fmt.Printf("Discord  : [%s] %s | %s\n", act.Name, act.Details, act.State)
			}
		},
	}
	statusCmd.Flags().BoolVar(&dumpFlag, "dump", false, "Dump raw state, variables, and activity as JSON")

	// today
	todayCmd := &cobra.Command{
		Use:   "today",
		Short: "Today's time, tokens and cost",
		Run: func(cmd *cobra.Command, args []string) {
			agg := loadAggOrScan()
			dk := scanner.DayKey(time.Now().UnixMilli())
			d := &scanner.DayBucket{}
			if agg != nil && agg.ByDay != nil && agg.ByDay[dk] != nil {
				d = agg.ByDay[dk]
			}
			tok := d.InputTokens + d.OutputTokens + d.CacheReadTokens + d.CacheWriteTokens
			fmt.Printf("Today (%s)\n", dk)
			fmt.Printf("  Active time : %s (%d sessions)\n", format.FmtHours(d.ActiveMs), d.Sessions)
			fmt.Printf("  Prompts     : %d  ·  Tool calls: %d\n", d.UserMessages, d.ToolCalls)
			fmt.Printf("  Tokens      : %s  ·  API equiv: %s\n", format.FmtNum(tok), pricing.FmtCost(d.Cost))
			fmt.Printf("  Code churn  : +%d / -%d lines  ·  Ships: %d\n", d.LinesAdded, d.LinesRemoved, d.Ships)
		},
	}

	// week
	var compareFlag bool
	weekCmd := &cobra.Command{
		Use:   "week",
		Short: "The last 7 days, one line each",
		Run: func(cmd *cobra.Command, args []string) {
			agg := loadAggOrScan()
			rows := stats.WeekGrid(agg, 7)
			var totalMs int64
			for _, r := range rows {
				totalMs += r.ActiveMs
				mark := " "
				if r.IsToday {
					mark = "→"
				}
				fmt.Printf("%s %s %s  %-6s  %3d prompts  %8s tokens  %s\n",
					mark, r.Weekday, r.Day, format.FmtHours(r.ActiveMs), r.Prompts, format.FmtNum(r.Tokens), pricing.FmtCost(r.Cost))
			}
			fmt.Printf("\nTotal: %s\n", format.FmtHours(totalMs))
			if compareFlag {
				sum := stats.SummarizeRange(agg, "7d")
				fmt.Printf("Previous 7d: %s\n", format.FmtHours(sum.PrevActiveMs))
			}
		},
	}
	weekCmd.Flags().BoolVar(&compareFlag, "compare", false, "Compare against the previous 7 days")

	// projects
	var projLimit int
	projectsCmd := &cobra.Command{
		Use:   "projects [name]",
		Short: "Projects by active time, or one in detail",
		Run: func(cmd *cobra.Command, args []string) {
			agg := loadAggOrScan()
			if agg == nil || len(agg.Projects) == 0 {
				fmt.Println("No projects recorded yet. Run `vibe-rpc scan`.")
				return
			}
			if len(args) > 0 {
				ps := agg.Projects[args[0]]
				if ps == nil {
					fmt.Printf("Project %q not found.\n", args[0])
					return
				}
				fmt.Printf("%s\n  Active: %s · Sessions: %d · Prompts: %d · Tools: %d · Cost: %s · Lines: +%d/-%d\n",
					args[0], format.FmtHours(ps.ActiveMs), ps.Sessions, ps.UserMessages, ps.ToolCalls,
					pricing.FmtCost(ps.Cost), ps.LinesAdded, ps.LinesRemoved)
				return
			}
			type kv struct {
				name string
				ps   *scanner.ProjectStats
			}
			var list []kv
			for n, ps := range agg.Projects {
				list = append(list, kv{n, ps})
			}
			sort.Slice(list, func(i, j int) bool { return list[i].ps.ActiveMs > list[j].ps.ActiveMs })
			if projLimit > 0 && len(list) > projLimit {
				list = list[:projLimit]
			}
			for _, p := range list {
				fmt.Printf("%-24s %6s  %3d sessions  %8s\n", p.name, format.FmtHours(p.ps.ActiveMs), p.ps.Sessions, pricing.FmtCost(p.ps.Cost))
			}
		},
	}
	projectsCmd.Flags().IntVar(&projLimit, "limit", 15, "Maximum projects to show")

	// recap
	var recapMD, recapJSON bool
	recapCmd := &cobra.Command{
		Use:   "recap [today|yesterday|week|Nd]",
		Short: "A standup summary, yesterday by default",
		Run: func(cmd *cobra.Command, args []string) {
			rng := "yesterday"
			if len(args) > 0 {
				rng = args[0]
			}
			rec := stats.BuildRecap(loadAggOrScan(), rng)
			if recapJSON {
				b, _ := json.MarshalIndent(rec, "", "  ")
				fmt.Println(string(b))
				return
			}
			fmt.Print(stats.RenderRecapMarkdown(rec))
		},
	}
	recapCmd.Flags().BoolVar(&recapMD, "md", true, "Output Markdown")
	recapCmd.Flags().BoolVar(&recapJSON, "json", false, "Output JSON")

	// insights
	insightsCmd := &cobra.Command{
		Use:   "insights",
		Short: "Peak hour, best day, streaks and hotspots",
		Run: func(cmd *cobra.Command, args []string) {
			for _, line := range stats.GenerateInsights(loadAggOrScan()) {
				fmt.Printf("→ %s\n", line)
			}
		},
	}

	// export
	var exportCSV bool
	var exportOut string
	exportCmd := &cobra.Command{
		Use:   "export",
		Short: "All your stats as JSON, or days as CSV",
		RunE: func(cmd *cobra.Command, args []string) error {
			agg := loadAggOrScan()
			var data []byte
			if exportCSV {
				data = []byte(stats.AggregateToCSV(agg))
			} else {
				data, _ = json.MarshalIndent(agg, "", "  ")
				data = append(data, '\n')
			}
			if exportOut != "" {
				return os.WriteFile(exportOut, data, 0o644)
			}
			fmt.Print(string(data))
			return nil
		},
	}
	exportCmd.Flags().BoolVar(&exportCSV, "csv", false, "Export daily CSV instead of JSON")
	exportCmd.Flags().StringVar(&exportOut, "out", "", "Write output to file path")

	// statcards (badge, card, calendar, session-card)
	var cardMetric, cardOut string
	var cardPNG bool
	var cardScale float64
	statcardsCmd := &cobra.Command{
		Use:     "statcards [badge|card|calendar|session-card]",
		Aliases: []string{"badge", "card", "calendar", "session-card"},
		Short:   "Badges, cards and heatmaps as SVG or PNG",
		RunE: func(cmd *cobra.Command, args []string) error {
			kind := cmd.CalledAs()
			if kind == "statcards" {
				kind = "card"
				if len(args) > 0 {
					kind = args[0]
				}
			}
			agg := loadAggOrScan()
			if cardPNG {
				if cardScale < 1 || cardScale > 4 {
					return fmt.Errorf("--scale must be between 1 and 4")
				}
				var defOut string
				var wPx, hPx int
				switch kind {
				case "card":
					defOut = "vibe-rpc-card.png"
					wPx, hPx = int(card.Width*cardScale), int(card.Height*cardScale)
				case "calendar", "heatmap":
					defOut = "vibe-rpc-heatmap.png"
					wPx, hPx = int(card.HeatmapWidth*cardScale), int(card.HeatmapHeight*cardScale)
				case "session-card":
					defOut = "vibe-rpc-session.png"
					wPx, hPx = int(card.SessionWidth*cardScale), int(card.SessionHeight*cardScale)
				default:
					return fmt.Errorf("--png is supported for card, calendar/heatmap, and session-card")
				}
				out := cardOut
				if out == "" {
					out = defOut
				} else if strings.EqualFold(filepath.Ext(out), ".svg") {
					return fmt.Errorf("--png writes a PNG; use an --out path ending in .png")
				}
				f, err := os.Create(out)
				if err != nil {
					return err
				}
				switch kind {
				case "card":
					err = card.WritePNG(f, card.FromAggregate(agg), cardScale)
				case "calendar", "heatmap":
					err = card.WriteHeatmapPNG(f, agg, time.Now(), cardScale)
				case "session-card":
					cfg, _, st := resolveLiveState()
					st = privacy.Apply(st, cfg)
					err = card.WriteSessionPNG(f, card.SessionFromState(st, time.Now()), cardScale)
				}
				if err != nil {
					f.Close()
					return err
				}
				if err := f.Close(); err != nil {
					return err
				}
				abs, _ := filepath.Abs(out)
				fmt.Printf("Wrote %s (%dx%d)\n", abs, wPx, hPx)
				return nil
			}
			var svg string
			switch kind {
			case "badge":
				svg = stats.BadgeSVG(agg, cardMetric)
			case "calendar", "heatmap":
				svg = stats.HeatmapSVG(agg, 91)
			case "session-card":
				cfg, _, st := resolveLiveState()
				st = privacy.Apply(st, cfg)
				svg = stats.SessionCardSVG(st)
			default:
				svg = stats.PosterCardSVG(agg)
			}
			if cardOut != "" {
				return os.WriteFile(cardOut, []byte(svg), 0o644)
			}
			fmt.Println(svg)
			return nil
		},
	}
	statcardsCmd.Flags().StringVar(&cardMetric, "metric", "hours", "Badge metric: hours|tokens|streak|cost|sessions|lines")
	statcardsCmd.Flags().StringVar(&cardOut, "out", "", "Write to file path (PNG defaults to ./vibe-rpc-card.png)")
	statcardsCmd.Flags().BoolVar(&cardPNG, "png", false, "Render card, calendar/heatmap, or session-card as a shareable PNG")
	statcardsCmd.Flags().Float64Var(&cardScale, "scale", 2, "PNG pixel density (1x–4x, default 2x Retina)")

	// statusline
	var slTpl, slFormat string
	var slWatch bool
	statuslineCmd := &cobra.Command{
		Use:   "statusline",
		Short: "One-line status for tmux, prompts, agents and status bars",
		Long: `Prints a one-line status. With --format waybar it prints JSON for a waybar or
noren custom module ("return-type": "json"): text, tooltip, class (attention,
paused, working, thinking, compacting, waiting, shipped, dual, idle, plus the
agent and limit-high / limit-reached), alt (the agent) and percentage (the
fullest usage limit). Text is empty while no agent is active, which hides the
module. Add --watch to keep running and print a line only when it changes.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			switch slFormat {
			case "text", "waybar":
			default:
				return fmt.Errorf("--format must be text or waybar")
			}
			if slWatch && slFormat != "waybar" {
				return fmt.Errorf("--watch needs --format waybar")
			}
			if slFormat == "waybar" {
				return runStatuslineWaybar(slTpl, slWatch)
			}
			// Claude Code pipes its session JSON (incl. rate limits) on stdin.
			if payload := readPipedStdin(300*time.Millisecond, 1<<20); len(payload) > 0 {
				_, _ = limits.SaveFromStatusLine(payload, time.Now())
			}
			cfg, agg, st := resolveLiveState()
			vars := format.BuildVars(st, cfg, agg)
			if slTpl == "" {
				slTpl = "{sourcePretty} · {project} · {modelPretty} · {todayHours} today"
			}
			fmt.Println(format.FillTemplate(slTpl, vars))
			return nil
		},
	}
	statuslineCmd.Flags().StringVar(&slTpl, "template", "", "Template string using {var} placeholders")
	statuslineCmd.Flags().StringVar(&slFormat, "format", "text", "Output format: text, or waybar (JSON for waybar/noren custom modules)")
	statuslineCmd.Flags().BoolVar(&slWatch, "watch", false, "With --format waybar: keep running and print a line whenever the status changes")

	// mcp
	mcpCmd := &cobra.Command{
		Use:   "mcp [install|uninstall]",
		Short: "Let an agent query your stats over MCP",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				switch args[0] {
				case "install":
					if err := mcp.InstallConfig("", install.ResolveBinary()); err != nil {
						return err
					}
					fmt.Printf("Registered vibe-rpc MCP server in %s\n", paths.AgyMcpConfigPath())
					return nil
				case "uninstall":
					ok, err := mcp.UninstallConfig("")
					if err != nil {
						return err
					}
					if ok {
						fmt.Printf("Removed vibe-rpc MCP server from %s\n", paths.AgyMcpConfigPath())
					} else {
						fmt.Println("vibe-rpc MCP server was not registered.")
					}
					return nil
				}
			}
			return mcp.ServeStdio(os.Stdin, os.Stdout)
		},
	}

	// private / public / privacy
	privateCmd := &cobra.Command{
		Use:     "private [on|off|name-only|status]",
		Aliases: []string{"public", "privacy"},
		Short:   "Hide this repo on Discord, or show only its name",
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			action := "status"
			if cmd.CalledAs() == "public" {
				action = "off"
			} else if len(args) > 0 {
				action = strings.ToLower(args[0])
			}
			switch action {
			case "on", "hidden":
				if err := privacy.AddPrivateCwd(cwd); err != nil {
					return err
				}
				fmt.Printf("%s -> hidden\n", cwd)
			case "off", "public":
				if err := privacy.RemovePrivateCwd(cwd); err != nil {
					return err
				}
				fmt.Printf("%s -> public\n", cwd)
			case "name-only":
				if _, err := privacy.SetCwdVisibility(cwd, "name-only"); err != nil {
					return err
				}
				fmt.Printf("%s -> name-only\n", cwd)
			default:
				res := privacy.Resolve(cwd, config.Load())
				fmt.Printf("%s -> %s (%s)\n", cwd, res.Visibility, res.Reason)
			}
			return nil
		},
	}

	// pause / resume
	pauseCmd := &cobra.Command{
		Use:     "pause [duration|off|status]",
		Aliases: []string{"resume", "unpause"},
		Short:   "Hide your Discord status for a while",
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.CalledAs() == "resume" || cmd.CalledAs() == "unpause" {
				pause.Clear("")
				fmt.Println("Discord presence resumed.")
				return nil
			}
			arg := ""
			if len(args) > 0 {
				arg = strings.ToLower(args[0])
			}
			switch arg {
			case "off", "clear", "resume":
				pause.Clear("")
				fmt.Println("Discord presence resumed.")
			case "status":
				if u := pause.Until(""); u.IsZero() {
					fmt.Println("Not paused.")
				} else {
					fmt.Printf("Paused until %s (%s remaining)\n", u.Format(time.Kitchen), time.Until(u).Round(time.Second))
				}
			default:
				dur, ok := pause.ParseDuration(arg)
				if !ok {
					return fmt.Errorf("invalid duration %q (use e.g. 30m, 2h, 1h30m)", arg)
				}
				until, err := pause.Set(dur, "")
				if err != nil {
					return err
				}
				fmt.Printf("Discord presence paused until %s\n", until.Format(time.Kitchen))
			}
			return nil
		},
	}

	// logs / tail
	var logLines int
	logsCmd := &cobra.Command{
		Use:     "logs",
		Aliases: []string{"tail", "log"},
		Short:   "The latest daemon log lines",
		Run: func(cmd *cobra.Command, args []string) {
			b, err := os.ReadFile(paths.LogPath())
			if err != nil {
				fmt.Printf("No log yet at %s\n", paths.LogPath())
				return
			}
			lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
			if logLines > 0 && len(lines) > logLines {
				lines = lines[len(lines)-logLines:]
			}
			fmt.Println(strings.Join(lines, "\n"))
		},
	}
	logsCmd.Flags().IntVarP(&logLines, "lines", "n", 40, "Number of recent lines to display")

	// doctor
	var fixFlag bool
	doctorCmd := &cobra.Command{
		Use:   "doctor",
		Short: "Diagnose hooks, daemon and Discord (--fix)",
		Run: func(cmd *cobra.Command, args []string) {
			if fixFlag {
				actions := doctor.Fix()
				if len(actions) == 0 {
					fmt.Println("Nothing to fix.")
				} else {
					for _, a := range actions {
						fmt.Printf("  ✓ %s\n", a)
					}
				}
				fmt.Println()
			}
			for _, c := range doctor.Run() {
				sym := "✓"
				switch c.Status {
				case doctor.Warn:
					sym = "!"
				case doctor.Fail:
					sym = "✗"
				case doctor.Info:
					sym = "·"
				}
				fmt.Printf("  %s %-18s %s\n", sym, c.Name, c.Detail)
				if c.Fix != "" {
					fmt.Printf("      fix: %s\n", c.Fix)
				}
			}
		},
	}
	doctorCmd.Flags().BoolVar(&fixFlag, "fix", false, "Attempt to repair hooks, config, cache, and daemon")

	// scan / rescan
	var forceScan bool
	scanCmd := &cobra.Command{
		Use:     "scan",
		Aliases: []string{"rescan"},
		Short:   "Re-read your agents' transcripts into your stats",
		Run: func(cmd *cobra.Command, args []string) {
			res := scanner.Scan(scanner.ScanOptions{Force: forceScan || cmd.CalledAs() == "rescan"})
			fmt.Printf("Scanned %d files (%d parsed, %d cached, %d pruned). Total sessions: %d\n",
				res.Total, res.Scanned, res.Skipped, res.Removed, res.Aggregate.Sessions)
		},
	}
	scanCmd.Flags().BoolVar(&forceScan, "force", false, "Re-parse all transcripts ignoring cache")

	// backfill
	backfillCmd := &cobra.Command{
		Use:   "backfill <dir>",
		Short: "Import transcripts from an archive folder",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			abs, err := filepath.Abs(args[0])
			if err != nil {
				return err
			}
			res := scanner.Scan(scanner.ScanOptions{ExtraDirs: []string{abs}})
			fmt.Printf("Backfilled from %s: %d parsed, %d total sessions\n", abs, res.Scanned, res.Aggregate.Sessions)
			return nil
		},
	}

	// preview & vars
	previewCmd := &cobra.Command{
		Use:   "preview",
		Short: "Every card, rendered with your config and stats",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, agg, st := resolveLiveState()
			if st.Cwd == "" {
				st.Cwd, _ = os.Getwd()
			}
			if st.CurrentTool == "" {
				st.CurrentTool = "edit_file"
				st.CurrentFile = "main.go"
			}
			for _, s := range config.Statuses {
				cp := st
				cp.Status = s
				act, _ := daemon.BuildActivity(cp, cfg, agg, &presence.RotationCursor{})
				if act != nil {
					fmt.Printf("[%-12s] %s | %s | %s\n", s, act.Name, act.Details, act.State)
				}
			}
		},
	}
	varsCmd := &cobra.Command{
		Use:   "vars",
		Short: "Template variables and their live values",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, agg, st := resolveLiveState()
			vars := format.BuildVars(st, cfg, agg)
			keys := make([]string, 0, len(vars))
			for k := range vars {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Printf("{%-24s} = %v\n", k, vars[k])
			}
		},
	}

	// assets export (Antigravity Discord GIFs)
	assetsCmd := &cobra.Command{
		Use:   "assets",
		Short: "Save the built-in status GIFs to a folder",
	}
	assetsExportCmd := &cobra.Command{
		Use:   "export [dir]",
		Short: "Write all 7 animated Antigravity GIFs to a folder (default ./agy-discord-gifs)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "agy-discord-gifs"
			if len(args) > 0 {
				dir = args[0]
			}
			written, err := server.ExportGifs(dir)
			if err != nil {
				return err
			}
			for _, p := range written {
				fmt.Printf("  ✓ %s\n", p)
			}
			fmt.Printf("\nUpload these to Discord Developer Portal -> Rich Presence -> Art Assets (keep names like agy-working), or host them over HTTPS and set 'Public GIF Base URL' in `vibe-rpc settings`.\n")
			return nil
		},
	}
	assetsCmd.AddCommand(assetsExportCmd)

	// notch (macOS): the VibeNotch companion app
	notchFeedCmd := &cobra.Command{
		Use:    "notch-feed",
		Short:  "Stream live status as JSON lines for the VibeNotch app",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			enc := json.NewEncoder(os.Stdout)
			for {
				// A failed write means the notch app went away: exit quietly.
				if err := enc.Encode(server.BuildNotchFeed()); err != nil {
					return nil
				}
				time.Sleep(time.Second)
			}
		},
	}
	notchCmd := &cobra.Command{
		Use:   "notch [on|off|install|move <edge> [offset]]",
		Short: "Live status panel in the MacBook notch, or on a screen edge on Linux",
		Long: `VibeNotch shows live agent status, usage bars and prompts. On macOS it lives
in the MacBook notch. On Linux it docks to a screen edge: drag it to move it,
or use ` + "`vibe-rpc notch move <top|bottom|left|right> [0-1]`" + `.`,
		Args:      cobra.MaximumNArgs(3),
		ValidArgs: []string{"on", "off", "install", "move"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if !notch.Supported() {
				return fmt.Errorf("VibeNotch runs on macOS and Linux only")
			}
			if len(args) >= 1 && args[0] == "move" {
				return runNotchMove(args[1:])
			}
			if len(args) > 1 {
				return fmt.Errorf("use `vibe-rpc notch on`, `off`, `install` or `move <edge> [offset]`")
			}
			if len(args) == 1 && args[0] == "install" {
				if runtime.GOOS == "linux" {
					return runNotchInstallLinux()
				}
				if exe, err := os.Executable(); err == nil {
					if app := notch.Bundled(exe); app != "" {
						fmt.Printf("VibeNotch already comes with this install (%s) and updates with it.\n", app)
						fmt.Println("Turn it on with `vibe-rpc notch`.")
						return nil
					}
				}
				ctx, cancel := context.WithTimeout(cmd.Context(), 3*time.Minute)
				defer cancel()
				wasRunning := notch.Running()
				if wasRunning {
					notch.Quit()
				}
				fmt.Println("Downloading latest VibeNotch.app from GitHub Releases…")
				res, err := notch.InstallLatest(ctx, notch.InstallOptions{})
				if err != nil {
					return err
				}
				if res.Verified {
					fmt.Println("Checksum verified.")
				}
				fmt.Printf("Installed VibeNotch %s to %s\n", res.Version, res.AppPath)
				if wasRunning || config.Load().Notch.Enabled {
					if exe, err := os.Executable(); err == nil {
						if _, err := notch.Launch(install.StableBinaryPath(exe)); err == nil {
							fmt.Println("VibeNotch relaunched. Hover under the notch to open it.")
						}
					}
				} else {
					fmt.Println("Run `vibe-rpc notch` to turn it on.")
				}
				return nil
			}
			on := len(args) == 0 || args[0] == "on"
			if len(args) == 1 && args[0] != "on" && args[0] != "off" {
				return fmt.Errorf("use `vibe-rpc notch on`, `off`, `install` or `move <edge> [offset]`")
			}
			if err := setNotchEnabled(on); err != nil {
				return err
			}
			if !on {
				notch.Quit()
				fmt.Println("VibeNotch is off. Turn it back on with `vibe-rpc notch` or in Settings.")
				return nil
			}
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			if runtime.GOOS == "linux" && notch.Running() {
				// Only one VibeNotch runs per session: restart it, which also
				// picks up a new build.
				notch.Quit()
				for i := 0; i < 20 && notch.Running(); i++ {
					time.Sleep(100 * time.Millisecond)
				}
			}
			app, err := notch.Launch(install.StableBinaryPath(exe))
			if err != nil {
				return err
			}
			if runtime.GOOS == "linux" {
				fmt.Printf("VibeNotch is on (%s).\n", app)
				fmt.Println("Hover it to open the panel, drag it to any screen edge, or right-click it for options.")
			} else {
				fmt.Printf("VibeNotch is on (%s). Hover under the notch to open it.\n", app)
			}
			if install.ClaudeStatusLineState("") != "vibe-rpc" || install.AgyStatusLineState("") != "vibe-rpc" {
				fmt.Println("Tip: for real 5-hour & weekly usage bars, turn on Claude Code / Antigravity usage limits in `vibe-rpc settings`.")
			}
			return nil
		},
	}

	// upgrade
	var upCheck, upForce bool
	upgradeCmd := &cobra.Command{
		Use:     "upgrade",
		Aliases: []string{"update"},
		Short:   "Update to the latest release",
		Long: `Checks GitHub Releases for a newer vibe-rpc, downloads the build for this
platform, verifies its SHA-256 checksum, checks the new binary runs, and
replaces the current executable. A running daemon is restarted on the new
version. Homebrew/Scoop installs should be upgraded with their package manager.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(cmd.Context(), 3*time.Minute)
			defer cancel()
			cur := paths.Version
			fmt.Printf("Current version: %s\n", cur)
			rel, err := update.Client{}.Latest(ctx)
			if errors.Is(err, update.ErrNoRelease) {
				fmt.Println("No releases have been published yet — nothing to upgrade to.")
				return nil
			}
			if err != nil {
				return err
			}
			newer := update.Newer(rel.Version(), cur)
			fmt.Printf("Latest release:  %s\n", rel.Version())
			if !newer && !upForce {
				fmt.Println("You're up to date.")
				return nil
			}
			if upCheck {
				if newer {
					fmt.Printf("Update available. Run `vibe-rpc upgrade` to install it.\n%s\n", rel.HTMLURL)
				}
				return nil
			}
			exe, err := update.Executable()
			if err != nil {
				return err
			}
			if pm := update.ManagedBy(exe); pm != "" {
				return fmt.Errorf("%s is managed by %s", exe, pm)
			}
			fmt.Printf("Downloading %s for %s/%s…\n", rel.Tag, runtime.GOOS, runtime.GOARCH)
			bin, err := update.Client{}.Fetch(ctx, rel, runtime.GOOS, runtime.GOARCH)
			if err != nil {
				return err
			}
			fmt.Println("Checksum verified.")
			if err := update.Install(bin, exe, rel.Version()); err != nil {
				return err
			}
			fmt.Printf("Installed vibe-rpc %s at %s\n", rel.Version(), exe)
			// Keep a separately installed VibeNotch on the same version; the
			// restarted daemon relaunches it.
			if app := notch.Find(exe); runtime.GOOS == "darwin" && app != "" && notch.Bundled(exe) == "" && notch.AppVersion(app) != rel.Version() {
				if res, err := notch.InstallLatest(ctx, notch.InstallOptions{Release: &rel, DestDir: filepath.Dir(app)}); err != nil {
					fmt.Printf("Couldn't update VibeNotch: %v (run `vibe-rpc notch install`)\n", err)
				} else {
					fmt.Printf("Updated VibeNotch to %s.\n", res.Version)
				}
			}
			if daemon.AlivePID() > 0 {
				daemon.ClearStopped()
				daemon.StopAndWait()
				pid, err := daemon.SpawnDetached()
				if err != nil {
					return fmt.Errorf("upgraded, but restarting the daemon failed: %w (run `vibe-rpc start`)", err)
				}
				fmt.Printf("Daemon restarted on the new version (pid %d).\n", pid)
			}
			fmt.Println("Restart `vibe-rpc serve` if it's running to load the new dashboard.")
			return nil
		},
	}
	upgradeCmd.Flags().BoolVar(&upCheck, "check", false, "Only check whether an update is available")
	upgradeCmd.Flags().BoolVar(&upForce, "force", false, "Reinstall even if already on the latest version")

	mobileCmd := &cobra.Command{
		Use:   "mobile [pair|status|rotate-token|off]",
		Short: "Pair and manage the Android companion app (direct LAN/Tailscale/USB)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sub := "status"
			if len(args) > 0 {
				sub = strings.ToLower(args[0])
			}
			switch sub {
			case "status":
				cfg := config.Load()
				if !cfg.Mobile.Enabled {
					fmt.Println("Android companion: disabled")
					fmt.Println("Run `vibe-rpc mobile pair` to enable direct PC-to-Android access.")
					return nil
				}
				fmt.Printf("Android companion: enabled on port %d\n", cfg.Mobile.ListenPort())
				if daemon.AlivePID() > 0 {
					fmt.Printf("Daemon: running (pid %d)\n", daemon.AlivePID())
				} else {
					fmt.Println("Daemon: stopped (run `vibe-rpc start`)")
				}
				if ips := server.DetectLANAddresses(); len(ips) > 0 {
					fmt.Printf("Reachable LAN/VPN IPs: %s\n", strings.Join(ips, ", "))
				}
				return nil
			case "pair", "on", "enable":
				portFlag, _ := cmd.Flags().GetInt("port")
				hostFlag, _ := cmd.Flags().GetString("host")
				base := config.Load()
				edited := base.Clone()
				edited.Mobile.Enabled = true
				if portFlag > 0 && portFlag < 65536 {
					edited.Mobile.Port = portFlag
				}
				if edited.Mobile.Token == "" {
					tok, err := config.GenerateMobileToken()
					if err != nil {
						return err
					}
					edited.Mobile.Token = tok
				}
				if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
					return err
				}
				daemon.EnsureRunning(true)
				port := edited.Mobile.ListenPort()
				ips := server.DetectLANAddresses()
				host := hostFlag
				if host == "" {
					if len(ips) > 0 {
						host = ips[0]
					} else {
						host = "127.0.0.1"
					}
				}
				pcName, _ := os.Hostname()
				uri := server.MobilePairingURI(host, port, edited.Mobile.Token, pcName)
				fmt.Printf("Android companion enabled (direct PC-only, read-only, token-authenticated).\n\n")
				fmt.Printf("  Host:  %s\n", host)
				fmt.Printf("  Port:  %d\n", port)
				fmt.Printf("  Token: %s\n", edited.Mobile.Token)
				if len(ips) > 1 {
					fmt.Printf("  Other IPs: %s\n", strings.Join(ips[1:], ", "))
				}
				fmt.Printf("\nPairing URI (paste in the Android app):\n  %s\n\n", uri)
				fmt.Printf("Over USB without Wi-Fi:\n  adb reverse tcp:%d tcp:%d  (then use host 127.0.0.1)\n", port, port)
				return nil
			case "rotate-token", "rotate":
				base := config.Load()
				edited := base.Clone()
				tok, err := config.GenerateMobileToken()
				if err != nil {
					return err
				}
				edited.Mobile.Token = tok
				if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
					return err
				}
				fmt.Println("Rotated Android companion token. Previously paired devices will need to re-pair.")
				fmt.Println("Run `vibe-rpc mobile pair` to view the new pairing details.")
				return nil
			case "off", "disable":
				base := config.Load()
				edited := base.Clone()
				edited.Mobile.Enabled = false
				if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
					return err
				}
				fmt.Println("Android companion disabled. The daemon will stop listening on the LAN.")
				return nil
			default:
				return fmt.Errorf("unknown mobile subcommand %q (expected pair, status, rotate-token, or off)", sub)
			}
		},
	}
	mobileCmd.Flags().Int("port", 0, "Port for the read-only Android companion server (default 47476)")
	mobileCmd.Flags().String("host", "", "Override host/IP in the printed pairing URI (e.g. Tailscale IP)")

	// readme-sync: push rendered PNG cards to an orphan GitHub branch for profile READMEs
	var rsRemote, rsBranch string
	var rsCards []string
	var rsInterval int
	var rsScale float64
	var rsForce, rsDryRun bool
	readmeSyncCmd := &cobra.Command{
		Use:   "readme-sync [setup <owner/repo|url>|status|off]",
		Short: "Auto-sync activity heatmap to a GitHub README branch",
		Args:  cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			sub := "sync"
			if len(args) > 0 {
				sub = strings.ToLower(args[0])
			}
			switch sub {
			case "setup", "on", "enable":
				remote := rsRemote
				if len(args) > 1 && remote == "" {
					remote = args[1]
				}
				base := config.Load()
				if remote == "" {
					remote = base.ReadmeSync.Remote
				}
				if strings.TrimSpace(remote) == "" {
					return fmt.Errorf("missing target repository (e.g. `vibe-rpc readme-sync setup owner/repo`)")
				}
				edited := base.Clone()
				edited.ReadmeSync.Enabled = true
				edited.ReadmeSync.Remote = strings.TrimSpace(remote)
				if rsBranch != "" {
					edited.ReadmeSync.Branch = strings.TrimSpace(rsBranch)
				}
				if rsInterval > 0 {
					edited.ReadmeSync.IntervalMin = rsInterval
				}
				if rsScale > 0 {
					edited.ReadmeSync.Scale = rsScale
				}
				if len(rsCards) > 0 {
					edited.ReadmeSync.Cards = rsCards
				}
				saved, err := config.SaveDiff(paths.ConfigPath(), base, edited)
				if err != nil {
					return err
				}
				fmt.Printf("README sync enabled -> %s (branch %s, every %dm)\n",
					saved.ReadmeSync.Remote, saved.ReadmeSync.EffectiveBranch(), saved.ReadmeSync.EffectiveIntervalMin())
				agg := loadAggOrScan()
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				res, err := readmesync.Sync(ctx, agg, saved.ReadmeSync, readmesync.Options{Force: rsForce, DryRun: rsDryRun})
				if err != nil {
					return err
				}
				if res.DryRun {
					fmt.Printf("Dry run: rendered %s (%d B) for %s@%s\n", strings.Join(res.Files, ", "), res.Bytes, res.Remote, res.Branch)
				} else if res.Skipped {
					fmt.Printf("Already up to date (%s on %s).\n", strings.Join(res.Files, ", "), res.Branch)
				} else {
					fmt.Printf("Pushed %s (%d B) to %s@%s.\n", strings.Join(res.Files, ", "), res.Bytes, res.Remote, res.Branch)
				}
				for _, f := range res.Files {
					if u := saved.ReadmeSync.RawURL(f); u != "" {
						fmt.Printf("\nEmbed in README.md:\n  <img src=\"%s\" alt=\"Coding activity via vibe-rpc\" width=\"100%%\">\n", u)
					}
				}
				return nil
			case "status":
				cfg := config.Load().ReadmeSync
				st := readmesync.LoadState("")
				stateLabel := "off"
				if cfg.Enabled {
					stateLabel = "on"
				}
				fmt.Printf("README sync : %s\n", stateLabel)
				if cfg.Remote != "" {
					fmt.Printf("Remote      : %s (%s)\n", cfg.Remote, cfg.ResolveRemote())
				}
				fmt.Printf("Branch      : %s\n", cfg.EffectiveBranch())
				fmt.Printf("Interval    : %dm\n", cfg.EffectiveIntervalMin())
				fmt.Printf("Cards       : %s (scale %.0fx)\n", strings.Join(cfg.EffectiveCards(), ", "), cfg.EffectiveScale())
				if !st.LastPushedAt.IsZero() {
					fmt.Printf("Last pushed : %s (%s)\n", st.LastPushedAt.Local().Format("2006-01-02 15:04:05"), strings.Join(st.LastFiles, ", "))
				}
				if st.LastError != "" {
					fmt.Printf("Last error  : %s\n", st.LastError)
				}
				for _, c := range cfg.EffectiveCards() {
					if fn, err := readmesync.CardFilename(c); err == nil {
						if u := cfg.RawURL(fn); u != "" {
							fmt.Printf("URL         : %s\n", u)
						}
					}
				}
				return nil
			case "off", "disable":
				base := config.Load()
				edited := base.Clone()
				edited.ReadmeSync.Enabled = false
				if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
					return err
				}
				fmt.Println("README sync disabled.")
				return nil
			case "sync", "push", "now":
				cfg := config.Load().ReadmeSync
				if rsRemote != "" {
					cfg.Remote = rsRemote
				}
				if rsBranch != "" {
					cfg.Branch = rsBranch
				}
				if rsScale > 0 {
					cfg.Scale = rsScale
				}
				if len(rsCards) > 0 {
					cfg.Cards = rsCards
				}
				agg := loadAggOrScan()
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				res, err := readmesync.Sync(ctx, agg, cfg, readmesync.Options{Force: rsForce, DryRun: rsDryRun})
				if err != nil {
					return err
				}
				if res.DryRun {
					fmt.Printf("Dry run: rendered %s (%d B) for %s@%s\n", strings.Join(res.Files, ", "), res.Bytes, res.Remote, res.Branch)
				} else if res.Skipped {
					fmt.Printf("Unchanged — skipped push (%s on %s). Pass --force to push anyway.\n", strings.Join(res.Files, ", "), res.Branch)
				} else {
					fmt.Printf("Pushed %s (%d B) -> %s@%s\n", strings.Join(res.Files, ", "), res.Bytes, res.Remote, res.Branch)
				}
				return nil
			default:
				return fmt.Errorf("unknown readme-sync subcommand %q (expected setup, status, off, or no argument to sync now)", sub)
			}
		},
	}
	readmeSyncCmd.Flags().StringVar(&rsRemote, "remote", "", "Target repo (owner/repo or git URL)")
	readmeSyncCmd.Flags().StringVar(&rsBranch, "branch", "", "Orphan branch to push to (default vibe-rpc-stats)")
	readmeSyncCmd.Flags().IntVar(&rsInterval, "interval", 0, "Auto-sync interval in minutes (default 60, min 5)")
	readmeSyncCmd.Flags().Float64Var(&rsScale, "scale", 0, "PNG scale factor 1..4 (default 2)")
	readmeSyncCmd.Flags().StringSliceVar(&rsCards, "cards", nil, "Cards to sync (activity, card)")
	readmeSyncCmd.Flags().BoolVar(&rsForce, "force", false, "Push even if the rendered image is unchanged")
	readmeSyncCmd.Flags().BoolVar(&rsDryRun, "dry-run", false, "Render without pushing")

	root.AddCommand(
		setupCmd, uninstallCmd, serveCmd, settingsCmd, wrappedCmd,
		daemonCmd, startCmd, stopCmd, restartCmd, upgradeCmd, notchCmd, notchFeedCmd, mobileCmd, readmeSyncCmd, hookCmd,
		statusCmd, todayCmd, weekCmd, projectsCmd, recapCmd,
		insightsCmd, exportCmd, statcardsCmd, statuslineCmd, mcpCmd,
		privateCmd, pauseCmd, logsCmd, doctorCmd, scanCmd, backfillCmd,
		previewCmd, varsCmd, assetsCmd,
	)
	installHelp(root)

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

// setNotchEnabled persists notch.enabled without freezing other defaults.
func setNotchEnabled(on bool) error {
	base := config.Load()
	edited := base.Clone()
	edited.Notch.Enabled = on
	_, err := config.SaveDiff(paths.ConfigPath(), base, edited)
	return err
}

// runNotchMove docks the Linux VibeNotch to an edge: `notch move left 0.3`.
// The running app picks the change up within a second.
func runNotchMove(args []string) error {
	if len(args) == 0 || !config.ValidNotchEdge(args[0]) {
		return fmt.Errorf("use `vibe-rpc notch move <top|bottom|left|right> [offset]`, where offset runs from 0 to 1 (0.5 is the middle)")
	}
	offset := 0.5
	if len(args) == 2 {
		v, err := strconv.ParseFloat(args[1], 64)
		if err != nil || v < 0 || v > 1 {
			return fmt.Errorf("offset must be a number from 0 to 1 (0.5 is the middle of the edge)")
		}
		offset = v
	}
	base := config.Load()
	edited := base.Clone()
	edited.Notch.Edge = args[0]
	edited.Notch.Offset = &offset
	if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		fmt.Println("Saved. On macOS VibeNotch always sits in the notch; the edge applies on Linux.")
		return nil
	}
	fmt.Printf("VibeNotch moved to the %s edge (%.0f%% along).\n", args[0], offset*100)
	return nil
}

// runNotchInstallLinux writes the app embedded in this binary to disk and
// checks its Python and GTK dependencies.
func runNotchInstallLinux() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe = install.StableBinaryPath(exe)
	app, problem, err := notch.InstallLinux(exe)
	if err != nil {
		return err
	}
	fmt.Printf("VibeNotch is ready at %s (it comes with vibe-rpc and updates with it).\n", app)
	if problem != "" {
		return errors.New(problem)
	}
	fmt.Println("Dependencies found. Turn it on with `vibe-rpc notch`.")
	return nil
}

// readPipedStdin reads stdin only when it's a pipe/file (never a terminal),
// giving up after timeout so a caller that leaves stdin open can't hang us.
func readPipedStdin(timeout time.Duration, limit int64) []byte {
	fi, err := os.Stdin.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice != 0 {
		return nil
	}
	ch := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(io.LimitReader(os.Stdin, limit))
		ch <- b
	}()
	select {
	case b := <-ch:
		return b
	case <-time.After(timeout):
		return nil
	}
}

// chooseAgents decides which agents setup tracks: from --agents, otherwise by
// asking in a terminal (defaulting to what's installed and already tracked),
// otherwise silently using installed agents that are tracked in config.
func chooseAgents(flag string, in *os.File, out io.Writer) (map[string]bool, error) {
	all := detect.All()
	cfg := config.Load()
	tracked := map[string]bool{}

	if flag = strings.TrimSpace(flag); flag != "" {
		if flag == "all" {
			for _, a := range all {
				tracked[a.Key] = true
			}
			return tracked, nil
		}
		for _, k := range strings.Split(flag, ",") {
			k = strings.ToLower(strings.TrimSpace(k))
			switch k {
			case "agy":
				k = "antigravity"
			case "claude-code", "claudecode":
				k = "claude"
			case "copilot-cli", "github-copilot":
				k = "copilot"
			}
			if !slices.Contains(config.Agents, k) {
				return nil, fmt.Errorf("unknown agent %q (use antigravity, claude, opencode, codex, copilot, jcode)", k)
			}
			tracked[k] = true
		}
		return tracked, nil
	}

	fmt.Fprintln(out, "  Coding agents on this machine:")
	for _, a := range all {
		where := "not found"
		if a.Installed {
			where = a.Where
		}
		fmt.Fprintf(out, "    %-12s %s\n", a.Name, where)
	}

	interactive := false
	if fi, err := in.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
		interactive = true
	}
	reader := bufio.NewReader(in)
	for _, a := range all {
		def := a.Installed && cfg.Sources.Tracks(a.Key)
		if !interactive {
			tracked[a.Key] = def
			continue
		}
		hint := "[Y/n]"
		if !def {
			hint = "[y/N]"
		}
		fmt.Fprintf(out, "  Track %s? %s ", a.Name, hint)
		line, _ := reader.ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
			tracked[a.Key] = true
		case "n", "no":
			tracked[a.Key] = false
		default:
			tracked[a.Key] = def
		}
	}
	var names []string
	for _, a := range all {
		if tracked[a.Key] {
			names = append(names, a.Name)
		}
	}
	if len(names) == 0 {
		fmt.Fprintln(out, "  ! no agents selected; vibe-rpc won't track anything until you enable one in Settings")
	} else {
		fmt.Fprintf(out, "  ✓ tracking %s (change anytime in Settings → Agents)\n", strings.Join(names, ", "))
	}
	return tracked, nil
}

// saveTrackedAgents persists the tracking choice without freezing defaults.
func saveTrackedAgents(tracked map[string]bool) error {
	base := config.Load()
	edited := base.Clone()
	edited.Sources = config.SourcesConfig{
		Antigravity: config.BoolPtr(tracked["antigravity"]),
		Claude:      config.BoolPtr(tracked["claude"]),
		OpenCode:    config.BoolPtr(tracked["opencode"]),
		Codex:       config.BoolPtr(tracked["codex"]),
		Copilot:     config.BoolPtr(tracked["copilot"]),
		Jcode:       config.BoolPtr(tracked["jcode"]),
	}
	_, err := config.SaveDiff(paths.ConfigPath(), base, edited)
	return err
}

// runStatuslineWaybar prints waybar/noren custom-module JSON built from the
// same snapshot VibeNotch gets. With watch it polls once a second and prints
// only when the output changes, so the bar updates live without its own
// interval; it exits quietly when the bar closes the pipe.
func runStatuslineWaybar(tpl string, watch bool) error {
	build := func() ([]byte, error) {
		f := server.BuildNotchFeed()
		text := ""
		if tpl != "" && f.Active {
			cfg, agg, st := resolveLiveState()
			text = format.FillTemplate(tpl, format.BuildVars(st, cfg, agg))
		}
		return json.Marshal(server.BuildWaybar(f, text, time.Now()))
	}
	var last []byte
	for {
		line, err := build()
		if err != nil {
			return err
		}
		if !bytes.Equal(line, last) {
			if _, err := os.Stdout.Write(append(line, '\n')); err != nil {
				return nil
			}
			last = line
		}
		if !watch {
			return nil
		}
		time.Sleep(time.Second)
	}
}
