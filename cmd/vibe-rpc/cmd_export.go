package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/stats"
)

// newExportCmd dumps the aggregate as JSON, or the days as CSV.
func newExportCmd() *cobra.Command {
	var exportCSV bool
	var exportOut string
	exportCmd := &cobra.Command{
		Use:   "export",
		Short: "All your stats as JSON, or days as CSV",
		RunE: func(cmd *cobra.Command, args []string) error {
			agg := loadAggOrScan()
			var data []byte
			if exportCSV {
				data = []byte(stats.AggregateToCSV(agg))
			} else {
				data, _ = json.MarshalIndent(agg, "", "  ")
				data = append(data, '\n')
			}
			if exportOut != "" {
				return os.WriteFile(exportOut, data, 0o644) //nolint:gosec // G306: a file the user asked for, readable like any other
			}
			fmt.Print(string(data))
			return nil
		},
	}
	exportCmd.Flags().BoolVar(&exportCSV, "csv", false, "Export daily CSV instead of JSON")
	exportCmd.Flags().StringVar(&exportOut, "out", "", "Write output to file path")
	return exportCmd
}
