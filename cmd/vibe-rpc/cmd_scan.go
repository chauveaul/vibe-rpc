package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/scanner"
)

// newScanCmd re-reads transcripts; `rescan` ignores the cache.
func newScanCmd() *cobra.Command {
	var forceScan bool
	scanCmd := &cobra.Command{
		Use:     "scan",
		Aliases: []string{"rescan"},
		Short:   "Re-read your agents' transcripts into your stats",
		Run: func(cmd *cobra.Command, args []string) {
			res := scanner.Scan(scanner.ScanOptions{Force: forceScan || cmd.CalledAs() == "rescan"})
			fmt.Printf("Scanned %d files (%d parsed, %d cached, %d pruned). Total sessions: %d\n",
				res.Total, res.Scanned, res.Skipped, res.Removed, res.Aggregate.Sessions)
		},
	}
	scanCmd.Flags().BoolVar(&forceScan, "force", false, "Re-parse all transcripts ignoring cache")
	return scanCmd
}
