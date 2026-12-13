package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/doctor"
)

// newDoctorCmd runs the health checks, repairing first with --fix.
func newDoctorCmd() *cobra.Command {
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
			section := ""
			for _, c := range doctor.Run() {
				// Grouped checks (makiwm/noren) get a heading of their own.
				if c.Section != section {
					section = c.Section
					if section != "" {
						fmt.Printf("\n  %s\n", section)
					}
				}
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
	return doctorCmd
}
