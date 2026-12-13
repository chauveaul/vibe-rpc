package main

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/scanner"
)

// newBackfillCmd imports transcripts from an extra folder.
func newBackfillCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "backfill <dir>",
		Short: "Import transcripts from an archive folder",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			abs, err := filepath.Abs(args[0])
			if err != nil {
				return err
			}
			res := scanner.Scan(scanner.ScanOptions{ExtraDirs: []string{abs}})
			fmt.Printf("Backfilled from %s: %d parsed, %d total sessions\n", abs, res.Scanned, res.Aggregate.Sessions)
			return nil
		},
	}
}
