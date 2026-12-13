package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/stats"
)

// newInsightsCmd prints the generated insight lines.
func newInsightsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "insights",
		Short: "Peak hour, best day, streaks and hotspots",
		Run: func(cmd *cobra.Command, args []string) {
			for _, line := range stats.GenerateInsights(loadAggOrScan()) {
				fmt.Printf("→ %s\n", line)
			}
		},
	}
}
