package main

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/format"
	"github.com/chauveaul/vibe-rpc/internal/pricing"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
)

// newTodayCmd prints today's totals.
func newTodayCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "today",
		Short: "Today's time, tokens and cost",
		Run: func(cmd *cobra.Command, args []string) {
			agg := loadAggOrScan()
			dk := scanner.DayKey(time.Now().UnixMilli())
			d := &scanner.DayBucket{}
			if agg != nil && agg.ByDay != nil && agg.ByDay[dk] != nil {
				d = agg.ByDay[dk]
			}
			tok := d.InputTokens + d.OutputTokens + d.CacheReadTokens + d.CacheWriteTokens
			fmt.Printf("Today (%s)\n", dk)
			fmt.Printf("  Active time : %s (%d sessions)\n", format.FmtHours(d.ActiveMs), d.Sessions)
			fmt.Printf("  Prompts     : %d  ·  Tool calls: %d\n", d.UserMessages, d.ToolCalls)
			fmt.Printf("  Tokens      : %s  ·  API equiv: %s\n", format.FmtNum(tok), pricing.FmtCost(d.Cost))
			fmt.Printf("  Code churn  : +%d / -%d lines  ·  Ships: %d\n", d.LinesAdded, d.LinesRemoved, d.Ships)
		},
	}
}
