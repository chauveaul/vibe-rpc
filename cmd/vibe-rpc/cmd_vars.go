package main

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/format"
)

// newVarsCmd lists the template variables with their live values.
func newVarsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "vars",
		Short: "Template variables and their live values",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, agg, st := resolveLiveState()
			vars := format.BuildVars(st, cfg, agg)
			keys := make([]string, 0, len(vars))
			for k := range vars {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Printf("{%-24s} = %v\n", k, vars[k])
			}
		},
	}
}
