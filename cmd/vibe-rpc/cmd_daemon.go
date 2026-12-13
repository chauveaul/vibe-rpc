package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/daemon"
)

// newDaemonCmd runs the daemon in the foreground; start spawns it this way.
func newDaemonCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "daemon",
		Short:  "Run the Discord Rich Presence daemon in the foreground",
		Hidden: true,
		RunE:   func(cmd *cobra.Command, args []string) error { return daemon.Run() },
	}
}

// newStartCmd spawns the background daemon unless one already runs.
func newStartCmd() *cobra.Command {
	return &cobra.Command{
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
}

// newStopCmd stops the daemon and marks it stopped so nothing respawns it.
func newStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the daemon",
		Run: func(cmd *cobra.Command, args []string) {
			daemon.MarkStopped()
			daemon.StopAndWait()
			fmt.Println("vibe-rpc daemon stopped")
		},
	}
}

// newRestartCmd replaces the running daemon with a fresh one.
func newRestartCmd() *cobra.Command {
	return &cobra.Command{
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
}
