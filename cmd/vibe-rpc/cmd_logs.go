package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// newLogsCmd prints the tail of the daemon log.
func newLogsCmd() *cobra.Command {
	var logLines int
	logsCmd := &cobra.Command{
		Use:     "logs",
		Aliases: []string{"tail", "log"},
		Short:   "The latest daemon log lines",
		Run: func(cmd *cobra.Command, args []string) {
			b, err := os.ReadFile(paths.LogPath())
			if err != nil {
				fmt.Printf("No log yet at %s\n", paths.LogPath())
				return
			}
			lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
			if logLines > 0 && len(lines) > logLines {
				lines = lines[len(lines)-logLines:]
			}
			fmt.Println(strings.Join(lines, "\n"))
		},
	}
	logsCmd.Flags().IntVarP(&logLines, "lines", "n", 40, "Number of recent lines to display")
	return logsCmd
}
