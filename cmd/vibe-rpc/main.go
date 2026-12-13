package main

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/hook"
	"github.com/chauveaul/vibe-rpc/internal/notch"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/server"
	"github.com/chauveaul/vibe-rpc/internal/tui"
)

func main() {
	// Wired here rather than in newRootCmd so tests can build the command
	// tree without hooks being able to spawn a daemon.
	hook.EnsureDaemonFn = daemon.EnsureRunning
	hook.DecisionUIUp = notch.Running
	daemon.MobileHandlerFn = server.NewMobileHandler

	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

// newRootCmd builds the whole command tree. Each command lives in its own
// cmd_<name>.go; adding one means adding its constructor to the list below
// and, to show it in the root help, its name to helpGroups in help.go.
func newRootCmd() *cobra.Command {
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

	root.AddCommand(
		newSetupCmd(),
		newUninstallCmd(),
		newServeCmd(),
		newSettingsCmd(),
		newWrappedCmd(),
		newDaemonCmd(),
		newStartCmd(),
		newStopCmd(),
		newRestartCmd(),
		newUpgradeCmd(),
		newNotchCmd(),
		newNotchFeedCmd(),
		newNotchTrayCmd(),
		newMobileCmd(),
		newReadmeSyncCmd(),
		newHookCmd(),
		newDecideCmd(),
		newStatusCmd(),
		newTodayCmd(),
		newWeekCmd(),
		newProjectsCmd(),
		newRecapCmd(),
		newInsightsCmd(),
		newExportCmd(),
		newStatcardsCmd(),
		newStatuslineCmd(),
		newMcpCmd(),
		newPrivateCmd(),
		newPauseCmd(),
		newLogsCmd(),
		newDoctorCmd(),
		newScanCmd(),
		newBackfillCmd(),
		newPreviewCmd(),
		newVarsCmd(),
		newAssetsCmd(),
	)
	installHelp(root)
	return root
}
