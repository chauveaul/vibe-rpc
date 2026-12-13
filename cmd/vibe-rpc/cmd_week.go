package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/format"
	"github.com/chauveaul/vibe-rpc/internal/pricing"
	"github.com/chauveaul/vibe-rpc/internal/stats"
)

// newWeekCmd prints the last seven days, one line each.
func newWeekCmd() *cobra.Command {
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
	return weekCmd
}
