package main

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/format"
	"github.com/chauveaul/vibe-rpc/internal/pricing"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
)

// newProjectsCmd lists projects by active time, or shows one in detail.
func newProjectsCmd() *cobra.Command {
	var projLimit int
	projectsCmd := &cobra.Command{
		Use:   "projects [name]",
		Short: "Projects by active time, or one in detail",
		Run: func(cmd *cobra.Command, args []string) {
			agg := loadAggOrScan()
			if agg == nil || len(agg.Projects) == 0 {
				fmt.Println("No projects recorded yet. Run `vibe-rpc scan`.")
				return
			}
			if len(args) > 0 {
				ps := agg.Projects[args[0]]
				if ps == nil {
					fmt.Printf("Project %q not found.\n", args[0])
					return
				}
				fmt.Printf("%s\n  Active: %s · Sessions: %d · Prompts: %d · Tools: %d · Cost: %s · Lines: +%d/-%d\n",
					args[0], format.FmtHours(ps.ActiveMs), ps.Sessions, ps.UserMessages, ps.ToolCalls,
					pricing.FmtCost(ps.Cost), ps.LinesAdded, ps.LinesRemoved)
				return
			}
			type kv struct {
				name string
				ps   *scanner.ProjectStats
			}
			var list []kv
			for n, ps := range agg.Projects {
				list = append(list, kv{n, ps})
			}
			sort.Slice(list, func(i, j int) bool { return list[i].ps.ActiveMs > list[j].ps.ActiveMs })
			if projLimit > 0 && len(list) > projLimit {
				list = list[:projLimit]
			}
			for _, p := range list {
				fmt.Printf("%-24s %6s  %3d sessions  %8s\n", p.name, format.FmtHours(p.ps.ActiveMs), p.ps.Sessions, pricing.FmtCost(p.ps.Cost))
			}
		},
	}
	projectsCmd.Flags().IntVar(&projLimit, "limit", 15, "Maximum projects to show")
	return projectsCmd
}
