package main

import (
	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/notch"
	"github.com/chauveaul/vibe-rpc/internal/tray"
)

// newNotchTrayCmd runs VibeNotch on Windows: a tray icon with toast alerts.
// `vibe-rpc notch` and the daemon start it; it isn't meant to be run by hand.
func newNotchTrayCmd() *cobra.Command {
	return &cobra.Command{
		Use:    notch.TrayCommand,
		Short:  "Run the VibeNotch tray icon (Windows)",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return tray.Run()
		},
	}
}
