package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/install"
	"github.com/chauveaul/vibe-rpc/internal/mcp"
	"github.com/chauveaul/vibe-rpc/internal/notch"
	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// newUninstallCmd removes everything setup wired in, but keeps the stats.
func newUninstallCmd() *cobra.Command {
	return &cobra.Command{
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
}
