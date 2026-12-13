package main

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/hook"
)

// newHookCmd is the entrypoint the coding agents' hooks call.
func newHookCmd() *cobra.Command {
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
	return hookCmd
}
