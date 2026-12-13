package main

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/stats"
)

// newRecapCmd prints a standup summary for a range, yesterday by default.
func newRecapCmd() *cobra.Command {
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
	return recapCmd
}
