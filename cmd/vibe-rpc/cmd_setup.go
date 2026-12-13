package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/detect"
	"github.com/chauveaul/vibe-rpc/internal/install"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
)

// newSetupCmd seeds the config, asks which agents to track, wires their
// hooks and (re)starts the daemon. `install` is an alias.
func newSetupCmd() *cobra.Command {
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
	return setupCmd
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
